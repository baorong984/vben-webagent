package dataquery

import (
	"strings"
	"testing"
)

func baseGuardConfig() GuardConfig {
	return GuardConfig{
		AllowedTables: []string{"demo_tickets", "demo_customers"},
		DenyColumns:   []string{"password", "secret"},
		MaxRows:       1000,
	}
}

func TestGuardAllowsReadOnlyQueries(t *testing.T) {
	cases := []struct {
		name       string
		sql        string
		wantTables []string
		wantLimit  bool
	}{
		{
			name:       "simple select appends limit",
			sql:        "SELECT id, title FROM demo_tickets",
			wantTables: []string{"demo_tickets"},
			wantLimit:  true,
		},
		{
			name:       "existing limit kept",
			sql:        "SELECT status, COUNT(*) AS cnt FROM demo_tickets GROUP BY status LIMIT 10",
			wantTables: []string{"demo_tickets"},
			wantLimit:  false,
		},
		{
			name:       "cte name is not a real table",
			sql:        "WITH summary AS (SELECT status, COUNT(*) AS cnt FROM demo_tickets GROUP BY status) SELECT * FROM summary LIMIT 10",
			wantTables: []string{"demo_tickets"},
			wantLimit:  false,
		},
		{
			name:       "join with backticks and alias",
			sql:        "SELECT t.id, c.name FROM demo_tickets t JOIN `demo_customers` c ON c.id = t.customer_id WHERE t.status = 'open'",
			wantTables: []string{"demo_tickets", "demo_customers"},
			wantLimit:  true,
		},
		{
			name:       "comma join",
			sql:        "SELECT a.id, b.name FROM demo_tickets a, demo_customers b WHERE a.customer_id = b.id",
			wantTables: []string{"demo_tickets", "demo_customers"},
			wantLimit:  true,
		},
		{
			name:       "subquery in where and derived table",
			sql:        "SELECT x.status FROM (SELECT status FROM demo_tickets WHERE customer_id IN (SELECT id FROM demo_customers)) AS x",
			wantTables: []string{"demo_tickets", "demo_customers"},
			wantLimit:  true,
		},
		{
			name:       "extract from expression is not a table clause",
			sql:        "SELECT EXTRACT(YEAR FROM created_date) AS y, COUNT(*) AS cnt FROM demo_tickets GROUP BY y",
			wantTables: []string{"demo_tickets"},
			wantLimit:  true,
		},
		{
			name:       "keyword inside string literal is ignored",
			sql:        "SELECT * FROM demo_tickets WHERE title = 'delete all records'",
			wantTables: []string{"demo_tickets"},
			wantLimit:  true,
		},
		{
			name:       "trailing semicolon accepted",
			sql:        "SELECT id FROM demo_tickets LIMIT 5;",
			wantTables: []string{"demo_tickets"},
			wantLimit:  false,
		},
		{
			name:       "double-quoted string with backslash escape keeps tokenizer in sync",
			sql:        `SELECT id FROM demo_tickets WHERE title = "quote \" delete ; drop"`,
			wantTables: []string{"demo_tickets"},
			wantLimit:  true,
		},
		{
			name:       "union all without trailing limit appends outer limit",
			sql:        "SELECT id FROM demo_tickets UNION ALL SELECT id FROM demo_customers",
			wantTables: []string{"demo_tickets", "demo_customers"},
			wantLimit:  true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, gerr := Guard(tc.sql, baseGuardConfig())
			if gerr != nil {
				t.Fatalf("unexpected guard error: %+v", gerr)
			}
			if len(res.Tables) != len(tc.wantTables) {
				t.Fatalf("tables = %v, want %v", res.Tables, tc.wantTables)
			}
			for i := range tc.wantTables {
				if res.Tables[i] != tc.wantTables[i] {
					t.Fatalf("tables = %v, want %v", res.Tables, tc.wantTables)
				}
			}
			hasLimit := strings.Contains(strings.ToUpper(res.SQL), "LIMIT 1001")
			if hasLimit != tc.wantLimit {
				t.Fatalf("sql=%q appendedLimit=%v want %v", res.SQL, hasLimit, tc.wantLimit)
			}
		})
	}
}

func TestGuardRejectsUnsafeQueries(t *testing.T) {
	cases := []struct {
		name     string
		sql      string
		wantCode string
	}{
		{"delete", "DELETE FROM demo_tickets", "sql_not_read_only"},
		{"update", "UPDATE demo_tickets SET status = 'closed'", "sql_not_read_only"},
		{"select into outfile", "SELECT * FROM demo_tickets INTO OUTFILE '/tmp/x'", "sql_keyword_blocked"},
		{"stacked statement", "SELECT id FROM demo_tickets; SELECT id FROM demo_customers", "sql_multiple_statements"},
		{"non whitelisted table", "SELECT * FROM users", "table_not_allowed"},
		{"subquery non whitelisted", "SELECT id FROM demo_tickets WHERE customer_id IN (SELECT id FROM users)", "table_not_allowed"},
		{"denied column", "SELECT password FROM demo_tickets", "column_denied"},
		{"mysql executable comment", "SELECT /*!50000 * FROM demo_tickets", "sql_comment_blocked"},
		{"oversized limit", "SELECT id FROM demo_tickets LIMIT 5000", "limit_exceeded"},
		{"comma limit over cap", "SELECT id FROM demo_tickets LIMIT 0, 5000", "limit_exceeded"},
		{"empty", "   ", "sql_empty"},
		{"write hidden in cte", "WITH x AS (DELETE FROM demo_tickets) SELECT * FROM x", "sql_keyword_blocked"},
		{"trailing semicolon then comment", "SELECT id FROM demo_tickets; -- trailing", "sql_multiple_statements"},
		{"union after unparenthesized top-level limit", "SELECT id FROM demo_tickets LIMIT 5 UNION ALL SELECT id FROM demo_tickets", "sql_invalid"},
		{"tableless metadata probe", "SELECT sqlite_version()", "table_not_allowed"},
		{"tableless constant select", "SELECT 1 AS x", "table_not_allowed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, gerr := Guard(tc.sql, baseGuardConfig())
			if gerr == nil {
				t.Fatalf("expected rejection for %q", tc.sql)
			}
			if gerr.Code != tc.wantCode {
				t.Fatalf("code = %s, want %s (message: %s)", gerr.Code, tc.wantCode, gerr.Message)
			}
		})
	}
}
