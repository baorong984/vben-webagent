package app

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"webagent-console/gateway/internal/config"
)

func baseConfig(t *testing.T) *config.Config {
	t.Helper()
	dir := t.TempDir()
	return &config.Config{
		GatewayAddr:              ":0",
		DBDriver:                 "sqlite",
		DBPath:                   filepath.Join(dir, "gateway.db"),
		JWTSecret:                "unit-test-secret",
		TokenTTLHours:            1,
		ControlBaseURL:           "",
		WebDistPath:              "",
		CORSOrigins:              []string{"http://localhost:5666"},
		LabBaseURL:               "",
		LabAPIKey:                "",
		LabTimeoutSeconds:        10,
		DataQueryDriver:          "sqlite",
		DataQueryDSN:             filepath.Join(dir, "demo.db"),
		DataQueryAllowedTables:   []string{"demo_tickets", "demo_customers"},
		DataQueryDenyColumns:     []string{"password", "secret"},
		DataQueryMaskColumns:     []string{"contact_phone"},
		DataQueryMaxRows:         100,
		DataQueryTimeoutSeconds:  5,
		DataQuerySeedDemo:        true,
		BusinessDBDriver:         "sqlite",
		BusinessDBDSN:            filepath.Join(dir, "demo.db"),
		RecommendQuestionsPath:   filepath.Join(dir, "questions.json"),
		DataQueryOfflineDemoPath: filepath.Join("..", "..", "..", "assets", "runtime", "offline-demo.json"),
	}
}

func newTestServer(t *testing.T, mutate func(cfg *config.Config)) (*Server, *httptest.Server) {
	t.Helper()
	cfg := baseConfig(t)
	if mutate != nil {
		mutate(cfg)
	}
	srv, err := New(cfg)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		ts.Close()
		srv.Close()
	})
	return srv, ts
}

func callJSON(t *testing.T, method, url string, payload any, token string) (int, map[string]any) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func loginToken(t *testing.T, base, username, password string) string {
	t.Helper()
	status, body := callJSON(t, "POST", base+"/api/auth/login", map[string]string{"username": username, "password": password}, "")
	if status != 200 {
		t.Fatalf("login %s failed: status=%d body=%v", username, status, body)
	}
	data, _ := body["data"].(map[string]any)
	token, _ := data["accessToken"].(string)
	if token == "" {
		t.Fatalf("login %s returned empty token", username)
	}
	return token
}

type sseFrame struct {
	Event string
	Data  string
}

func postSSE(t *testing.T, base, path string, payload any, token string) (int, []sseFrame) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal sse payload: %v", err)
	}
	req, err := http.NewRequest("POST", base+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("new sse request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post sse: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return resp.StatusCode, nil
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	frames := make([]sseFrame, 0, 16)
	ev := ""
	data := make([]string, 0, 1)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if ev != "" || len(data) > 0 {
				frames = append(frames, sseFrame{Event: ev, Data: strings.Join(data, "\n")})
			}
			ev = ""
			data = data[:0]
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			ev = strings.TrimSpace(line[len("event:"):])
		} else if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimSpace(line[len("data:"):]))
		}
	}
	if ev != "" || len(data) > 0 {
		frames = append(frames, sseFrame{Event: ev, Data: strings.Join(data, "\n")})
	}
	return resp.StatusCode, frames
}

func frameEvents(frames []sseFrame) []string {
	out := make([]string, len(frames))
	for i, f := range frames {
		out[i] = f.Event
	}
	return out
}

func firstFrame(t *testing.T, frames []sseFrame, event string) map[string]any {
	t.Helper()
	for _, f := range frames {
		if f.Event == event {
			out := map[string]any{}
			if err := json.Unmarshal([]byte(f.Data), &out); err != nil {
				t.Fatalf("frame %s invalid json: %v (%s)", event, err, f.Data)
			}
			return out
		}
	}
	t.Fatalf("frame %s not found in %v", event, frameEvents(frames))
	return nil
}

func containsString(items []any, want string) bool {
	for _, item := range items {
		if s, ok := item.(string); ok && s == want {
			return true
		}
	}
	return false
}

