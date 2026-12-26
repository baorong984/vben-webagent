package dataquery

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestToolRegistryValidationAndExecution(t *testing.T) {
	dir := t.TempDir()
	ex, err := NewExecutor(ExecutorConfig{
		Driver:      "sqlite",
		DSN:         filepath.Join(dir, "records.db"),
		Timeout:     3 * time.Second,
		MaskColumns: []string{"phone"},
		Guard: GuardConfig{
			AllowedTables: []string{"record_items"},
			DenyColumns:   []string{"secret"},
			MaxRows:       50,
		},
	})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}
	defer ex.Close()

	if _, err := ex.DB().Exec(`
		CREATE TABLE record_items (id INTEGER PRIMARY KEY, status TEXT NOT NULL, amount REAL NOT NULL, phone TEXT);
		INSERT INTO record_items(id, status, amount, phone) VALUES
			(1, 'open', 100.5, '13800138000'),
			(2, 'open', 49.5, '13900139000'),
			(3, 'closed', 300.0, '13700137000');
	`); err != nil {
		t.Fatalf("seed sqlite: %v", err)
	}

	specJSON := []byte(`{
		"version": "1.0.0",
		"tools": [
			{
				"name": "record_summary",
				"title": "记录汇总",
				"description": "按状态汇总数量与金额",
				"stage": "P1",
				"access": "read",
				"requiresConfirm": false,
				"parameters": {
					"type": "object",
					"additionalProperties": false,
					"properties": {
						"status": {
							"type": "string",
							"description": "记录状态",
							"enum": ["open", "closed"]
						}
					}
				},
				"outputs": [
					{"name": "item_count", "type": "integer", "unit": "条", "exposure": "metric", "description": "记录数"},
					{"name": "total_amount", "type": "number", "unit": "元", "exposure": "metric", "description": "总金额"}
				],
				"tables": ["record_items"],
				"columns": [
					{"name": "item_count", "label": "记录数"},
					{"name": "total_amount", "label": "总金额"}
				],
				"baseSql": "SELECT COUNT(*) AS item_count, COALESCE(SUM(amount), 0) AS total_amount FROM record_items",
				"filters": [
					{"param": "status", "expr": "status = ?"}
				]
			}
		]
	}`)

	reg, err := NewToolRegistryFromJSON(specJSON, ex)
	if err != nil {
		t.Fatalf("new tool registry: %v", err)
	}
	if len(reg.List()) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(reg.List()))
	}

	// All rows summary
	res, xerr := reg.Execute(context.Background(), "record_summary", nil)
	if xerr != nil {
		t.Fatalf("execute all: %v", xerr)
	}
	if res.Query.Total != 1 || res.Metrics[0]["item_count"] != int64(3) || res.Metrics[0]["total_amount"] != 450.0 {
		t.Fatalf("unexpected metrics: %+v", res.Metrics)
	}

	// Filtered by enum
	filtered, xerr := reg.Execute(context.Background(), "record_summary", map[string]any{"status": "open"})
	if xerr != nil {
		t.Fatalf("execute filtered: %v", xerr)
	}
	if filtered.Metrics[0]["item_count"] != int64(2) || filtered.Metrics[0]["total_amount"] != 150.0 {
		t.Fatalf("unexpected filtered metrics: %+v", filtered.Metrics)
	}

	// Invalid enum rejected
	if _, xerr := reg.Execute(context.Background(), "record_summary", map[string]any{"status": "open' OR 1=1--"}); xerr == nil || xerr.Code != "invalid_tool_args" {
		t.Fatalf("expected enum rejection, got %+v", xerr)
	}

	// Unknown property rejected
	if _, xerr := reg.Execute(context.Background(), "record_summary", map[string]any{"extra": 1}); xerr == nil || xerr.Code != "invalid_tool_args" {
		t.Fatalf("expected unknown arg rejection, got %+v", xerr)
	}

	// Unknown tool rejected
	if _, xerr := reg.Execute(context.Background(), "missing_tool", nil); xerr == nil || xerr.Code != "tool_not_found" {
		t.Fatalf("expected tool_not_found, got %+v", xerr)
	}
}
