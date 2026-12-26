package dataquery

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

// ToolParamProperty describes a single JSON-Schema property on a P1 data tool.
type ToolParamProperty struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Enum        []string `json:"enum,omitempty"`
}

// ToolParamSchema is the subset of JSON Schema Draft 2020-12 enforced at runtime.
type ToolParamSchema struct {
	Type                 string                       `json:"type"`
	AdditionalProperties *bool                        `json:"additionalProperties,omitempty"`
	Required             []string                     `json:"required,omitempty"`
	Properties           map[string]ToolParamProperty `json:"properties"`
}

// ToolOutputDef describes an output metric/column declared by a data tool.
type ToolOutputDef struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Unit        string `json:"unit,omitempty"`
	Exposure    string `json:"exposure"`
	Description string `json:"description"`
}

// ToolFilterClause maps a validated input parameter to a parameterized SQL predicate.
type ToolFilterClause struct {
	Param string `json:"param"`
	Expr  string `json:"expr"`
	Mode  string `json:"mode,omitempty"` // exact (default) | prefix | contains
}

// RuntimeToolSpec is a single executable P1 read-only data tool loaded from data-tools.json.
type RuntimeToolSpec struct {
	Name            string             `json:"name"`
	Title           string             `json:"title"`
	Description     string             `json:"description"`
	Stage           string             `json:"stage"`
	Access          string             `json:"access"`
	Permission      string             `json:"permission,omitempty"`
	RequiresConfirm bool               `json:"requiresConfirm"`
	Parameters      ToolParamSchema    `json:"parameters"`
	Outputs         []ToolOutputDef    `json:"outputs"`
	Tables          []string           `json:"tables"`
	Columns         []DataQueryColumn  `json:"columns"`
	BaseSQL         string             `json:"baseSql"`
	GroupBySQL      string             `json:"groupBySql,omitempty"`
	OrderBySQL      string             `json:"orderBySql,omitempty"`
	Filters         []ToolFilterClause `json:"filters,omitempty"`
}

type runtimeToolFile struct {
	Version string            `json:"version"`
	Tools   []RuntimeToolSpec `json:"tools"`
}

// ToolRegistry validates and executes P1 read-only data tools against an Executor.
type ToolRegistry struct {
	exec  *Executor
	order []string
	byKey map[string]RuntimeToolSpec
}

// ToolExecResult is returned when a data tool finishes executing.
type ToolExecResult struct {
	Tool    string              `json:"tool"`
	Title   string              `json:"title"`
	Metrics []map[string]any    `json:"metrics"`
	Query   *DataQueryResult    `json:"query"`
	Outputs []ToolOutputDef     `json:"outputs"`
}

// LoadToolRegistry loads a generated runtime data-tools.json asset and binds it to exec.
func LoadToolRegistry(path string, exec *Executor) (*ToolRegistry, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read data tools asset: %w", err)
	}
	return NewToolRegistryFromJSON(raw, exec)
}

// NewToolRegistryFromJSON parses a data-tools.json payload and pre-validates every tool's SQL shape.
func NewToolRegistryFromJSON(raw []byte, exec *Executor) (*ToolRegistry, error) {
	if exec == nil {
		return nil, fmt.Errorf("tool registry requires a non-nil dataquery executor")
	}
	var doc runtimeToolFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("decode data tools asset: %w", err)
	}
	reg := &ToolRegistry{
		exec:  exec,
		order: make([]string, 0, len(doc.Tools)),
		byKey: make(map[string]RuntimeToolSpec, len(doc.Tools)),
	}
	for _, spec := range doc.Tools {
		spec.Name = strings.TrimSpace(spec.Name)
		if spec.Name == "" {
			return nil, fmt.Errorf("data tool missing name")
		}
		if strings.ToLower(spec.Access) != "read" {
			return nil, fmt.Errorf("data tool %s: only read-only access is permitted", spec.Name)
		}
		if len(spec.Columns) == 0 || len(spec.Tables) == 0 || strings.TrimSpace(spec.BaseSQL) == "" {
			return nil, fmt.Errorf("data tool %s: baseSql, tables and columns are required", spec.Name)
		}
		// Pre-validate base query without filters through the mechanical SQL guard.
		previewSQL := assembleToolSQL(spec, nil)
		if _, gerr := exec.Guard(previewSQL); gerr != nil {
			return nil, fmt.Errorf("data tool %s failed SQL guard preflight: %s", spec.Name, gerr.Error())
		}
		if _, exists := reg.byKey[spec.Name]; exists {
			return nil, fmt.Errorf("duplicate data tool: %s", spec.Name)
		}
		reg.order = append(reg.order, spec.Name)
		reg.byKey[spec.Name] = spec
	}
	return reg, nil
}

