package app

import (
	"fmt"
	"path/filepath"
	"testing"

	"webagent-console/gateway/internal/config"
)

func newExpandedTestServer(t *testing.T) (*Server, string, string) {
	t.Helper()
	_, ts := newTestServer(t, func(cfg *config.Config) {
		cfg.DataQueryAllowedTables = []string{"demo_tickets", "demo_customers", "demo_orders"}
		cfg.DataToolsPath = filepath.Join("..", "..", "..", "assets", "runtime", "data-tools.json")
		cfg.FrontendKBDir = filepath.Join("..", "..", "..", "assets", "knowledge", "frontend-kb")
		cfg.BackendKBDir = filepath.Join("..", "..", "..", "assets", "knowledge", "backend-kb")
		cfg.ContractsDir = filepath.Join("..", "..", "..", "assets", "contracts")
	})
	admin := loginToken(t, ts.URL, "admin", "admin123")
	operator := loginToken(t, ts.URL, "operator", "operator123")
	return nil, ts.URL, admin + "|" + operator
}

func TestExpandedEnterpriseModulesAndMCP(t *testing.T) {
	_, base, tokens := newExpandedTestServer(t)
	var admin, operator string
	fmt.Sscanf(tokens, "%s", &admin)
	for i := 0; i < len(tokens); i++ {
		if tokens[i] == '|' {
			admin = tokens[:i]
			operator = tokens[i+1:]
			break
		}
	}

	// 1) Orders CRUD
	status, ordersList := callJSON(t, "GET", base+"/api/biz/orders", nil, admin)
	if status != 200 || ordersList["data"].(map[string]any)["total"].(float64) < 1 {
		t.Fatalf("list orders failed: %d %v", status, ordersList)
	}
	status, orderCreated := callJSON(t, "POST", base+"/api/biz/orders", map[string]any{
		"customerId":   1,
		"title":        "集成测试合同订单",
		"productType":  "企业版",
		"status":       "pending",
		"amount":       88000,
		"ownerName":    "测试销售",
		"contactPhone": "13800138999",
		"signedDate":   "2026-12-26",
	}, admin)
	if status != 200 {
		t.Fatalf("create order failed: %d %v", status, orderCreated)
	}
	oid := int64(orderCreated["data"].(map[string]any)["id"].(float64))
	if st, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/biz/orders/%d", base, oid), nil, admin); st != 200 {
		t.Fatalf("delete order failed: %d", st)
	}

	// 2) Notices & Settings CRUD
	st, nCreated := callJSON(t, "POST", base+"/api/system/notices", map[string]any{
		"title": "测试公告", "category": "system", "level": "important", "content": "公告正文", "pinned": true, "status": "published",
	}, admin)
	if st != 200 {
		t.Fatalf("create notice failed: %d %v", st, nCreated)
	}
	if st, pub := callJSON(t, "GET", base+"/api/notices/published", nil, operator); st != 200 || len(pub["data"].(map[string]any)["items"].([]any)) == 0 {
		t.Fatalf("published notices failed: %d %v", st, pub)
	}

	st, sList := callJSON(t, "GET", base+"/api/system/settings", nil, admin)
	if st != 200 || len(sList["data"].(map[string]any)["items"].([]any)) < 4 {
		t.Fatalf("settings list failed: %d %v", st, sList)
	}

	// 3) P1 Runtime Data Tools execution
	st, toolList := callJSON(t, "GET", base+"/api/tools/runtime", nil, admin)
	if st != 200 || len(toolList["data"].(map[string]any)["items"].([]any)) != 3 {
		t.Fatalf("runtime tools list failed: %d %v", st, toolList)
	}
	st, toolRes := callJSON(t, "POST", base+"/api/tools/execute", map[string]any{
		"tool": "demo_order_summary", "args": map[string]any{},
	}, admin)
	if st != 200 || toolRes["data"].(map[string]any)["total"].(float64) != 1 {
		t.Fatalf("runtime tool execute failed: %d %v", st, toolRes)
	}

	// 4) Built-in Benchmark & Eval Dataset Export
	st, bench := callJSON(t, "POST", base+"/api/evals/benchmark", nil, admin)
	if st != 200 || bench["data"].(map[string]any)["status"] != "passed" {
		t.Fatalf("benchmark failed: %d %v", st, bench)
	}
	st, ds := callJSON(t, "GET", base+"/api/evals/dataset?limit=20", nil, admin)
	if st != 200 || ds["data"].(map[string]any)["datasetVersion"] != "1.0.0" {
		t.Fatalf("eval dataset export failed: %d %v", st, ds)
	}

	// 5) Approval queue + headless execution
	st, appCreated := callJSON(t, "POST", base+"/api/approvals", map[string]any{
		"workflowId": "customers__create",
		"source":     "mcp",
		"payload":    map[string]any{"name": "审批新建客户", "region": "华东"},
		"reason":     "自动化审批流验证",
	}, operator)
	if st != 200 {
		t.Fatalf("create approval failed: %d %v", st, appCreated)
	}
	appID := int64(appCreated["data"].(map[string]any)["id"].(float64))
	// Operator cannot approve
	if st, _ := callJSON(t, "POST", fmt.Sprintf("%s/api/approvals/%d/review", base, appID), map[string]any{"decision": "approve"}, operator); st != 403 {
		t.Fatalf("expected 403 for operator review, got %d", st)
	}
	// Admin approves -> auto executes customers__create
	if st, rev := callJSON(t, "POST", fmt.Sprintf("%s/api/approvals/%d/review", base, appID), map[string]any{"decision": "approve", "comment": "同意"}, admin); st != 200 || rev["data"].(map[string]any)["status"] != "approved" {
		t.Fatalf("admin review failed: %d %v", st, rev)
	}

	// 6) MCP Server: discovery, token minting, initialize, tools/list RBAC diff, tools/call, resources/read
	st, disc := callJSON(t, "GET", base+"/api/mcp", nil, "")
	if st != 200 || disc["name"] != "webagent-console-mcp" {
		t.Fatalf("mcp discovery failed: %d %v", st, disc)
	}
	st, tokCreated := callJSON(t, "POST", base+"/api/mcp/tokens", map[string]any{"name": "unit-test", "expiresInDays": 30}, admin)
	if st != 200 {
		t.Fatalf("create mcp token failed: %d %v", st, tokCreated)
	}
	mcpToken := tokCreated["data"].(map[string]any)["token"].(string)

	st, initResp := callJSON(t, "POST", base+"/api/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-03-26"},
	}, mcpToken)
	if st != 200 || initResp["result"] == nil {
		t.Fatalf("mcp initialize failed: %d %v", st, initResp)
	}

	st, adminTools := callJSON(t, "POST", base+"/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"}, mcpToken)
	if st != 200 {
		t.Fatalf("mcp admin tools/list failed: %d %v", st, adminTools)
	}
	adminCount := len(adminTools["result"].(map[string]any)["tools"].([]any))

	st, opTools := callJSON(t, "POST", base+"/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/list"}, operator)
	if st != 200 {
		t.Fatalf("mcp operator tools/list failed: %d %v", st, opTools)
	}
	opCount := len(opTools["result"].(map[string]any)["tools"].([]any))
	if adminCount <= opCount {
		t.Fatalf("expected RBAC-filtered MCP tools: admin=%d should exceed operator=%d", adminCount, opCount)
	}

	st, callRes := callJSON(t, "POST", base+"/api/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{"name": "datatool__demo_order_summary", "arguments": map[string]any{}},
	}, mcpToken)
	if st != 200 || callRes["result"].(map[string]any)["isError"] == true {
		t.Fatalf("mcp tool call failed: %d %v", st, callRes)
	}

	st, resRead := callJSON(t, "POST", base+"/api/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "resources/read",
		"params": map[string]any{"uri": "webagent://kb/backend/schema"},
	}, mcpToken)
	if st != 200 || len(resRead["result"].(map[string]any)["contents"].([]any)) != 1 {
		t.Fatalf("mcp resource read failed: %d %v", st, resRead)
	}

	// Revoke token -> subsequent call rejected
	tokID := int64(tokCreated["data"].(map[string]any)["id"].(float64))
	if st, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/mcp/tokens/%d", base, tokID), nil, admin); st != 200 {
		t.Fatalf("revoke mcp token failed: %d", st)
	}
	if st, _ := callJSON(t, "POST", base+"/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 6, "method": "ping"}, mcpToken); st != 401 {
		t.Fatalf("expected 401 after revoking mcp token, got %d", st)
	}
}
