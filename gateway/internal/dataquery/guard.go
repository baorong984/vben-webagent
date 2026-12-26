package dataquery

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// GuardConfig carries the mechanical safety limits applied to every SQL draft
// produced by the runtime. The draft is never trusted.
type GuardConfig struct {
	AllowedTables []string
	DenyColumns   []string
	MaxRows       int
}

// GuardError is a typed, user-presentable rejection/execution error.
type GuardError struct {
	Code    string
	Message string
}

func (e *GuardError) Error() string { return e.Code + ": " + e.Message }

// GuardResult is the outcome of a successful guard pass.
type GuardResult struct {
	SQL     string
	Tables  []string
	MaxRows int
}

type token struct {
	kind   byte // 'w' word/identifier, 'n' number, 's' string literal, 'p' punct
	val    string
	quoted bool
}

var forbiddenWords = map[string]bool{
	"insert": true, "update": true, "delete": true, "drop": true, "alter": true,
	"create": true, "truncate": true, "grant": true, "revoke": true, "merge": true,
	"call": true, "exec": true, "execute": true, "attach": true, "detach": true,
	"pragma": true, "vacuum": true, "reindex": true, "analyze": true, "load": true,
	"outfile": true, "dumpfile": true, "handler": true, "lock": true, "unlock": true,
	"copy": true, "into": true, "begin": true, "commit": true, "rollback": true,
	"savepoint": true, "release": true, "set": true, "use": true, "show": true,
	"describe": true, "explain": true, "sleep": true, "benchmark": true,
	"load_file": true, "pg_sleep": true,
}

var clauseEnders = map[string]bool{
	"where": true, "group": true, "order": true, "having": true, "limit": true,
	"union": true, "intersect": true, "except": true, "window": true, "on": true,
	"using": true, "returning": true,
}

var nonTableFromFuncs = map[string]bool{
	"extract": true, "trim": true, "substring": true, "substr": true,
	"position": true, "overlay": true,
}

// Guard validates a SQL draft and returns the SQL to execute (with a LIMIT
// appended when absent). Only a single read-only SELECT / WITH..SELECT statement
// targeting whitelisted tables is accepted.
func Guard(sqlText string, cfg GuardConfig) (*GuardResult, *GuardError) {
	if cfg.MaxRows <= 0 {
		cfg.MaxRows = 1000
	}
	toks, gerr := tokenize(sqlText)
	if gerr != nil {
		return nil, gerr
	}

	// Drop trailing semicolons, reject any remaining semicolon inside the statement.
	end := len(toks)
	strippedSemi := 0
	for end > 0 && toks[end-1].kind == 'p' && toks[end-1].val == ";" {
		end--
		strippedSemi++
	}
	toks = toks[:end]
	if len(toks) == 0 {
		return nil, &GuardError{Code: "sql_empty", Message: "SQL 为空"}
	}
	for _, t := range toks {
		if t.kind == 'p' && t.val == ";" {
			return nil, &GuardError{Code: "sql_multiple_statements", Message: "不允许多条语句"}
		}
	}

	// Only SELECT or WITH ... SELECT is allowed.
	if toks[0].kind != 'w' || (toks[0].val != "select" && toks[0].val != "with") {
		return nil, &GuardError{Code: "sql_not_read_only", Message: "只允许只读 SELECT 查询"}
	}

	allowed := lowerSet(cfg.AllowedTables)
	deny := lowerSet(cfg.DenyColumns)
	if len(allowed) == 0 {
		return nil, &GuardError{Code: "table_not_allowed", Message: "未配置可查询表白名单"}
	}

	for _, t := range toks {
		if t.kind != 'w' {
			continue
		}
		if forbiddenWords[t.val] {
			return nil, &GuardError{Code: "sql_keyword_blocked", Message: fmt.Sprintf("SQL 包含禁止的关键字：%s", t.val)}
		}
		if deny[t.val] {
			return nil, &GuardError{Code: "column_denied", Message: fmt.Sprintf("查询引用了禁止访问的列：%s", t.val)}
		}
	}

	cteNames := collectCTENames(toks)
	tables, gerr := scanTables(toks, cteNames, allowed)
	if gerr != nil {
		return nil, gerr
	}
	if len(tables) == 0 {
		return nil, &GuardError{Code: "table_not_allowed", Message: "查询必须引用至少一张白名单数据表"}
	}

	// Validate or append LIMIT.
	raw := strings.TrimSpace(sqlText)
	if strippedSemi > 0 {
		if !strings.HasSuffix(raw, ";") {
			return nil, &GuardError{Code: "sql_multiple_statements", Message: "不允许多条语句"}
		}
		for strings.HasSuffix(raw, ";") {
			raw = strings.TrimSpace(strings.TrimSuffix(raw, ";"))
		}
	}

	limitIdx, limitErr := topLevelLimitIndex(toks, cfg.MaxRows)
	if limitErr != nil {
		return nil, limitErr
	}
	if limitIdx >= 0 {
		count, gerr := parseLimitCount(toks, limitIdx)
		if gerr != nil {
			return nil, gerr
		}
		if count > cfg.MaxRows+1 {
			return nil, &GuardError{Code: "limit_exceeded", Message: fmt.Sprintf("LIMIT 超过上限 %d", cfg.MaxRows)}
		}
	} else {
		raw = raw + fmt.Sprintf("\nLIMIT %d", cfg.MaxRows+1)
	}

	return &GuardResult{SQL: raw, Tables: tables, MaxRows: cfg.MaxRows}, nil
}