// List returns all registered tool specs in deterministic declaration order.
func (r *ToolRegistry) List() []RuntimeToolSpec {
	if r == nil {
		return nil
	}
	out := make([]RuntimeToolSpec, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.byKey[name])
	}
	return out
}

// Lookup finds a tool by exact name.
func (r *ToolRegistry) Lookup(name string) (RuntimeToolSpec, bool) {
	if r == nil {
		return RuntimeToolSpec{}, false
	}
	spec, ok := r.byKey[strings.TrimSpace(name)]
	return spec, ok
}

// ValidateArgs checks caller arguments against the tool's JSON Schema subset.
func ValidateArgs(schema ToolParamSchema, rawArgs map[string]any) (map[string]any, *ExecError) {
	if rawArgs == nil {
		rawArgs = map[string]any{}
	}
	props := schema.Properties
	if props == nil {
		props = map[string]ToolParamProperty{}
	}
	disallowExtra := schema.AdditionalProperties == nil || !*schema.AdditionalProperties
	if disallowExtra {
		unknown := make([]string, 0)
		for k := range rawArgs {
			if _, ok := props[k]; !ok {
				unknown = append(unknown, k)
			}
		}
		if len(unknown) > 0 {
			sort.Strings(unknown)
			return nil, &ExecError{
				Code:        "invalid_tool_args",
				Message:     fmt.Sprintf("存在未声明的工具参数：%s", strings.Join(unknown, "、")),
				GuardStatus: "rejected",
			}
		}
	}
	for _, reqKey := range schema.Required {
		val, exists := rawArgs[reqKey]
		if !exists || val == nil || (isString(val) && strings.TrimSpace(val.(string)) == "") {
			return nil, &ExecError{
				Code:        "invalid_tool_args",
				Message:     fmt.Sprintf("缺少必填工具参数：%s", reqKey),
				GuardStatus: "rejected",
			}
		}
	}

	normalized := make(map[string]any, len(rawArgs))
	for key, prop := range props {
		raw, exists := rawArgs[key]
		if !exists || raw == nil {
			continue
		}
		if s, ok := raw.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		coerced, errMsg := coerceToolArg(key, prop, raw)
		if errMsg != "" {
			return nil, &ExecError{
				Code:        "invalid_tool_args",
				Message:     errMsg,
				GuardStatus: "rejected",
			}
		}
		normalized[key] = coerced
	}
	return normalized, nil
}

func isString(v any) bool {
	_, ok := v.(string)
	return ok
}

