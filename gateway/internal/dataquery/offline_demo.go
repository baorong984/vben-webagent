package dataquery

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

var (
	offlineIdentRe     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	offlineSQLiteTypes = map[string]bool{"INTEGER": true, "TEXT": true, "REAL": true, "NUMERIC": true}
)

type OfflineDemoColumn struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	NotNull bool   `json:"notNull"`
}

type OfflineDemoTable struct {
	Name       string              `json:"name"`
	PrimaryKey []string            `json:"primaryKey"`
	Columns    []OfflineDemoColumn `json:"columns"`
}

type offlineDemoQueryDoc struct {
	Question    string            `json:"question"`
	SQL         string            `json:"sql"`
	Tables      []string          `json:"tables"`
	Columns     []DataQueryColumn `json:"columns"`
	Title       string            `json:"title"`
	DisplayMode string            `json:"displayMode"`
}

// OfflineDemoSpec is generated from the business data sources
// (assets/runtime/offline-demo.json). The gateway code only interprets this
// generic schema, so no business table/column names live in the runtime.
type OfflineDemoSpec struct {
	Tables    []OfflineDemoTable          `json:"tables"`
	Rows      map[string][]map[string]any `json:"rows"`
	DemoQuery offlineDemoQueryDoc         `json:"demoQuery"`
}

func LoadOfflineDemo(path string) (*OfflineDemoSpec, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("offline demo asset path is empty")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read offline demo asset: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var spec OfflineDemoSpec
	if err := dec.Decode(&spec); err != nil {
		return nil, fmt.Errorf("parse offline demo asset: %w", err)
	}
	if err := spec.normalizeRows(); err != nil {
		return nil, err
	}
	if err := spec.validate(); err != nil {
		return nil, err
	}
	return &spec, nil
}

func (s *OfflineDemoSpec) normalizeRows() error {
	for tname, rows := range s.Rows {
		for idx, row := range rows {
			for key, value := range row {
				number, ok := value.(json.Number)
				if !ok {
					continue
				}
				if intVal, err := number.Int64(); err == nil {
					row[key] = intVal
					continue
				}
				floatVal, err := number.Float64()
				if err != nil {
					return fmt.Errorf("offline demo %s[%d].%s: invalid number %q", tname, idx, key, number.String())
				}
				row[key] = floatVal
			}
		}
	}
	return nil
}

func (s *OfflineDemoSpec) validate() error {
	if len(s.Tables) == 0 {
		return errors.New("offline demo asset has no tables")
	}
	tableCols := make(map[string]map[string]bool, len(s.Tables))
	for _, table := range s.Tables {
		if !offlineIdentRe.MatchString(table.Name) {
			return fmt.Errorf("offline demo table name invalid: %q", table.Name)
		}
		if _, dup := tableCols[table.Name]; dup {
			return fmt.Errorf("offline demo table duplicated: %s", table.Name)
		}
		cols := make(map[string]bool, len(table.Columns))
		for _, col := range table.Columns {
			if !offlineIdentRe.MatchString(col.Name) {
				return fmt.Errorf("offline demo column name invalid: %s.%s", table.Name, col.Name)
			}
			if cols[col.Name] {
				return fmt.Errorf("offline demo column duplicated: %s.%s", table.Name, col.Name)
			}
			if !offlineSQLiteTypes[strings.ToUpper(strings.TrimSpace(col.Type))] {
				return fmt.Errorf("offline demo column type invalid: %s.%s=%q", table.Name, col.Name, col.Type)
			}
			cols[col.Name] = true
		}
		for _, pk := range table.PrimaryKey {
			if !cols[pk] {
				return fmt.Errorf("offline demo primary key column missing: %s.%s", table.Name, pk)
			}
		}
		for idx, row := range s.Rows[table.Name] {
			for key := range row {
				if !cols[key] {
					return fmt.Errorf("offline demo row %s[%d] has unknown column %q", table.Name, idx, key)
				}
			}
			for _, col := range table.Columns {
				if col.NotNull && (row[col.Name] == nil) {
					return fmt.Errorf("offline demo row %s[%d] missing not-null column %q", table.Name, idx, col.Name)
				}
			}
		}
		tableCols[table.Name] = cols
	}
	for tname := range s.Rows {
		if _, ok := tableCols[tname]; !ok {
			return fmt.Errorf("offline demo rows reference unknown table %q", tname)
		}
	}
	return s.validateDemoQuery(tableCols)
}