func parseLimitCount(toks []token, limitIdx int) (int, *GuardError) {
	i := limitIdx + 1
	if i >= len(toks) || toks[i].kind != 'n' {
		return 0, &GuardError{Code: "sql_invalid", Message: "LIMIT 必须为数字字面量"}
	}
	count, err := strconv.Atoi(toks[i].val)
	if err != nil || count < 0 {
		return 0, &GuardError{Code: "sql_invalid", Message: "LIMIT 必须为非负整数"}
	}
	// MySQL supports LIMIT offset, count.
	if i+2 < len(toks) && toks[i+1].kind == 'p' && toks[i+1].val == "," {
		if toks[i+2].kind != 'n' {
			return 0, &GuardError{Code: "sql_invalid", Message: "LIMIT 必须为数字字面量"}
		}
		count, err = strconv.Atoi(toks[i+2].val)
		if err != nil || count < 0 {
			return 0, &GuardError{Code: "sql_invalid", Message: "LIMIT 必须为非负整数"}
		}
	}
	return count, nil
}

func topLevelLimitIndex(toks []token, maxRows int) (int, *GuardError) {
	depth := 0
	limitIdx := -1
	for i, t := range toks {
		if t.kind == 'p' {
			switch t.val {
			case "(":
				depth++
			case ")":
				depth--
			}
			continue
		}
		if depth == 0 && t.kind == 'w' {
			switch t.val {
			case "limit":
				count, gerr := parseLimitCount(toks, i)
				if gerr != nil {
					return -1, gerr
				}
				if count > maxRows+1 {
					return -1, &GuardError{Code: "limit_exceeded", Message: fmt.Sprintf("LIMIT 超过上限 %d", maxRows)}
				}
				limitIdx = i
			case "union", "intersect", "except":
				if limitIdx >= 0 {
					return -1, &GuardError{Code: "sql_invalid", Message: "集合运算（UNION/INTERSECT/EXCEPT）前不允许未加括号的顶层 LIMIT，请将 LIMIT 放在语句末尾"}
				}
			}
		}
	}
	return limitIdx, nil
}

func collectCTENames(toks []token) map[string]bool {
	names := make(map[string]bool)
	if len(toks) == 0 || toks[0].kind != 'w' || toks[0].val != "with" {
		return names
	}
	i := 1
	if i < len(toks) && toks[i].kind == 'w' && toks[i].val == "recursive" {
		i++
	}
	for i < len(toks) {
		if toks[i].kind != 'w' {
			break
		}
		name := toks[i].val
		i++
		if i < len(toks) && toks[i].kind == 'p' && toks[i].val == "(" {
			depth := 1
			i++
			for i < len(toks) && depth > 0 {
				if toks[i].kind == 'p' && toks[i].val == "(" {
					depth++
				} else if toks[i].kind == 'p' && toks[i].val == ")" {
					depth--
				}
				i++
			}
		}
		if i >= len(toks) || toks[i].kind != 'w' || toks[i].val != "as" {
			break
		}
		i++
		if i < len(toks) && toks[i].kind == 'w' && toks[i].val == "not" {
			i++
		}
		if i < len(toks) && toks[i].kind == 'w' && toks[i].val == "materialized" {
			i++
		}
		if i >= len(toks) || toks[i].kind != 'p' || toks[i].val != "(" {
			break
		}
		names[name] = true
		depth := 0
		for i < len(toks) {
			if toks[i].kind == 'p' && toks[i].val == "(" {
				depth++
			} else if toks[i].kind == 'p' && toks[i].val == ")" {
				depth--
				if depth == 0 {
					i++
					break
				}
			}
			i++
		}
		if i < len(toks) && toks[i].kind == 'p' && toks[i].val == "," {
			i++
			continue
		}
		break
	}
	return names
}