func TestAuthRBACAndMenus(t *testing.T) {
	_, ts := newTestServer(t, nil)
	base := ts.URL

	if status, _ := callJSON(t, "POST", base+"/api/auth/login", map[string]string{"username": "admin", "password": "wrong"}, ""); status != 401 {
		t.Fatalf("bad password status=%d, want 401", status)
	}
	if status, _ := callJSON(t, "GET", base+"/api/menu/all", nil, ""); status != 401 {
		t.Fatalf("unauthorized menu status=%d, want 401", status)
	}

	admin := loginToken(t, base, "admin", "admin123")
	operator := loginToken(t, base, "operator", "operator123")

	_, info := callJSON(t, "GET", base+"/api/user/info", nil, admin)
	infoData := info["data"].(map[string]any)
	if infoData["username"] != "admin" {
		t.Fatalf("unexpected user info: %v", infoData)
	}
	_, codes := callJSON(t, "GET", base+"/api/auth/codes", nil, admin)
	if !containsString(codes["data"].(map[string]any)["codes"].([]any), "*") {
		t.Fatalf("admin must hold wildcard permission: %v", codes)
	}

	flatten := func(token string) map[string]bool {
		_, body := callJSON(t, "GET", base+"/api/menu/all", nil, token)
		out := map[string]bool{}
		var walk func(nodes []any)
		walk = func(nodes []any) {
			for _, raw := range nodes {
				node := raw.(map[string]any)
				out[node["path"].(string)] = true
				if kids, ok := node["children"].([]any); ok {
					walk(kids)
				}
			}
		}
		data := body["data"].(map[string]any)
		walk(data["menus"].([]any))
		return out
	}
	adminPaths := flatten(admin)
	for _, want := range []string{"/dashboard", "/assistant", "/conversations", "/workflows", "/kb", "/tools", "/models", "/evals", "/system/users", "/system/roles", "/system/menus"} {
		if !adminPaths[want] {
			t.Fatalf("admin menu missing %s: %v", want, adminPaths)
		}
	}
	opPaths := flatten(operator)
	if !opPaths["/customers"] || !opPaths["/tickets"] || opPaths["/assistant"] || opPaths["/system/users"] || opPaths["/system/roles"] {
		t.Fatalf("operator menu filter wrong: %v", opPaths)
	}
	if status, _ := callJSON(t, "GET", base+"/api/system/users", nil, operator); status != 403 {
		t.Fatalf("operator system users status=%d, want 403", status)
	}
	if status, _ := callJSON(t, "POST", base+"/api/conversations/batch-delete", map[string]any{"ids": []int{1}}, operator); status != 403 {
		t.Fatalf("operator delete status=%d, want 403", status)
	}

	// User CRUD via admin.
	status, created := callJSON(t, "POST", base+"/api/system/users", map[string]any{
		"username": "tester1", "realName": "测试员", "password": "tester123", "roleId": 2,
	}, admin)
	if status != 200 {
		t.Fatalf("create user: status=%d body=%v", status, created)
	}
	_ = loginToken(t, base, "tester1", "tester123")
	uid := created["data"].(map[string]any)["id"].(float64)
	status, _ = callJSON(t, "PUT", fmt.Sprintf("%s/api/system/users/%.0f", base, uid), map[string]any{
		"realName": "测试员2", "roleId": 2, "status": 1, "password": "tester456",
	}, admin)
	if status != 200 {
		t.Fatalf("update user status=%d", status)
	}
	_ = loginToken(t, base, "tester1", "tester456")
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/system/users/%.0f", base, uid), nil, admin); status != 200 {
		t.Fatalf("delete user status=%d", status)
	}
}

func TestStrictAssistantValidation(t *testing.T) {
	_, ts := newTestServer(t, nil)
	admin := loginToken(t, ts.URL, "admin", "admin123")

	cases := []map[string]any{
		{"question": "hi", "context": map[string]any{"authorized_paths": []string{"/system/users"}}},
		{"question": "hi", "extra": 1},
		{"question": "   "},
		{"question": "hi", "conversation_id": -1},
		{"question": "hi", "context": map[string]any{"page_context": map[string]any{"m": "not-an-object"}}},
	}
	for _, payload := range cases {
		status, _ := callJSON(t, "POST", ts.URL+"/api/assistant/stream", payload, admin)
		if status != 422 {
			t.Fatalf("payload %v: status=%d, want 422", payload, status)
		}
	}
}