func coerceToolArg(key string, prop ToolParamProperty, raw any) (any, string) {
	var out any
	switch prop.Type {
	case "", "string":
		s := strings.TrimSpace(fmt.Sprint(raw))
		out = s
	case "integer":
		switch v := raw.(type) {
		case float64:
			if math.Trunc(v) != v {
				return nil, fmt.Sprintf("参数 %s 必须为整数", key)
			}
			out = int64(v)
		case int:
			out = int64(v)
		case int64:
			out = v
		case json.Number:
			n, err := v.Int64()
			if err != nil {
				return nil, fmt.Sprintf("参数 %s 必须为整数", key)
			}
			out = n
		case string:
			n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if err != nil {
				return nil, fmt.Sprintf("参数 %s 必须为整数", key)
			}
			out = n
		default:
			return nil, fmt.Sprintf("参数 %s 必须为整数", key)
		}
	case "number":
		switch v := raw.(type) {
		case float64:
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Sprintf("参数 %s 必须为有效数字", key)
			}
			out = v
		case int:
			out = float64(v)
		case int64:
			out = float64(v)
		case json.Number:
			n, err := v.Float64()
			if err != nil {
				return nil, fmt.Sprintf("参数 %s 必须为有效数字", key)
			}
			out = n
		case string:
			n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return nil, fmt.Sprintf("参数 %s 必须为有效数字", key)
			}
			out = n
		default:
			return nil, fmt.Sprintf("参数 %s 必须为有效数字", key)
		}
	case "boolean":
		switch v := raw.(type) {
		case bool:
			out = v
		case string:
			lower := strings.ToLower(strings.TrimSpace(v))
			if lower == "true" || lower == "1" {
				out = true
			} else if lower == "false" || lower == "0" {
				out = false
			} else {
				return nil, fmt.Sprintf("参数 %s 必须为布尔值", key)
			}
		default:
			return nil, fmt.Sprintf("参数 %s 必须为布尔值", key)
		}
	default:
		out = strings.TrimSpace(fmt.Sprint(raw))
	}

	if len(prop.Enum) > 0 {
		text := fmt.Sprint(out)
		matched := false
		for _, allowed := range prop.Enum {
			if allowed == text {
				matched = true
				break
			}
		}
		if !matched {
			return nil, fmt.Sprintf("参数 %s 不在允许枚举内（%s）", key, strings.Join(prop.Enum, " / "))
		}
	}
	return out, ""
}

func assembleToolSQL(spec RuntimeToolSpec, predicates []string) string {
	var sb strings.Builder
	sb.WriteString(strings.TrimSpace(spec.BaseSQL))
	if len(predicates) > 0 {
		lower := strings.ToLower(spec.BaseSQL)
		if strings.Contains(lower, " where ") {
			sb.WriteString(" AND ")
		} else {
			sb.WriteString(" WHERE ")
		}
		sb.WriteString(strings.Join(predicates, " AND "))
	}
	if strings.TrimSpace(spec.GroupBySQL) != "" {
		sb.WriteString(" ")
		sb.WriteString(strings.TrimSpace(spec.GroupBySQL))
	}
	if strings.TrimSpace(spec.OrderBySQL) != "" {
		sb.WriteString(" ")
		sb.WriteString(strings.TrimSpace(spec.OrderBySQL))
	}
	return sb.String()
}

