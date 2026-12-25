package dataquery

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

// ExecutorConfig configures the generic read-only data query executor.
type ExecutorConfig struct {
	Driver      string
	DSN         string
	Timeout     time.Duration
	Guard       GuardConfig
	MaskColumns []string
	SeedDemo    bool
	OfflineDemo *OfflineDemoSpec
}

// DataQueryColumn mirrors the contract column shape ({name, label}).
type DataQueryColumn struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// DataQueryInput is a lab-produced SQL draft after gateway-side parsing.
type DataQueryInput struct {
	Question    string
	SQLDraft    string
	Tables      []string
	Columns     []DataQueryColumn
	Title       string
	DisplayMode string
	HistoryText string
}

// DataQueryResult is the outcome of a guard-approved read-only execution.
type DataQueryResult struct {
	Title       string
	Columns     []DataQueryColumn
	Rows        [][]any
	Total       int
	Truncated   bool
	ExecutedSQL string
}

// ExecError carries guard/execution classification for audit records.
type ExecError struct {
	Code        string
	Message     string
	GuardStatus string // rejected | error
	ExecutedSQL string
}

func (e *ExecError) Error() string { return e.Code + ": " + e.Message }

// Executor runs guarded read-only queries against a configured datasource.
type Executor struct {
	db       *sql.DB
	cfg      ExecutorConfig
	maskCols map[string]bool
	allowed  map[string]bool
	demo     *OfflineDemoSpec
}