func TestOfflineDemoStreamAndDataQuery(t *testing.T) {
	_, ts := newTestServer(t, nil)
	base := ts.URL
	admin := loginToken(t, base, "admin", "admin123")

	_, frames := postSSE(t, base, "/api/assistant/stream", map[string]any{
		"question": "你好",
		"context": map[string]any{
			"current_path":  "/assistant",
			"current_title": "助手调试台",
			"page_context":  map[string]any{"assistant-playground": map[string]any{"source": "unit"}},
		},
	}, admin)
	events := frameEvents(frames)
	if events[0] != "meta" || events[len(events)-1] != "done" {
		t.Fatalf("unexpected chat frames: %v", events)
	}
	meta := firstFrame(t, frames, "meta")
	convID := int(meta["conversation_id"].(float64))
	if convID <= 0 {
		t.Fatalf("conversation_id = %v", convID)
	}
	var answer strings.Builder
	for _, f := range frames {
		if f.Event == "delta" {
			var delta struct {
				Content string `json:"content"`
			}
			_ = json.Unmarshal([]byte(f.Data), &delta)
			answer.WriteString(delta.Content)
		}
	}
	if !strings.Contains(answer.String(), "离线演示模式") {
		t.Fatalf("unexpected demo answer: %q", answer.String())
	}

	_, frames = postSSE(t, base, "/api/assistant/stream", map[string]any{
		"conversation_id": convID,
		"question":        "演示问数",
	}, admin)
	events = frameEvents(frames)
	if events[0] != "meta" || events[len(events)-1] != "done" {
		t.Fatalf("unexpected data query frames: %v", events)
	}
	for _, ev := range events {
		if ev == "data_query" {
			t.Fatalf("data_query frame must never reach the browser: %v", events)
		}
	}
	result := firstFrame(t, frames, "data_result")
	if result["title"] != "演示工单状态统计" {
		t.Fatalf("unexpected title: %v", result["title"])
	}
	rows := result["rows"].([]any)
	if len(rows) != 4 || result["total"].(float64) != 4 || result["truncated"].(bool) {
		t.Fatalf("unexpected rows/total/truncated: %v", result)
	}
	cols := result["columns"].([]any)
	if cols[0].(map[string]any)["label"] != "状态" {
		t.Fatalf("unexpected columns: %v", cols)
	}
	if spec, ok := result["chart_spec"]; !ok || spec != nil {
		t.Fatalf("demo chart_spec should be null: %v", result["chart_spec"])
	}

	_, msgs := callJSON(t, "GET", fmt.Sprintf("%s/api/conversations/%d/messages", base, convID), nil, admin)
	items := msgs["data"].(map[string]any)["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("messages len=%d, want 2", len(items))
	}
	second := items[1].(map[string]any)
	if second["scene"] != "data_query" || !strings.HasPrefix(second["answer"].(string), "[DATA_QUERY_EXECUTED]") {
		t.Fatalf("unexpected second message: %v", second)
	}

	_, audits := callJSON(t, "GET", base+"/api/audits", nil, admin)
	audit := audits["data"].(map[string]any)["items"].([]any)[0].(map[string]any)
	if audit["guardStatus"] != "ok" || audit["rowCount"].(float64) != 4 || !strings.Contains(audit["executedSql"].(string), "LIMIT 101") {
		t.Fatalf("unexpected audit: %v", audit)
	}

	_, dash := callJSON(t, "GET", base+"/api/dashboard/stats", nil, admin)
	stats := dash["data"].(map[string]any)
	if stats["recordCount"].(float64) != 2 || len(stats["trend"].([]any)) != 7 || stats["successRate"].(float64) != 100 {
		t.Fatalf("unexpected dashboard stats: %v", stats)
	}
}

func TestDataQueryTruncationAndMasking(t *testing.T) {
	_, ts := newTestServer(t, func(cfg *config.Config) {
		cfg.DataQueryMaxRows = 3
	})
	admin := loginToken(t, ts.URL, "admin", "admin123")
	_, frames := postSSE(t, ts.URL, "/api/assistant/stream", map[string]any{"question": "演示问数"}, admin)
	result := firstFrame(t, frames, "data_result")
	if len(result["rows"].([]any)) != 3 || result["truncated"] != true || result["total"].(float64) != 3 {
		t.Fatalf("expected truncation to 3 rows: %v", result)
	}
	_, audits := callJSON(t, "GET", ts.URL+"/api/audits", nil, admin)
	audit := audits["data"].(map[string]any)["items"].([]any)[0].(map[string]any)
	if audit["truncated"] != true || !strings.Contains(audit["executedSql"].(string), "LIMIT 4") {
		t.Fatalf("unexpected truncation audit: %v", audit)
	}
}

type mockLab struct {
	mu         sync.Mutex
	requireKey string
	streamReqs []map[string]any
	visReqs    []map[string]any
}

func (m *mockLab) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/assistant/stream", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+m.requireKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		payload := map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		m.mu.Lock()
		m.streamReqs = append(m.streamReqs, payload)
		m.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		emit := func(event string, data any) {
			raw, _ := json.Marshal(data)
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw)
			if flusher != nil {
				flusher.Flush()
			}
		}
		question, _ := payload["question"].(string)
		switch {
		case strings.Contains(question, "统计"):
			emit("status", map[string]string{"message": "正在生成问数 SQL"})
			emit("data_query", map[string]any{
				"sql_draft":    "SELECT status, COUNT(*) AS ticket_count FROM demo_tickets GROUP BY status ORDER BY ticket_count DESC, status ASC",
				"tables":       []string{"demo_tickets"},
				"columns":      []map[string]string{{"name": "status", "label": "状态"}, {"name": "ticket_count", "label": "工单数"}},
				"title":        "工单状态统计",
				"display_mode": "chart",
				"history_text": "[DATA_QUERY_EXECUTED] tables=[demo_tickets] sql=demo",
			})
			emit("done", map[string]any{})
		case strings.Contains(question, "工作流"):
			emit("status", map[string]string{"message": "正在匹配工作流"})
			emit("workflow", map[string]any{
				"selection":    map[string]any{"workflow_id": "open_assistant_playground", "params": map[string]any{"source": "unit"}},
				"history_text": "[WORKFLOW_SELECTED] workflow=open_assistant_playground",
			})
			emit("done", map[string]any{})
		case strings.Contains(question, "工具"):
			emit("tool_call", map[string]any{"tool": "demo_tool", "handle": "h", "args": map[string]any{}, "requires_confirm": false})
			emit("done", map[string]any{})
		default:
			emit("status", map[string]string{"message": "正在思考"})
			emit("delta", map[string]string{"content": "hello "})
			emit("delta", map[string]string{"content": "world"})
			emit("done", map[string]any{})
		}
	})
	mux.HandleFunc("/v1/data/visualize", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+m.requireKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		payload := map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		m.mu.Lock()
		m.visReqs = append(m.visReqs, payload)
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"summary": "mock 解读",
			"chart_spec": map[string]any{
				"chart_type":   "bar",
				"title":        "工单状态统计",
				"category_key": "status",
				"series":       []map[string]any{{"key": "ticket_count", "label": "工单数"}},
				"default_view": "chart",
			},
		})
	})
	return mux
}

