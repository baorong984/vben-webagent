package dataquery

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testOfflineDemoSpec(t *testing.T) *OfflineDemoSpec {
	t.Helper()
	spec, err := LoadOfflineDemo(filepath.Join("..", "..", "..", "assets", "runtime", "offline-demo.json"))
	if err != nil {
		t.Fatalf("load offline demo asset: %v", err)
	}
	return spec
}

func testExecutor(t *testing.T, maxRows int) *Executor {
	t.Helper()
	ex, err := NewExecutor(ExecutorConfig{
		Driver:  "sqlite",
		DSN:     filepath.Join(t.TempDir(), "demo.db"),
		Timeout: 5 * time.Second,
		Guard: GuardConfig{
			AllowedTables: []string{"demo_tickets", "demo_customers"},
			DenyColumns:   []string{"password", "secret"},
			MaxRows:       maxRows,
		},
		MaskColumns: []string{"contact_phone"},
		SeedDemo:    true,
		OfflineDemo: testOfflineDemoSpec(t),
	})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}
	t.Cleanup(func() { _ = ex.Close() })
	return ex
}

func TestExecuteDemoQuery(t *testing.T) {
	ex := testExecutor(t, 100)
	in := ex.DemoQuery()
	res, xerr := ex.Execute(context.Background(), in)
	if xerr != nil {
		t.Fatalf("unexpected exec error: %+v", xerr)
	}
	if res.Total != 4 || len(res.Rows) != 4 {
		t.Fatalf("total=%d rows=%d, want 4 status groups", res.Total, len(res.Rows))
	}
	if res.Truncated {
		t.Fatalf("truncated should be false")
	}
	if !strings.Contains(strings.ToUpper(res.ExecutedSQL), "LIMIT 101") {
		t.Fatalf("expected guard to append LIMIT 101, got %q", res.ExecutedSQL)
	}
	if len(res.Columns) != 3 || res.Columns[0].Label != "状态" {
		t.Fatalf("unexpected columns: %+v", res.Columns)
	}
}

func TestExecuteMaskAndTruncate(t *testing.T) {
	ex := testExecutor(t, 10)
	in := DataQueryInput{
		SQLDraft: "SELECT id, contact_phone FROM demo_tickets ORDER BY id",
		Tables:   []string{"demo_tickets"},
		Columns: []DataQueryColumn{
			{Name: "id", Label: "ID"},
			{Name: "contact_phone", Label: "联系电话"},
		},
		Title: "演示脱敏",
	}
	res, xerr := ex.Execute(context.Background(), in)
	if xerr != nil {
		t.Fatalf("unexpected exec error: %+v", xerr)
	}
	if !res.Truncated || res.Total != 10 {
		t.Fatalf("expected truncated 10 rows, got total=%d truncated=%v", res.Total, res.Truncated)
	}
	phone, ok := res.Rows[0][1].(string)
	if !ok || !strings.Contains(phone, "****") {
		t.Fatalf("expected masked phone, got %#v", res.Rows[0][1])
	}
	if res.Rows[0][0].(int64) != 1 {
		t.Fatalf("expected numeric id 1, got %#v", res.Rows[0][0])
	}
}

func TestExecuteRejections(t *testing.T) {
	ex := testExecutor(t, 100)
	longCols := []DataQueryColumn{{Name: "x", Label: "x"}}

	cases := []struct {
		name     string
		in       DataQueryInput
		wantCode string
		status   string
	}{
		{
			name:     "guard rejected for non whitelisted table",
			in:       DataQueryInput{SQLDraft: "SELECT id FROM users", Tables: []string{"users"}, Columns: []DataQueryColumn{{Name: "id", Label: "ID"}}},
			wantCode: "table_not_allowed",
			status:   "rejected",
		},
		{
			name:     "declared table not whitelisted",
			in:       DataQueryInput{SQLDraft: "SELECT id FROM demo_tickets", Tables: []string{"roles"}, Columns: []DataQueryColumn{{Name: "id", Label: "ID"}}},
			wantCode: "table_not_allowed",
			status:   "rejected",
		},
		{
			name:     "referenced table not declared",
			in:       DataQueryInput{SQLDraft: "SELECT id FROM demo_tickets", Tables: []string{"demo_customers"}, Columns: []DataQueryColumn{{Name: "id", Label: "ID"}}},
			wantCode: "table_set_mismatch",
			status:   "rejected",
		},
		{
			name:     "shape mismatch on column names",
			in:       DataQueryInput{SQLDraft: "SELECT id FROM demo_tickets", Tables: []string{"demo_tickets"}, Columns: longCols},
			wantCode: "result_shape_mismatch",
			status:   "error",
		},
		{
			name:     "denied column",
			in:       DataQueryInput{SQLDraft: "SELECT password FROM demo_tickets", Tables: []string{"demo_tickets"}, Columns: longCols},
			wantCode: "column_denied",
			status:   "rejected",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, xerr := ex.Execute(context.Background(), tc.in)
			if xerr == nil {
				t.Fatalf("expected error")
			}
			if xerr.Code != tc.wantCode || xerr.GuardStatus != tc.status {
				t.Fatalf("got code=%s status=%s, want code=%s status=%s", xerr.Code, xerr.GuardStatus, tc.wantCode, tc.status)
			}
		})
	}
}

func TestRenderText(t *testing.T) {
	cols := []DataQueryColumn{{Name: "status", Label: "状态"}, {Name: "cnt", Label: "数量"}}
	if got := RenderText(cols, nil); got != "未查询到符合条件的数据。" {
		t.Fatalf("unexpected empty render: %q", got)
	}
	if got := RenderText(cols[:1], [][]any{{"open"}}); got != "状态：open" {
		t.Fatalf("unexpected scalar render: %q", got)
	}
	got := RenderText(cols, [][]any{{"open", 3}, {"closed", 5}})
	if got != "状态 open，数量 3；状态 closed，数量 5" {
		t.Fatalf("unexpected render: %q", got)
	}
}