// Execute validates arguments, runs the guarded parameterized query read-only,
// masks sensitive columns and formats structured metric outputs.
func (r *ToolRegistry) Execute(ctx context.Context, name string, rawArgs map[string]any) (*ToolExecResult, *ExecError) {
	if r == nil || r.exec == nil {
		return nil, &ExecError{Code: "not_implemented", Message: "工具执行器未配置", GuardStatus: "rejected"}
	}
	spec, ok := r.Lookup(name)
	if !ok {
		return nil, &ExecError{Code: "tool_not_found", Message: fmt.Sprintf("未注册的数据工具：%s", name), GuardStatus: "rejected"}
	}
	args, verr := ValidateArgs(spec.Parameters, rawArgs)
	if verr != nil {
		return nil, verr
	}

	predicates := make([]string, 0, len(spec.Filters))
	bindArgs := make([]any, 0, len(spec.Filters))
	// Build a literal-substituted preview purely so Guard can inspect the full SQL AST/tokens;
	// actual DB execution ALWAYS uses prepared "?" bind arguments.
	previewPredicates := make([]string, 0, len(spec.Filters))
	for _, f := range spec.Filters {
		val, exists := args[f.Param]
		if !exists {
			continue
		}
		bindVal := val
		switch f.Mode {
		case "contains":
			bindVal = "%" + fmt.Sprint(val) + "%"
		case "prefix":
			bindVal = fmt.Sprint(val) + "%"
		}
		predicates = append(predicates, f.Expr)
		bindArgs = append(bindArgs, bindVal)
		previewPredicates = append(previewPredicates, strings.Replace(f.Expr, "?", "'_bound_'", 1))
	}

	rawSQL := assembleToolSQL(spec, predicates)
	previewSQL := assembleToolSQL(spec, previewPredicates)
	grPreview, gerr := r.exec.Guard(previewSQL)
	if gerr != nil {
		return nil, &ExecError{Code: gerr.Code, Message: gerr.Message, GuardStatus: "rejected", ExecutedSQL: rawSQL}
	}
	declared := lowerSet(spec.Tables)
	for _, t := range grPreview.Tables {
		if !declared[t] {
			return nil, &ExecError{Code: "table_set_mismatch", Message: fmt.Sprintf("工具引用了未声明的表：%s", t), GuardStatus: "rejected", ExecutedSQL: rawSQL}
		}
	}

	execSQL := rawSQL
	if !strings.Contains(strings.ToLower(rawSQL), " limit ") {
		execSQL = fmt.Sprintf("%s\nLIMIT %d", rawSQL, r.exec.cfg.Guard.MaxRows+1)
	}

	qctx, cancel := context.WithTimeout(ctx, r.exec.cfg.Timeout)
	defer cancel()
	rows, err := r.exec.db.QueryContext(qctx, execSQL, bindArgs...)
	if err != nil {
		return nil, &ExecError{Code: "tool_exec_failed", Message: "数据工具执行失败，请稍后重试", GuardStatus: "error", ExecutedSQL: execSQL}
	}
	defer rows.Close()

	actualCols, err := rows.Columns()
	if err != nil {
		return nil, &ExecError{Code: "tool_exec_failed", Message: "数据工具结果读取失败", GuardStatus: "error", ExecutedSQL: execSQL}
	}
	if len(actualCols) != len(spec.Columns) {
		return nil, &ExecError{Code: "result_shape_mismatch", Message: "数据工具返回列数与契约不一致", GuardStatus: "error", ExecutedSQL: execSQL}
	}
	for i, c := range actualCols {
		if !strings.EqualFold(c, spec.Columns[i].Name) {
			return nil, &ExecError{Code: "result_shape_mismatch", Message: "数据工具返回列名与契约不一致", GuardStatus: "error", ExecutedSQL: execSQL}
		}
	}

	maxRows := r.exec.cfg.Guard.MaxRows
	resultRows := make([][]any, 0, 16)
	truncated := false
	for rows.Next() {
		vals := make([]any, len(actualCols))
		ptrs := make([]any, len(actualCols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, &ExecError{Code: "tool_exec_failed", Message: "数据工具结果读取失败", GuardStatus: "error", ExecutedSQL: execSQL}
		}
		out := make([]any, len(vals))
		for i, v := range vals {
			out[i] = normalizeCell(v, r.exec.maskCols[strings.ToLower(actualCols[i])])
		}
		resultRows = append(resultRows, out)
		if len(resultRows) > maxRows {
			truncated = true
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, &ExecError{Code: "tool_exec_failed", Message: "数据工具执行异常", GuardStatus: "error", ExecutedSQL: execSQL}
	}
	if len(resultRows) > maxRows {
		resultRows = resultRows[:maxRows]
		truncated = true
	}

	cols := make([]DataQueryColumn, len(spec.Columns))
	copy(cols, spec.Columns)
	metrics := make([]map[string]any, 0, len(resultRows))
	for _, row := range resultRows {
		entry := make(map[string]any, len(cols))
		for i, col := range cols {
			if i < len(row) {
				entry[col.Name] = row[i]
			}
		}
		metrics = append(metrics, entry)
	}

	return &ToolExecResult{
		Tool:    spec.Name,
		Title:   spec.Title,
		Metrics: metrics,
		Outputs: spec.Outputs,
		Query: &DataQueryResult{
			Title:       spec.Title,
			Columns:     cols,
			Rows:        resultRows,
			Total:       len(resultRows),
			Truncated:   truncated,
			ExecutedSQL: execSQL,
		},
	}, nil
}