func TestLabRelayContractWithMockLab(t *testing.T) {
	lab := &mockLab{requireKey: "lab-secret"}
	labServer := httptest.NewServer(lab.handler())
	defer labServer.Close()

	_, ts := newTestServer(t, func(cfg *config.Config) {
		cfg.LabBaseURL = labServer.URL
		cfg.LabAPIKey = "lab-secret"
	})
	base := ts.URL
	admin := loginToken(t, base, "admin", "admin123")

	// 1) data_query + visualize + audit + server-side authorized_paths
	_, frames := postSSE(t, base, "/api/assistant/stream", map[string]any{
		"question": "帮我统计工单",
		"context": map[string]any{
			"current_path":  "/assistant",
			"current_title": "助手调试台",
			"page_context":  map[string]any{"assistant-playground": map[string]any{"source": "relay-unit"}},
		},
	}, admin)
	events := frameEvents(frames)
	if events[0] != "meta" || events[len(events)-1] != "done" {
		t.Fatalf("unexpected relay frames: %v", events)
	}
	for _, ev := range events {
		if ev == "data_query" {
			t.Fatalf("data_query leaked to browser: %v", events)
		}
	}
	meta := firstFrame(t, frames, "meta")
	convID := int(meta["conversation_id"].(float64))
	result := firstFrame(t, frames, "data_result")
	if result["summary"] != "mock 解读" || len(result["rows"].([]any)) != 4 {
		t.Fatalf("unexpected data_result: %v", result)
	}
	spec := result["chart_spec"].(map[string]any)
	if spec["chart_type"] != "bar" {
		t.Fatalf("unexpected chart_spec: %v", spec)
	}

	lab.mu.Lock()
	if len(lab.streamReqs) != 1 || len(lab.visReqs) != 1 {
		t.Fatalf("mock lab call counts: stream=%d visualize=%d", len(lab.streamReqs), len(lab.visReqs))
	}
	upstream := lab.streamReqs[0]
	visualize := lab.visReqs[0]
	lab.mu.Unlock()
	if len(upstream) != 3 {
		t.Fatalf("lab upstream must have exactly question/history/context: %v", upstream)
	}
	ctx := upstream["context"].(map[string]any)
	paths := ctx["authorized_paths"].([]any)
	if !containsString(paths, "/assistant") || !containsString(paths, "/system/users") {
		t.Fatalf("authorized_paths must be injected from RBAC: %v", paths)
	}
	if _, exists := ctx["authorized_paths"].([]any); !exists {
		t.Fatalf("authorized_paths must serialize as array")
	}
	pageCtx := ctx["page_context"].(map[string]any)["assistant-playground"].(map[string]any)
	if pageCtx["source"] != "relay-unit" {
		t.Fatalf("page_context not forwarded: %v", pageCtx)
	}
	if len(upstream["history"].([]any)) != 0 {
		t.Fatalf("first turn history should be empty: %v", upstream["history"])
	}
	if visualize["total_rows"].(float64) != 4 || len(visualize["rows_sample"].([]any)) != 4 {
		t.Fatalf("unexpected visualize request: %v", visualize)
	}

	// 2) workflow frame with history_text stripped + second-turn history assembly
	_, frames = postSSE(t, base, "/api/assistant/stream", map[string]any{
		"conversation_id": convID,
		"question":        "打开助手调试台工作流",
	}, admin)
	events = frameEvents(frames)
	if events[0] != "meta" || events[len(events)-1] != "done" {
		t.Fatalf("unexpected workflow frames: %v", events)
	}
	wf := firstFrame(t, frames, "workflow")
	if wf["workflow_id"] != "open_assistant_playground" {
		t.Fatalf("unexpected workflow selection: %v", wf)
	}
	if _, leaked := wf["history_text"]; leaked {
		t.Fatalf("workflow selection must not carry history_text: %v", wf)
	}
	lab.mu.Lock()
	upstream2 := lab.streamReqs[1]
	lab.mu.Unlock()
	history := upstream2["history"].([]any)
	if len(history) != 2 {
		t.Fatalf("second turn history len=%d, want 2: %v", len(history), history)
	}
	firstMsg := history[1].(map[string]any)
	if firstMsg["role"] != "assistant" || !strings.HasPrefix(firstMsg["content"].(string), "[DATA_QUERY_EXECUTED]") {
		t.Fatalf("second turn history must reuse side-channel answer: %v", firstMsg)
	}

	// 3) plain delta accumulation
	_, frames = postSSE(t, base, "/api/assistant/stream", map[string]any{
		"conversation_id": convID,
		"question":        "普通对话",
	}, admin)
	var text strings.Builder
	for _, f := range frames {
		if f.Event == "delta" {
			var delta struct {
				Content string `json:"content"`
			}
			_ = json.Unmarshal([]byte(f.Data), &delta)
			text.WriteString(delta.Content)
		}
	}
	if text.String() != "hello world" {
		t.Fatalf("unexpected delta text: %q", text.String())
	}

	// 4) tool_call is intercepted and never forwarded
	_, frames = postSSE(t, base, "/api/assistant/stream", map[string]any{
		"conversation_id": convID,
		"question":        "调用工具",
	}, admin)
	events = frameEvents(frames)
	for _, ev := range events {
		if ev == "tool_call" {
			t.Fatalf("tool_call must never reach browser: %v", events)
		}
	}
	toolErr := firstFrame(t, frames, "error")
	if toolErr["code"] != "not_implemented" {
		t.Fatalf("unexpected tool_call error: %v", toolErr)
	}

	// 5) persisted turns: data_query / workflow / chat
	_, msgs := callJSON(t, "GET", fmt.Sprintf("%s/api/conversations/%d/messages", base, convID), nil, admin)
	items := msgs["data"].(map[string]any)["items"].([]any)
	if len(items) < 3 {
		t.Fatalf("expected >=3 persisted turns, got %d", len(items))
	}
	scenes := []string{}
	for _, raw := range items {
		scenes = append(scenes, raw.(map[string]any)["scene"].(string))
	}
	if scenes[0] != "data_query" || scenes[1] != "workflow" || scenes[2] != "chat" {
		t.Fatalf("unexpected persisted scenes: %v", scenes)
	}
}