func scanTables(toks []token, cteNames, allowed map[string]bool) ([]string, *GuardError) {
	tables := make([]string, 0, 2)
	seen := make(map[string]bool)

	addTable := func(name string) *GuardError {
		name = strings.ToLower(name)
		if cteNames[name] {
			return nil
		}
		if !allowed[name] {
			return &GuardError{Code: "table_not_allowed", Message: fmt.Sprintf("表不在白名单内：%s", name)}
		}
		if !seen[name] {
			seen[name] = true
			tables = append(tables, name)
		}
		return nil
	}

	// readRef parses a table reference starting at index i and returns the next
	// unread token index. A "(" means a derived table whose inner FROM clauses are
	// scanned by the main loop.
	readRef := func(i int) (int, *GuardError) {
		if i >= len(toks) {
			return i, &GuardError{Code: "sql_invalid", Message: "FROM/JOIN 后缺少表名"}
		}
		t := toks[i]
		if t.kind == 'p' && t.val == "(" {
			return i, nil
		}
		if t.kind != 'w' {
			return i, &GuardError{Code: "sql_invalid", Message: "无法识别表引用"}
		}
		name := t.val
		i++
		for i+1 < len(toks) && toks[i].kind == 'p' && toks[i].val == "." && toks[i+1].kind == 'w' {
			name = toks[i+1].val
			i += 2
		}
		if err := addTable(name); err != nil {
			return i, err
		}
		return i, nil
	}

	depth := 0
	inFromAt := -1
	parenFuncs := make([]string, 0, 8)

	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.kind == 'p' {
			switch t.val {
			case "(":
				fname := ""
				if i > 0 && toks[i-1].kind == 'w' {
					fname = toks[i-1].val
				}
				parenFuncs = append(parenFuncs, fname)
				depth++
			case ")":
				if len(parenFuncs) > 0 {
					parenFuncs = parenFuncs[:len(parenFuncs)-1]
				}
				depth--
				if depth < 0 {
					return nil, &GuardError{Code: "sql_invalid", Message: "括号不匹配"}
				}
				if inFromAt > depth {
					inFromAt = -1
				}
			case ",":
				if inFromAt == depth && depth >= 0 {
					nxt, gerr := readRef(i + 1)
					if gerr != nil {
						return nil, gerr
					}
					i = nxt - 1
				}
			}
			continue
		}
		if t.kind != 'w' {
			continue
		}
		switch t.val {
		case "from":
			if len(parenFuncs) > 0 && nonTableFromFuncs[parenFuncs[len(parenFuncs)-1]] {
				continue
			}
			if i > 0 && toks[i-1].kind == 'w' && toks[i-1].val == "distinct" {
				continue
			}
			nxt, gerr := readRef(i + 1)
			if gerr != nil {
				return nil, gerr
			}
			inFromAt = depth
			i = nxt - 1
		case "join":
			nxt, gerr := readRef(i + 1)
			if gerr != nil {
				return nil, gerr
			}
			i = nxt - 1
		default:
			if clauseEnders[t.val] && inFromAt == depth {
				inFromAt = -1
			}
		}
	}
	if depth != 0 {
		return nil, &GuardError{Code: "sql_invalid", Message: "括号不匹配"}
	}
	return tables, nil
}

func tokenize(sql string) ([]token, *GuardError) {
	toks := make([]token, 0, 64)
	n := len(sql)
	for i := 0; i < n; {
		c := sql[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '-' && i+1 < n && sql[i+1] == '-':
			i += 2
			for i < n && sql[i] != '\n' {
				i++
			}
		case c == '#':
			for i < n && sql[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < n && sql[i+1] == '*':
			if i+2 < n && sql[i+2] == '!' {
				return nil, &GuardError{Code: "sql_comment_blocked", Message: "不允许使用 MySQL 可执行注释"}
			}
			i += 2
			closed := false
			for i+1 < n {
				if sql[i] == '*' && sql[i+1] == '/' {
					i += 2
					closed = true
					break
				}
				i++
			}
			if !closed {
				return nil, &GuardError{Code: "sql_invalid", Message: "SQL 注释未闭合"}
			}
		case c == '\'' || c == '"':
			quote := c
			i++
			var sb strings.Builder
			closed := false
			for i < n {
				ch := sql[i]
				if ch == '\\' && (quote == '\'' || quote == '"') && i+1 < n {
					sb.WriteByte(sql[i+1])
					i += 2
					continue
				}
				if ch == quote {
					if i+1 < n && sql[i+1] == quote {
						sb.WriteByte(quote)
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				sb.WriteByte(ch)
				i++
			}
			if !closed {
				return nil, &GuardError{Code: "sql_invalid", Message: "字符串字面量未闭合"}
			}
			toks = append(toks, token{kind: 's', val: sb.String()})
		case c == '`':
			i++
			var sb strings.Builder
			closed := false
			for i < n {
				ch := sql[i]
				if ch == '`' {
					if i+1 < n && sql[i+1] == '`' {
						sb.WriteByte('`')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				sb.WriteByte(ch)
				i++
			}
			if !closed {
				return nil, &GuardError{Code: "sql_invalid", Message: "反引号标识符未闭合"}
			}
			toks = append(toks, token{kind: 'w', val: strings.ToLower(sb.String()), quoted: true})
		case isIdentStart(rune(c)):
			start := i
			i++
			for i < n && isIdentPart(rune(sql[i])) {
				i++
			}
			toks = append(toks, token{kind: 'w', val: strings.ToLower(sql[start:i])})
		case c >= '0' && c <= '9':
			start := i
			i++
			for i < n && ((sql[i] >= '0' && sql[i] <= '9') || sql[i] == '.') {
				i++
			}
			toks = append(toks, token{kind: 'n', val: sql[start:i]})
		default:
			toks = append(toks, token{kind: 'p', val: string(c)})
			i++
		}
	}
	return toks, nil
}

func isIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }

func isIdentPart(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func lowerSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, it := range items {
		it = strings.ToLower(strings.TrimSpace(it))
		if it != "" {
			out[it] = true
		}
	}
	return out
}