// NewExecutor opens the configured datasource (SQLite by default) and optionally
// seeds the built-in demo database so the project works out of the box.
func NewExecutor(cfg ExecutorConfig) (*Executor, error) {
	driver := cfg.Driver
	if driver == "" {
		driver = "sqlite"
	}
	dsn := cfg.DSN
	if dsn == "" && driver == "sqlite" {
		dsn = "data/demo.db"
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.Guard.MaxRows <= 0 {
		cfg.Guard.MaxRows = 1000
	}
	var (
		db  *sql.DB
		err error
	)
	switch driver {
	case "sqlite":
		db, err = sql.Open("sqlite", dsn)
	case "mysql":
		db, err = sql.Open("mysql", dsn)
	default:
		return nil, fmt.Errorf("unsupported DATA_QUERY_DRIVER: %s", driver)
	}
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if driver == "sqlite" {
		for _, pragma := range []string{"PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL"} {
			if _, err := db.Exec(pragma); err != nil && !strings.Contains(err.Error(), "memory") {
				// In-memory databases cannot switch to WAL; ignore that specific case.
				if !strings.Contains(pragma, "journal_mode") {
					_ = db.Close()
					return nil, err
				}
			}
		}
		if cfg.SeedDemo {
			if cfg.OfflineDemo == nil {
				_ = db.Close()
				return nil, fmt.Errorf("seed offline demo datasource: offline demo asset not configured")
			}
			if err := SeedSQLite(db, cfg.OfflineDemo); err != nil {
				_ = db.Close()
				return nil, fmt.Errorf("seed offline demo datasource: %w", err)
			}
		}
	}
	return &Executor{
		db:       db,
		cfg:      cfg,
		maskCols: lowerSet(cfg.MaskColumns),
		allowed:  lowerSet(cfg.Guard.AllowedTables),
		demo:     cfg.OfflineDemo,
	}, nil
}

// Close releases the datasource.
func (e *Executor) Close() error {
	if e.db != nil {
		return e.db.Close()
	}
	return nil
}

// DB exposes the underlying handle (used by tests).
func (e *Executor) DB() *sql.DB { return e.db }

// DemoQuery returns the offline demo SQL draft loaded from the generated runtime asset.
func (e *Executor) DemoQuery() DataQueryInput {
	if e.demo == nil {
		return DataQueryInput{}
	}
	return e.demo.QueryInput()
}

// Guard validates a SQL draft using the executor's guard configuration.
func (e *Executor) Guard(sqlText string) (*GuardResult, *GuardError) {
	return Guard(sqlText, e.cfg.Guard)
}

// Execute guards the draft, verifies declared tables and result shape, runs it
// read-only with a timeout, masks configured columns and probes truncation.
func (e *Executor) Execute(ctx context.Context, in DataQueryInput) (*DataQueryResult, *ExecError) {
	if len(in.Columns) == 0 {
		return nil, &ExecError{Code: "columns_invalid", Message: "问数结果列定义缺失", GuardStatus: "rejected"}
	}
	gr, gerr := Guard(in.SQLDraft, e.cfg.Guard)
	if gerr != nil {
		return nil, &ExecError{Code: gerr.Code, Message: gerr.Message, GuardStatus: "rejected"}
	}

	declared := lowerSet(in.Tables)
	if len(declared) == 0 {
		return nil, &ExecError{Code: "tables_missing", Message: "问数草案缺少涉及表声明", GuardStatus: "rejected", ExecutedSQL: gr.SQL}
	}
	for t := range declared {
		if !e.allowed[t] {
			return nil, &ExecError{Code: "table_not_allowed", Message: fmt.Sprintf("声明的表不在白名单内：%s", t), GuardStatus: "rejected", ExecutedSQL: gr.SQL}
		}
	}
	for _, t := range gr.Tables {
		if !declared[t] {
			return nil, &ExecError{Code: "table_set_mismatch", Message: fmt.Sprintf("SQL 引用了未声明的表：%s", t), GuardStatus: "rejected", ExecutedSQL: gr.SQL}
		}
	}

	qctx, cancel := context.WithTimeout(ctx, e.cfg.Timeout)
	defer cancel()
	rows, err := e.db.QueryContext(qctx, gr.SQL)
	if err != nil {
		return nil, &ExecError{Code: "data_query_failed", Message: "问数执行失败，请稍后重试", GuardStatus: "error", ExecutedSQL: gr.SQL}
	}
	defer rows.Close()

	actualCols, err := rows.Columns()
	if err != nil {
		return nil, &ExecError{Code: "data_query_failed", Message: "问数结果读取失败", GuardStatus: "error", ExecutedSQL: gr.SQL}
	}
	if len(actualCols) != len(in.Columns) {
		return nil, &ExecError{Code: "result_shape_mismatch", Message: "问数结果列数与预期不一致", GuardStatus: "error", ExecutedSQL: gr.SQL}
	}
	for i, c := range actualCols {
		if !strings.EqualFold(c, in.Columns[i].Name) {
			return nil, &ExecError{Code: "result_shape_mismatch", Message: "问数结果列名与预期不一致", GuardStatus: "error", ExecutedSQL: gr.SQL}
		}
	}

	maxRows := e.cfg.Guard.MaxRows
	resultRows := make([][]any, 0, 32)
	truncated := false
	for rows.Next() {
		vals := make([]any, len(actualCols))
		ptrs := make([]any, len(actualCols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, &ExecError{Code: "data_query_failed", Message: "问数结果读取失败", GuardStatus: "error", ExecutedSQL: gr.SQL}
		}
		out := make([]any, len(vals))
		for i, v := range vals {
			out[i] = normalizeCell(v, e.maskCols[strings.ToLower(actualCols[i])])
		}
		resultRows = append(resultRows, out)
		if len(resultRows) > maxRows {
			truncated = true
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, &ExecError{Code: "data_query_failed", Message: "问数执行失败，请稍后重试", GuardStatus: "error", ExecutedSQL: gr.SQL}
	}
	if len(resultRows) > maxRows {
		resultRows = resultRows[:maxRows]
		truncated = true
	}

	cols := make([]DataQueryColumn, len(in.Columns))
	copy(cols, in.Columns)
	return &DataQueryResult{
		Title:       in.Title,
		Columns:     cols,
		Rows:        resultRows,
		Total:       len(resultRows),
		Truncated:   truncated,
		ExecutedSQL: gr.SQL,
	}, nil
}

func normalizeCell(v any, mask bool) any {
	switch val := v.(type) {
	case nil:
		return ""
	case []byte:
		s := string(val)
		if mask {
			s = maskValue(s)
		}
		return s
	case string:
		if mask {
			return maskValue(val)
		}
		return val
	case int64, float64, json.Number:
		return val
	case bool:
		if val {
			return "true"
		}
		return "false"
	case time.Time:
		return val.Format(time.RFC3339)
	default:
		s := fmt.Sprint(val)
		if mask {
			s = maskValue(s)
		}
		return s
	}
}

// RenderText turns a result set into a short natural-language string for the
// display_mode=text path. Content is shown to the client but never persisted.
func RenderText(columns []DataQueryColumn, rows [][]any) string {
	if len(rows) == 0 {
		return "未查询到符合条件的数据。"
	}
	if len(rows) == 1 && len(rows[0]) == 1 && len(columns) == 1 {
		return fmt.Sprintf("%s：%v", columns[0].Label, rows[0][0])
	}
	parts := make([]string, 0, len(rows))
	for _, row := range rows {
		cells := make([]string, 0, len(row))
		for i, v := range row {
			label := ""
			if i < len(columns) {
				label = columns[i].Label
			}
			if label != "" {
				cells = append(cells, fmt.Sprintf("%s %v", label, v))
			} else {
				cells = append(cells, fmt.Sprintf("%v", v))
			}
		}
		parts = append(parts, strings.Join(cells, "，"))
	}
	if len(parts) > 20 {
		parts = append(parts[:20], "……")
	}
	return strings.Join(parts, "；")
}

func maskValue(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	if len(r) >= 7 {
		return string(r[:3]) + "****" + string(r[len(r)-4:])
	}
	return "****"
}

// TruncateRunes returns s truncated to at most max runes.
func TruncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}