func TestLabRelayErrorBranches(t *testing.T) {
	// 401 from lab -> upstream_error with auth hint
	lab := &mockLab{requireKey: "expected-key"}
	labServer := httptest.NewServer(lab.handler())
	defer labServer.Close()
	_, ts := newTestServer(t, func(cfg *config.Config) {
		cfg.LabBaseURL = labServer.URL
		cfg.LabAPIKey = "wrong-key"
	})
	admin := loginToken(t, ts.URL, "admin", "admin123")
	_, frames := postSSE(t, ts.URL, "/api/assistant/stream", map[string]any{"question": "你好"}, admin)
	errFrame := firstFrame(t, frames, "error")
	if errFrame["code"] != "upstream_error" || !strings.Contains(errFrame["message"].(string), "鉴权失败") {
		t.Fatalf("unexpected auth error frame: %v", errFrame)
	}
	if frameEvents(frames)[len(frames)-1] != "done" {
		t.Fatalf("expected terminal done frame: %v", frameEvents(frames))
	}

	// Demo query probe works locally even with lab configured when DemoQueryEnabled=true
	_, ts2 := newTestServer(t, func(cfg *config.Config) {
		cfg.LabBaseURL = labServer.URL
		cfg.LabAPIKey = "expected-key"
		cfg.DemoQueryEnabled = true
	})
	admin2 := loginToken(t, ts2.URL, "admin", "admin123")
	lab.mu.Lock()
	before := len(lab.streamReqs)
	lab.mu.Unlock()
	_, frames = postSSE(t, ts2.URL, "/api/assistant/stream", map[string]any{"question": "演示问数"}, admin2)
	result := firstFrame(t, frames, "data_result")
	if result["title"] != "演示工单状态统计" {
		t.Fatalf("demo query probe should run locally: %v", result)
	}
	lab.mu.Lock()
	after := len(lab.streamReqs)
	lab.mu.Unlock()
	if after != before {
		t.Fatalf("demo query probe must not call lab (before=%d after=%d)", before, after)
	}
}

func TestRecommendQuestionsFromFile(t *testing.T) {
	_, ts := newTestServer(t, func(cfg *config.Config) {
		content := `{"items":[
			{"id":"open","label":"打开助手调试台","question":"打开助手调试台","permission":"assistant:view"},
			{"id":"secret","label":"系统用户","question":"打开用户管理","permission":"system:user:view"},
			{"id":"demo","label":"演示问数","question":"演示问数","permission":"assistant:view","demoOnly":true}
		]}`
		if err := os.WriteFile(cfg.RecommendQuestionsPath, []byte(content), 0o600); err != nil {
			t.Fatalf("write questions: %v", err)
		}
	})
	admin := loginToken(t, ts.URL, "admin", "admin123")
	operator := loginToken(t, ts.URL, "operator", "operator123")
	ids := func(token string) []string {
		_, body := callJSON(t, "GET", ts.URL+"/api/recommend/questions", nil, token)
		out := []string{}
		for _, raw := range body["data"].(map[string]any)["items"].([]any) {
			out = append(out, raw.(map[string]any)["id"].(string))
		}
		return out
	}
	if got := ids(admin); len(got) != 3 {
		t.Fatalf("admin should see all recommendations: %v", got)
	}
	if got := ids(operator); len(got) != 2 {
		t.Fatalf("operator should not see system:user:view item: %v", got)
	}
}