func (s *OfflineDemoSpec) validateDemoQuery(tableCols map[string]map[string]bool) error {
	if strings.TrimSpace(s.DemoQuery.SQL) == "" {
		return errors.New("offline demo query sql is empty")
	}
	if len(s.DemoQuery.Tables) == 0 || len(s.DemoQuery.Columns) == 0 {
		return errors.New("offline demo query requires tables and columns")
	}
	for _, tname := range s.DemoQuery.Tables {
		if _, ok := tableCols[tname]; !ok {
			return fmt.Errorf("offline demo query references unknown table %q", tname)
		}
	}
	for _, col := range s.DemoQuery.Columns {
		if strings.TrimSpace(col.Name) == "" || strings.TrimSpace(col.Label) == "" {
			return errors.New("offline demo query column requires name and label")
		}
	}
	if mode := s.DemoQuery.DisplayMode; mode != "" && mode != "text" && mode != "table" && mode != "chart" {
		return fmt.Errorf("offline demo query displayMode invalid: %q", mode)
	}
	return nil
}

// QueryInput builds the gateway-side DataQueryInput for the offline demo question.
func (s *OfflineDemoSpec) QueryInput() DataQueryInput {
	sqlText := strings.TrimSpace(s.DemoQuery.SQL)
	tables := append([]string(nil), s.DemoQuery.Tables...)
	columns := append([]DataQueryColumn(nil), s.DemoQuery.Columns...)
	columnNames := make([]string, len(columns))
	for i, col := range columns {
		columnNames[i] = col.Name
	}
	history := fmt.Sprintf(
		"[DATA_QUERY_EXECUTED] tables=[%s] columns=[%s] sql=%s",
		strings.Join(tables, ","),
		strings.Join(columnNames, ","),
		sqlText,
	)
	question := strings.TrimSpace(s.DemoQuery.Question)
	if question == "" {
		question = "演示问数"
	}
	title := strings.TrimSpace(s.DemoQuery.Title)
	if title == "" {
		title = "查询结果"
	}
	displayMode := s.DemoQuery.DisplayMode
	if displayMode == "" {
		displayMode = "table"
	}
	return DataQueryInput{
		Question:    question,
		SQLDraft:    sqlText,
		Tables:      tables,
		Columns:     columns,
		Title:       title,
		DisplayMode: displayMode,
		HistoryText: history,
	}
}

// SeedSQLite creates the tables and deterministic rows declared in the
// generated offline demo asset. It is generic and idempotent per table.
func SeedSQLite(db *sql.DB, spec *OfflineDemoSpec) error {
	if spec == nil {
		return errors.New("offline demo spec is nil")
	}
	if err := spec.validate(); err != nil {
		return err
	}
	for _, table := range spec.Tables {
		defs := make([]string, 0, len(table.Columns)+1)
		for _, col := range table.Columns {
			def := fmt.Sprintf("%s %s", quoteIdent(col.Name), strings.ToUpper(strings.TrimSpace(col.Type)))
			if col.NotNull {
				def += " NOT NULL"
			}
			defs = append(defs, def)
		}
		if len(table.PrimaryKey) > 0 {
			pks := make([]string, len(table.PrimaryKey))
			for i, pk := range table.PrimaryKey {
				pks[i] = quoteIdent(pk)
			}
			defs = append(defs, "PRIMARY KEY ("+strings.Join(pks, ", ")+")")
		}
		stmt := fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (%s)", quoteIdent(table.Name), strings.Join(defs, ", "))
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("create offline demo table %s: %w", table.Name, err)
		}
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, table := range spec.Tables {
		rows := spec.Rows[table.Name]
		if len(rows) == 0 {
			continue
		}
		var count int
		if err := tx.QueryRow("SELECT COUNT(*) FROM " + quoteIdent(table.Name)).Scan(&count); err != nil {
			return fmt.Errorf("count offline demo table %s: %w", table.Name, err)
		}
		if count > 0 {
			continue
		}
		colNames := make([]string, 0, len(table.Columns))
		quoted := make([]string, 0, len(table.Columns))
		marks := make([]string, 0, len(table.Columns))
		for _, col := range table.Columns {
			colNames = append(colNames, col.Name)
			quoted = append(quoted, quoteIdent(col.Name))
			marks = append(marks, "?")
		}
		stmt := fmt.Sprintf(
			"INSERT INTO %s (%s) VALUES (%s)",
			quoteIdent(table.Name),
			strings.Join(quoted, ", "),
			strings.Join(marks, ", "),
		)
		for _, row := range rows {
			args := make([]any, len(colNames))
			for i, name := range colNames {
				args[i] = row[name]
			}
			if _, err := tx.Exec(stmt, args...); err != nil {
				return fmt.Errorf("insert offline demo row into %s: %w", table.Name, err)
			}
		}
	}
	return tx.Commit()
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