func TestBusinessCRUDAndAdminManagement(t *testing.T) {
	_, ts := newTestServer(t, nil)
	base := ts.URL
	admin := loginToken(t, base, "admin", "admin123")

	// dashboard business stats
	_, dash := callJSON(t, "GET", base+"/api/dashboard/stats", nil, admin)
	bizMap := dash["data"].(map[string]any)["business"].(map[string]any)
	if bizMap["customerCount"].(float64) != 8 || bizMap["ticketCount"].(float64) != 24 {
		t.Fatalf("unexpected business stats: %v", bizMap)
	}
	if len(bizMap["trend"].([]any)) != 7 || len(bizMap["statusBreakdown"].([]any)) != 4 || len(bizMap["recentTickets"].([]any)) == 0 {
		t.Fatalf("unexpected business chart data: %v", bizMap)
	}

	// customers CRUD
	status, created := callJSON(t, "POST", base+"/api/biz/customers", map[string]any{
		"name": "自动化客户", "region": "华东", "contactPhone": "13800009999",
	}, admin)
	if status != 200 {
		t.Fatalf("create customer: %d %v", status, created)
	}
	customerID := int64(created["data"].(map[string]any)["id"].(float64))
	_, list := callJSON(t, "GET", base+"/api/biz/customers?keyword="+"%E8%87%AA%E5%8A%A8%E5%8C%96", nil, admin)
	items := list["data"].(map[string]any)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["name"] != "自动化客户" {
		t.Fatalf("customer search failed: %v", items)
	}
	if status, _ := callJSON(t, "PUT", fmt.Sprintf("%s/api/biz/customers/%d", base, customerID), map[string]any{
		"name": "自动化客户2", "region": "华北", "contactPhone": "13800008888",
	}, admin); status != 200 {
		t.Fatalf("update customer status=%d", status)
	}
	if status, _ := callJSON(t, "DELETE", base+"/api/biz/customers/1", nil, admin); status != 422 {
		t.Fatalf("customer with tickets must not be deleted, status=%d", status)
	}

	// tickets CRUD
	status, ticketCreated := callJSON(t, "POST", base+"/api/biz/tickets", map[string]any{
		"customerId": customerID, "title": "自动化验收工单", "category": "巡检",
		"status": "open", "priority": "high", "amount": 1234.5,
		"contactPhone": "13800009999", "createdDate": "2026-12-23",
	}, admin)
	if status != 200 {
		t.Fatalf("create ticket: %d %v", status, ticketCreated)
	}
	ticketID := int64(ticketCreated["data"].(map[string]any)["id"].(float64))
	_, ticketList := callJSON(t, "GET", base+"/api/biz/tickets?status=open&category=%E5%B7%A1%E6%A3%80&priority=high&keyword=%E8%87%AA%E5%8A%A8%E5%8C%96", nil, admin)
	tItems := ticketList["data"].(map[string]any)["items"].([]any)
	if len(tItems) != 1 {
		t.Fatalf("ticket filter expected 1 item, got %d: %v", len(tItems), tItems)
	}
	firstTicket := tItems[0].(map[string]any)
	if firstTicket["customerName"] != "自动化客户2" || firstTicket["amount"].(float64) != 1234.5 {
		t.Fatalf("unexpected ticket row: %v", firstTicket)
	}
	status, _ = callJSON(t, "PUT", fmt.Sprintf("%s/api/biz/tickets/%d", base, ticketID), map[string]any{
		"customerId": customerID, "title": "自动化验收工单-已处理", "category": "维修",
		"status": "processing", "priority": "medium", "amount": 2000,
		"contactPhone": "13800008888", "createdDate": "2026-12-23",
	}, admin)
	if status != 200 {
		t.Fatalf("update ticket status=%d", status)
	}
	status, _ = callJSON(t, "POST", base+"/api/biz/tickets", map[string]any{
		"customerId": customerID, "title": "bad", "category": "不存在", "status": "open", "priority": "high", "amount": 1,
	}, admin)
	if status != 422 {
		t.Fatalf("invalid category should be 422, got %d", status)
	}
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/biz/tickets/%d", base, ticketID), nil, admin); status != 200 {
		t.Fatalf("delete ticket status=%d", status)
	}
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/biz/customers/%d", base, customerID), nil, admin); status != 200 {
		t.Fatalf("delete created customer status=%d", status)
	}

	// operator is read-only on business routes
	operator := loginToken(t, base, "operator", "operator123")
	if status, _ := callJSON(t, "GET", base+"/api/biz/customers", nil, operator); status != 200 {
		t.Fatalf("operator customer list status=%d", status)
	}
	if status, _ := callJSON(t, "POST", base+"/api/biz/customers", map[string]any{"name": "x", "region": "华东"}, operator); status != 403 {
		t.Fatalf("operator create customer should be 403, got %d", status)
	}

	// roles + permissions
	_, permCatalog := callJSON(t, "GET", base+"/api/system/permissions", nil, admin)
	if len(permCatalog["data"].(map[string]any)["groups"].([]any)) < 3 {
		t.Fatalf("permission catalog incomplete: %v", permCatalog)
	}
	status, roleCreated := callJSON(t, "POST", base+"/api/system/roles", map[string]any{
		"code": "auditor", "name": "审计员", "permissions": []string{"dashboard:view", "biz:ticket:view"},
	}, admin)
	if status != 200 {
		t.Fatalf("create role: %d %v", status, roleCreated)
	}
	roleID := int64(roleCreated["data"].(map[string]any)["id"].(float64))
	status, userCreated := callJSON(t, "POST", base+"/api/system/users", map[string]any{
		"username": "auditor1", "realName": "审计员", "password": "audit123", "roleId": roleID, "deptId": 2,
	}, admin)
	if status != 200 {
		t.Fatalf("create auditor user: %d %v", status, userCreated)
	}
	auditorID := int64(userCreated["data"].(map[string]any)["id"].(float64))
	auditorToken := loginToken(t, base, "auditor1", "audit123")
	_, auditorMenus := callJSON(t, "GET", base+"/api/menu/all", nil, auditorToken)
	auditorPaths := map[string]bool{}
	var walkAuditor func(nodes []any)
	walkAuditor = func(nodes []any) {
		for _, raw := range nodes {
			node := raw.(map[string]any)
			auditorPaths[node["path"].(string)] = true
			if kids, ok := node["children"].([]any); ok {
				walkAuditor(kids)
			}
		}
	}
	walkAuditor(auditorMenus["data"].(map[string]any)["menus"].([]any))
	if !auditorPaths["/tickets"] || !auditorPaths["/dashboard"] || auditorPaths["/customers"] || auditorPaths["/system/users"] {
		t.Fatalf("auditor menu filter wrong: %v", auditorPaths)
	}
	if status, _ := callJSON(t, "PUT", fmt.Sprintf("%s/api/system/roles/%d", base, roleID), map[string]any{
		"code": "auditor", "name": "审计员", "permissions": []string{"dashboard:view", "biz:ticket:view", "biz:customer:view"},
	}, admin); status != 200 {
		t.Fatalf("update role status=%d", status)
	}
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/system/roles/%d", base, roleID), nil, admin); status != 422 {
		t.Fatalf("role in use delete should be 422, got %d", status)
	}
	if status, _ := callJSON(t, "DELETE", base+"/api/system/roles/1", nil, admin); status != 422 {
		t.Fatalf("admin role delete should be 422, got %d", status)
	}
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/system/users/%d", base, auditorID), nil, admin); status != 200 {
		t.Fatalf("delete auditor user status=%d", status)
	}
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/system/roles/%d", base, roleID), nil, admin); status != 200 {
		t.Fatalf("delete auditor role status=%d", status)
	}

	// menus CRUD
	status, dirCreated := callJSON(t, "POST", base+"/api/system/menus", map[string]any{
		"parentId": 0, "name": "group-test", "title": "测试目录", "path": "/group/test", "type": "dir", "sort": 99,
	}, admin)
	if status != 200 {
		t.Fatalf("create menu dir: %d %v", status, dirCreated)
	}
	dirID := dirCreated["data"].(map[string]any)["id"].(float64)
	status, pageCreated := callJSON(t, "POST", base+"/api/system/menus", map[string]any{
		"parentId": dirID, "name": "test-page", "title": "测试页", "path": "/test-page",
		"component": "dashboard/index", "type": "menu", "permissionCode": "dashboard:view", "sort": 1,
	}, admin)
	if status != 200 {
		t.Fatalf("create menu page: %d %v", status, pageCreated)
	}
	pageID := pageCreated["data"].(map[string]any)["id"].(float64)
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/system/menus/%.0f", base, dirID), nil, admin); status != 422 {
		t.Fatalf("deleting dir with child should be 422, got %d", status)
	}
	if status, _ := callJSON(t, "PUT", fmt.Sprintf("%s/api/system/menus/%.0f", base, pageID), map[string]any{
		"parentId": dirID, "name": "test-page", "title": "测试页2", "path": "/test-page",
		"component": "dashboard/index", "type": "menu", "permissionCode": "dashboard:view", "sort": 2,
	}, admin); status != 200 {
		t.Fatalf("update menu page status=%d", status)
	}
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/system/menus/%.0f", base, pageID), nil, admin); status != 200 {
		t.Fatalf("delete menu page status=%d", status)
	}
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/system/menus/%.0f", base, dirID), nil, admin); status != 200 {
		t.Fatalf("delete menu dir status=%d", status)
	}

	// departments CRUD + user binding
	_, depts := callJSON(t, "GET", base+"/api/system/departments", nil, admin)
	if len(depts["data"].(map[string]any)["items"].([]any)) != 4 {
		t.Fatalf("expected 4 seed departments: %v", depts)
	}
	status, deptCreated := callJSON(t, "POST", base+"/api/system/departments", map[string]any{
		"parentId": 1, "name": "质量保障部", "code": "QA", "leader": "测试负责人", "phone": "13800000099", "sort": 5,
	}, admin)
	if status != 200 {
		t.Fatalf("create dept: %d %v", status, deptCreated)
	}
	deptID := int64(deptCreated["data"].(map[string]any)["id"].(float64))
	status, deptUser := callJSON(t, "POST", base+"/api/system/users", map[string]any{
		"username": "deptuser1", "realName": "部门用户", "password": "dept1234", "roleId": 2, "deptId": deptID,
	}, admin)
	if status != 200 {
		t.Fatalf("create dept user: %d %v", status, deptUser)
	}
	deptUserID := int64(deptUser["data"].(map[string]any)["id"].(float64))
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/system/departments/%d", base, deptID), nil, admin); status != 422 {
		t.Fatalf("dept with user delete should be 422, got %d", status)
	}
	if status, _ := callJSON(t, "DELETE", base+"/api/system/departments/1", nil, admin); status != 422 {
		t.Fatalf("dept with children delete should be 422, got %d", status)
	}
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/system/users/%d", base, deptUserID), nil, admin); status != 200 {
		t.Fatalf("delete dept user status=%d", status)
	}
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/system/departments/%d", base, deptID), nil, admin); status != 200 {
		t.Fatalf("delete dept status=%d", status)
	}

	// dictionaries CRUD
	status, dictCreated := callJSON(t, "POST", base+"/api/system/dicts", map[string]any{
		"code": "test_level", "name": "测试等级", "remark": "单测",
	}, admin)
	if status != 200 {
		t.Fatalf("create dict type: %d %v", status, dictCreated)
	}
	dictID := dictCreated["data"].(map[string]any)["id"].(float64)
	status, itemCreated := callJSON(t, "POST", fmt.Sprintf("%s/api/system/dicts/%.0f/items", base, dictID), map[string]any{
		"label": "高", "value": "high", "sort": 1,
	}, admin)
	if status != 200 {
		t.Fatalf("create dict item: %d %v", status, itemCreated)
	}
	itemID := itemCreated["data"].(map[string]any)["id"].(float64)
	if status, _ := callJSON(t, "PUT", fmt.Sprintf("%s/api/system/dicts/%.0f/items/%.0f", base, dictID, itemID), map[string]any{
		"label": "很高", "value": "very_high", "sort": 2,
	}, admin); status != 200 {
		t.Fatalf("update dict item status=%d", status)
	}
	_, dictItems := callJSON(t, "GET", fmt.Sprintf("%s/api/system/dicts/%.0f/items", base, dictID), nil, admin)
	di := dictItems["data"].(map[string]any)["items"].([]any)
	if len(di) != 1 || di[0].(map[string]any)["value"] != "very_high" {
		t.Fatalf("unexpected dict items: %v", di)
	}
	if status, _ := callJSON(t, "DELETE", fmt.Sprintf("%s/api/system/dicts/%.0f", base, dictID), nil, admin); status != 200 {
		t.Fatalf("delete dict type status=%d", status)
	}
	if status, _ := callJSON(t, "GET", fmt.Sprintf("%s/api/system/dicts/%.0f/items", base, dictID), nil, admin); status != 404 {
		t.Fatalf("deleted dict items should be 404, got %d", status)
	}

	// operation logs recorded the mutations
	_, logs := callJSON(t, "GET", base+"/api/system/logs?page=1&pageSize=50", nil, admin)
	logData := logs["data"].(map[string]any)
	if logData["total"].(float64) < 5 {
		t.Fatalf("operation logs not recorded: %v", logData)
	}
	foundCustomerLog := false
	for _, raw := range logData["items"].([]any) {
		item := raw.(map[string]any)
		if item["module"] == "客户管理" && item["username"] == "admin" && item["statusCode"].(float64) == 200 {
			foundCustomerLog = true
		}
	}
	if !foundCustomerLog {
		t.Fatalf("expected customer operation log, got %v", logData["items"])
	}
	if status, _ := callJSON(t, "GET", base+"/api/system/logs", nil, operator); status != 403 {
		t.Fatalf("operator logs should be 403, got %d", status)
	}
}

func TestAdminProxyRequiresAuth(t *testing.T) {
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","path":"` + r.URL.Path + `"}`))
	}))
	defer control.Close()
	_, ts := newTestServer(t, func(cfg *config.Config) {
		cfg.ControlBaseURL = control.URL
	})
	if status, _ := callJSON(t, "GET", ts.URL+"/admin-api/ping", nil, ""); status != 401 {
		t.Fatalf("admin-api without token should be 401, got %d", status)
	}
	admin := loginToken(t, ts.URL, "admin", "admin123")
	status, body := callJSON(t, "GET", ts.URL+"/admin-api/ping", nil, admin)
	if status != 200 || body["path"] != "/admin-api/ping" {
		t.Fatalf("admin-api with token should proxy: status=%d body=%v", status, body)
	}
}
