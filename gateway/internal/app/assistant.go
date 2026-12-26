package app

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"webagent-console/gateway/internal/dataquery"
)

const (
	chatAnswerMaxBytes         = 64 * 1024
	assistantHeartbeatInterval = 10 * time.Second
	assistantMaxQuestionRunes  = 4000
	assistantHistoryTurns      = 10
	assistantHistoryItemRunes  = 2000
)

var errConversationNotFound = errors.New("会话不存在或无权访问")

var assistantHTTPClient = &http.Client{
	Transport: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConns:        20,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	},
}

type assistantClientContext struct {
	CurrentPath  string                    `json:"current_path,omitempty"`
	CurrentTitle string                    `json:"current_title,omitempty"`
	PageContext  map[string]map[string]any `json:"page_context,omitempty"`
}

type assistantRequest struct {
	ConversationID int64                   `json:"conversation_id"`
	Question       string                  `json:"question"`
	Context        *assistantClientContext `json:"context,omitempty"`
}

type historyItem struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type upstreamContext struct {
	CurrentPath     string                    `json:"current_path,omitempty"`
	CurrentTitle    string                    `json:"current_title,omitempty"`
	PageContext     map[string]map[string]any `json:"page_context,omitempty"`
	AuthorizedPaths []string                  `json:"authorized_paths"`
}

type upstreamRequest struct {
	Question string          `json:"question"`
	History  []historyItem   `json:"history"`
	Context  upstreamContext `json:"context"`
}

type assistantTurn struct {
	ConversationID int64
	IsNew          bool
	History        []historyItem
}

type turnRecord struct {
	ConversationID int64
	UserID         int64
	Scene          string
	Question       string
	Answer         string
	Model          string
	Status         string
	ErrorMsg       string
	DurationMs     int64
}

type dataQueryFrame struct {
	SQLDraft    string                      `json:"sql_draft"`
	Tables      []string                    `json:"tables"`
	Columns     []dataquery.DataQueryColumn `json:"columns"`
	Title       string                      `json:"title"`
	DisplayMode string                      `json:"display_mode"`
	HistoryText string                      `json:"history_text"`
}

type composeAudit struct {
	ConversationID int64
	UserID         int64
	Question       string
	SQLDraft       string
	ExecutedSQL    string
	GuardStatus    string
	RowCount       int64
	Truncated      bool
	ErrorText      string
	DurationMs     int64
}

type sseWriter struct {
	mu sync.Mutex
	w  gin.ResponseWriter
	f  http.Flusher
}

func newSSEWriter(w gin.ResponseWriter, f http.Flusher) *sseWriter {
	return &sseWriter{w: w, f: f}
}

func (s *sseWriter) raw(payload string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = io.WriteString(s.w, payload)
	s.f.Flush()
}

func (s *sseWriter) rawFrame(event, data string) {
	s.raw(fmt.Sprintf("event: %s\ndata: %s\n\n", event, data))
}

func (s *sseWriter) frameJSON(event string, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	s.rawFrame(event, string(b))
}

func startHeartbeat(interval time.Duration, write func(string)) func() {
	stop := make(chan struct{})
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				write(": ping\n\n")
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(stop)
			<-exited
		})
	}
}

type streamState struct {
	s        *Server
	w        *sseWriter
	userID   int64
	roleID   int64
	convID   int64
	question string
	started  time.Time
	rec      turnRecord
	delta    strings.Builder
	histText string
	recorded bool
	stopHB   func()
}

func (st *streamState) resolveAnswer() string {
	if st.histText != "" {
		return truncateBytes(st.histText, chatAnswerMaxBytes)
	}
	return truncateBytes(st.delta.String(), chatAnswerMaxBytes)
}

func (st *streamState) finalize(status, errMsg string) {
	if st.recorded {
		return
	}
	st.recorded = true
	if st.rec.Scene == "" {
		st.rec.Scene = "chat"
	}
	st.rec.Answer = st.resolveAnswer()
	st.rec.Status = status
	st.rec.ErrorMsg = truncateRunes(errMsg, 500)
	st.rec.DurationMs = time.Since(st.started).Milliseconds()
	st.s.persistTurn(&st.rec)
}

func (s *Server) modelLabel() string {
	if s.cfg.ModelLabel != "" {
		return s.cfg.ModelLabel
	}
	if s.cfg.LabBaseURL == "" {
		return "offline-demo"
	}
	return "lab"
}

func (s *Server) persistTurn(rec *turnRecord) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	now := nowStr()
	_, _ = s.db.ExecContext(ctx,
		`UPDATE conversations SET updated_at = ?, scene = ? WHERE id = ?`,
		now, rec.Scene, rec.ConversationID)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO chat_records(conversation_id, user_id, scene, question, answer, model, status, error_msg, duration_ms, created_at, is_deleted)
		 VALUES(?,?,?,?,?,?,?,?,?,?,0)`,
		rec.ConversationID, rec.UserID, rec.Scene,
		truncateRunes(rec.Question, 2000), truncateBytes(rec.Answer, chatAnswerMaxBytes),
		rec.Model, rec.Status, truncateRunes(rec.ErrorMsg, 500), rec.DurationMs, now,
	)
	if err != nil {
		log.Printf("persist chat record failed: %v", err)
	}
}

func (s *Server) insertAudit(a composeAudit) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	trunc := 0
	if a.Truncated {
		trunc = 1
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO compose_audits(conversation_id, user_id, question, sql_draft, executed_sql, guard_status, row_count, truncated, error_text, duration_ms, created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		a.ConversationID, a.UserID, truncateRunes(a.Question, 2000), a.SQLDraft, a.ExecutedSQL,
		a.GuardStatus, a.RowCount, trunc, a.ErrorText, a.DurationMs, nowStr(),
	); err != nil {
		log.Printf("persist compose audit failed: %v", err)
	}
}

func (s *Server) prepareTurn(userID, convID int64, question string) (*assistantTurn, error) {
	if convID == 0 {
		now := nowStr()
		res, err := s.db.Exec(
			`INSERT INTO conversations(user_id, title, scene, created_at, updated_at, is_deleted) VALUES(?,?,?,?,?,0)`,
			userID, truncateRunes(question, 60), "chat", now, now,
		)
		if err != nil {
			return nil, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		return &assistantTurn{ConversationID: id, IsNew: true, History: []historyItem{}}, nil
	}
	var id int64
	err := s.db.QueryRow(`SELECT id FROM conversations WHERE id = ? AND user_id = ? AND is_deleted = 0`, convID, userID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errConversationNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(
		`SELECT question, answer FROM chat_records
		 WHERE conversation_id = ? AND is_deleted = 0 AND status = 'ok'
		 ORDER BY id DESC LIMIT ?`, convID, assistantHistoryTurns)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type pair struct{ q, a string }
	pairs := make([]pair, 0, assistantHistoryTurns)
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.q, &p.a); err != nil {
			return nil, err
		}
		pairs = append(pairs, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	history := make([]historyItem, 0, len(pairs)*2)
	for i := len(pairs) - 1; i >= 0; i-- {
		history = append(history,
			historyItem{Role: "user", Content: truncateRunes(pairs[i].q, assistantHistoryItemRunes)},
			historyItem{Role: "assistant", Content: truncateRunes(pairs[i].a, assistantHistoryItemRunes)},
		)
	}
	return &assistantTurn{ConversationID: convID, History: history}, nil
}

// buildUpstreamContext always overrides authorized_paths from the server-side RBAC
// menu tree; any client-supplied authorized_paths is rejected by strict decoding.
func (s *Server) buildUpstreamContext(clientCtx *assistantClientContext, roleID int64) (upstreamContext, error) {
	paths := s.authorizedPathsForRole(roleID)
	if paths == nil {
		paths = []string{}
	}
	uc := upstreamContext{AuthorizedPaths: paths}
	if clientCtx == nil {
		return uc, nil
	}
	uc.CurrentPath = truncateRunes(strings.TrimSpace(clientCtx.CurrentPath), 512)
	uc.CurrentTitle = truncateRunes(strings.TrimSpace(clientCtx.CurrentTitle), 128)
	if len(clientCtx.PageContext) > 0 {
		if len(clientCtx.PageContext) > 20 {
			return uc, errors.New("page_context: 条目过多")
		}
		raw, err := json.Marshal(clientCtx.PageContext)
		if err != nil {
			return uc, errors.New("page_context: 不是合法对象")
		}
		if len(raw) > 8192 {
			return uc, errors.New("page_context: 过大（最多 8KB）")
		}
		uc.PageContext = clientCtx.PageContext
	}
	return uc, nil
}

func (s *Server) assistantStream(c *gin.Context) {
	started := time.Now()
	var req assistantRequest
	if err := decodeStrict(c, &req); err != nil {
		assistantDetail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	question := strings.TrimSpace(req.Question)
	if question == "" {
		assistantDetail(c, http.StatusUnprocessableEntity, "question: 不能为空")
		return
	}
	if utf8.RuneCountInString(question) > assistantMaxQuestionRunes {
		assistantDetail(c, http.StatusUnprocessableEntity, "question: 问题过长（最多 4000 字）")
		return
	}
	if req.ConversationID < 0 {
		assistantDetail(c, http.StatusUnprocessableEntity, "conversation_id: 不能为负")
		return
	}
	userID := currentUserID(c)
	roleID := currentRoleID(c)

	upCtx, err := s.buildUpstreamContext(req.Context, roleID)
	if err != nil {
		assistantDetail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	turn, err := s.prepareTurn(userID, req.ConversationID, question)
	if err != nil {
		if errors.Is(err, errConversationNotFound) {
			assistantDetail(c, http.StatusUnprocessableEntity, err.Error())
			return
		}
		log.Printf("prepare assistant turn failed: %v", err)
		assistantDetail(c, http.StatusInternalServerError, "会话准备失败，请稍后重试")
		return
	}

	var upBody []byte
	if s.cfg.LabBaseURL != "" {
		history := turn.History
		if history == nil {
			history = []historyItem{}
		}
		upBody, err = json.Marshal(upstreamRequest{Question: question, History: history, Context: upCtx})
		if err != nil {
			assistantDetail(c, http.StatusInternalServerError, "请求序列化失败")
			return
		}
	}

	flusher, canFlush := c.Writer.(http.Flusher)
	if !canFlush {
		assistantDetail(c, http.StatusInternalServerError, "当前环境不支持流式输出")
		return
	}
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Time{})

	w := newSSEWriter(c.Writer, flusher)
	st := &streamState{
		s:        s,
		w:        w,
		userID:   userID,
		roleID:   roleID,
		convID:   turn.ConversationID,
		question: question,
		started:  started,
		rec: turnRecord{
			ConversationID: turn.ConversationID,
			UserID:         userID,
			Scene:          "chat",
			Question:       question,
			Model:          s.modelLabel(),
		},
	}
	st.stopHB = startHeartbeat(assistantHeartbeatInterval, func(string) { w.raw(": ping\n\n") })
	defer st.stopHB()
	defer func() {
		if st.recorded {
			return
		}
		if c.Request.Context().Err() != nil {
			st.finalize("interrupted", "用户停止或连接断开")
		} else {
			st.finalize("error", "流未正常结束")
		}
	}()

	// meta first: the client binds the turn bubble to this conversation id.
	w.frameJSON("meta", gin.H{"conversation_id": turn.ConversationID})

	finish := func(status, errMsg string) {
		st.finalize(status, errMsg)
		st.stopHB()
		w.rawFrame("done", "{}")
	}
	emitFail := func(code, message string) {
		w.frameJSON("error", gin.H{"code": code, "message": message})
		finish("error", code+": "+message)
	}

	if isDemoQueryQuestion(question) && (s.cfg.LabBaseURL == "" || s.cfg.DemoQueryEnabled) {
		s.runDemoDataQuery(c.Request.Context(), st, finish)
		return
	}
	if s.cfg.LabBaseURL == "" {
		s.runDemoStream(c.Request.Context(), st, finish)
		return
	}
	s.relayLabStream(c, st, upBody, finish, emitFail)
}

func (s *Server) relayLabStream(c *gin.Context, st *streamState, upBody []byte, finish func(string, string), emitFail func(string, string)) {
	clientCtx := c.Request.Context()
	reqCtx, cancel := context.WithTimeout(clientCtx, time.Duration(s.cfg.LabTimeoutSeconds)*time.Second)
	defer cancel()

	upReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, s.cfg.LabBaseURL+"/v1/assistant/stream", bytes.NewReader(upBody))
	if err != nil {
		emitFail("internal_error", "助手服务请求构造失败")
		return
	}
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("Accept", "text/event-stream")
	if s.cfg.LabAPIKey != "" {
		upReq.Header.Set("Authorization", "Bearer "+s.cfg.LabAPIKey)
	}
	resp, err := assistantHTTPClient.Do(upReq)
	if err != nil {
		if clientCtx.Err() != nil {
			return
		}
		emitFail("lab_unavailable", "WebAgent 运行时（lab）暂不可用，请检查 LAB_BASE_URL 与 AGENT_API_KEY 配置")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		msg := fmt.Sprintf("运行时服务返回异常（HTTP %d）", resp.StatusCode)
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			msg = "运行时服务鉴权失败，请检查 AGENT_API_KEY"
		}
		emitFail("upstream_error", msg)
		return
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	eventName := ""
	dataLines := make([]string, 0, 1)
	var streamErr error

	dispatch := func() bool {
		data := strings.Join(dataLines, "\n")
		switch eventName {
		case "status":
			st.w.rawFrame("status", data)
		case "delta":
			st.w.rawFrame("delta", data)
			var parsed struct {
				Content string `json:"content"`
			}
			if json.Unmarshal([]byte(data), &parsed) == nil && st.delta.Len() < chatAnswerMaxBytes {
				st.delta.WriteString(parsed.Content)
			}
		case "workflow":
			var parsed struct {
				Selection   json.RawMessage `json:"selection"`
				HistoryText string          `json:"history_text"`
			}
			if err := json.Unmarshal([]byte(data), &parsed); err != nil || len(parsed.Selection) == 0 || string(parsed.Selection) == "null" {
				st.w.frameJSON("error", gin.H{"code": "upstream_protocol", "message": "助手服务响应异常，请稍后重试"})
				finish("error", "上游 workflow 帧不合契约")
				return false
			}
			st.histText = parsed.HistoryText
			st.rec.Scene = "workflow"
			st.w.rawFrame("workflow", string(parsed.Selection))
		case "data_query":
			var parsed dataQueryFrame
			if err := json.Unmarshal([]byte(data), &parsed); err != nil || strings.TrimSpace(parsed.SQLDraft) == "" {
				st.w.frameJSON("error", gin.H{"code": "upstream_protocol", "message": "助手服务响应异常，请稍后重试"})
				finish("error", "上游 data_query 帧不合契约")
				return false
			}
			st.rec.Scene = "data_query"
			st.histText = parsed.HistoryText
			s.runDataQuery(reqCtx, st, parsed, true, finish)
			return false
		case "tool_call":
			if s.tools == nil {
				st.w.frameJSON("error", gin.H{"code": "not_implemented", "message": "工具执行器未配置，暂不支持工具调用"})
				finish("error", "not_implemented: 工具执行器未配置")
				return false
			}
			var parsed struct {
				Tool            string         `json:"tool"`
				Handle          string         `json:"handle"`
				Args            map[string]any `json:"args"`
				RequiresConfirm bool           `json:"requires_confirm"`
				HistoryText     string         `json:"history_text"`
			}
			if err := json.Unmarshal([]byte(data), &parsed); err != nil || strings.TrimSpace(parsed.Tool) == "" {
				st.w.frameJSON("error", gin.H{"code": "upstream_protocol", "message": "助手服务响应异常，请稍后重试"})
				finish("error", "上游 tool_call 帧不合契约")
				return false
			}
			st.rec.Scene = "data_query"
			st.histText = parsed.HistoryText
			s.runToolCall(reqCtx, st, parsed.Tool, parsed.Args, finish)
			return false
		case "ui_action":
			var parsed struct {
				Action      string `json:"action"`
				Format      string `json:"format"`
				View        string `json:"view"`
				ChartType   string `json:"chart_type"`
				Message     string `json:"message"`
				HistoryText string `json:"history_text"`
			}
			if err := json.Unmarshal([]byte(data), &parsed); err != nil || parsed.Action == "" {
				st.w.frameJSON("error", gin.H{"code": "upstream_protocol", "message": "助手服务响应异常，请稍后重试"})
				finish("error", "上游 ui_action 帧不合契约")
				return false
			}
			action := gin.H{"action": parsed.Action}
			if parsed.Format != "" {
				action["format"] = parsed.Format
			}
			if parsed.View != "" {
				action["view"] = parsed.View
			}
			if parsed.ChartType != "" {
				action["chart_type"] = parsed.ChartType
			}
			if parsed.Message != "" {
				action["message"] = parsed.Message
			}
			st.histText = parsed.HistoryText
			st.w.frameJSON("ui_action", action)
		case "error":
			st.w.rawFrame("error", data)
			var parsed struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			_ = json.Unmarshal([]byte(data), &parsed)
			if parsed.Code == "" {
				parsed.Code = "upstream_error"
			}
			if parsed.Message == "" {
				parsed.Message = "助手服务返回错误"
			}
			streamErr = fmt.Errorf("%s: %s", parsed.Code, parsed.Message)
		case "done":
			status, errMsg := "ok", ""
			if streamErr != nil {
				status, errMsg = "error", streamErr.Error()
			}
			finish(status, errMsg)
			return false
		case "meta":
			// conversation id is owned by the gateway; never forward a duplicate meta.
		default:
			if data == "[DONE]" {
				status, errMsg := "ok", ""
				if streamErr != nil {
					status, errMsg = "error", streamErr.Error()
				}
				finish(status, errMsg)
				return false
			}
		}
		return true
	}

	for scanner.Scan() {
		if reqCtx.Err() != nil {
			break
		}
		line := scanner.Text()
		if line == "" {
			if eventName != "" || len(dataLines) > 0 {
				if !dispatch() {
					return
				}
			}
			eventName = ""
			dataLines = dataLines[:0]
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			eventName = strings.TrimSpace(line[len("event:"):])
		} else if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(line[len("data:"):]))
		}
	}

	if clientCtx.Err() != nil {
		return
	}
	if streamErr == nil && scanner.Err() != nil {
		streamErr = scanner.Err()
	}
	if streamErr == nil && reqCtx.Err() != nil {
		emitFail("upstream_timeout", "运行时服务响应超时")
		return
	}
	if streamErr == nil {
		streamErr = errors.New("上游流未正常结束")
	}
	finish("error", streamErr.Error())
}

func isDemoQueryQuestion(question string) bool {
	return strings.Contains(question, "演示问数") || strings.Contains(question, "示例问数")
}

// runDemoDataQuery executes the fixed demo NL->SQL draft through the generic
// read-only guard. It works in offline mode and, when DEMO_QUERY_ENABLED=true,
// also alongside a connected lab so data_result/audit can be validated without a model.
func (s *Server) runDemoDataQuery(ctx context.Context, st *streamState, finish func(string, string)) {
	st.w.frameJSON("status", gin.H{"message": "正在执行演示问数（通用只读守卫 + 演示数据源）"})
	in := s.dq.DemoQuery()
	st.rec.Scene = "data_query"
	st.histText = in.HistoryText
	s.runDataQuery(ctx, st, dataQueryFrame{
		SQLDraft:    in.SQLDraft,
		Tables:      in.Tables,
		Columns:     in.Columns,
		Title:       in.Title,
		DisplayMode: in.DisplayMode,
		HistoryText: in.HistoryText,
	}, false, finish)
}

func (s *Server) runDemoStream(ctx context.Context, st *streamState, finish func(string, string)) {
	st.w.frameJSON("status", gin.H{"message": "离线演示模式：未配置 WebAgent 运行时（lab）"})
	st.w.frameJSON("status", gin.H{"message": "正在生成离线演示回答"})
	text := fmt.Sprintf(
		"当前为离线演示模式：网关尚未连接 WebAgent 运行时（lab）。你问的是「%s」。\n\n配置 LAB_BASE_URL 与 AGENT_API_KEY 后即可启用真实的 chat / workflow / data_query 统一流；也可以发送「演示问数」查看通用只读守卫与 data_result 卡片。",
		st.question,
	)
	runes := []rune(text)
	for i := 0; i < len(runes); i += 6 {
		if ctx.Err() != nil {
			return
		}
		end := i + 6
		if end > len(runes) {
			end = len(runes)
		}
		st.w.frameJSON("delta", gin.H{"content": string(runes[i:end])})
		select {
		case <-ctx.Done():
			return
		case <-time.After(12 * time.Millisecond):
		}
	}
	finish("ok", "")
}

func (s *Server) runDataQuery(ctx context.Context, st *streamState, parsed dataQueryFrame, allowVisualize bool, finish func(string, string)) {
	started := time.Now()
	if st.histText == "" {
		st.histText = parsed.HistoryText
	}
	title := strings.TrimSpace(parsed.Title)
	if title == "" {
		title = "查询结果"
	}
	res, xerr := s.dq.Execute(ctx, dataquery.DataQueryInput{
		Question:    st.question,
		SQLDraft:    parsed.SQLDraft,
		Tables:      parsed.Tables,
		Columns:     parsed.Columns,
		Title:       title,
		DisplayMode: parsed.DisplayMode,
		HistoryText: parsed.HistoryText,
	})
	audit := composeAudit{
		ConversationID: st.convID,
		UserID:         st.userID,
		Question:       st.question,
		SQLDraft:       parsed.SQLDraft,
	}
	if xerr != nil {
		audit.ExecutedSQL = xerr.ExecutedSQL
		audit.GuardStatus = xerr.GuardStatus
		if audit.GuardStatus == "" {
			audit.GuardStatus = "error"
		}
		audit.ErrorText = xerr.Message
		audit.DurationMs = time.Since(started).Milliseconds()
		s.insertAudit(audit)
		st.w.frameJSON("error", gin.H{"code": xerr.Code, "message": xerr.Message})
		finish("error", xerr.Code+": "+xerr.Message)
		return
	}
	audit.ExecutedSQL = res.ExecutedSQL
	audit.GuardStatus = "ok"
	audit.RowCount = int64(res.Total)
	audit.Truncated = res.Truncated
	audit.DurationMs = time.Since(started).Milliseconds()
	s.insertAudit(audit)

	mode := parsed.DisplayMode
	if mode == "" {
		mode = "table"
	}
	if mode == "text" {
		// Text answers are streamed via delta and intentionally never persisted.
		text := dataquery.RenderText(res.Columns, res.Rows)
		st.w.frameJSON("delta", gin.H{"content": text})
		finish("ok", "")
		return
	}

	var summary string
	var chartSpec any
	if allowVisualize && mode == "chart" && len(res.Rows) > 0 {
		summary, chartSpec = s.composeVisualize(ctx, st.question, parsed.Tables, res)
	}
	payload := gin.H{
		"title":      res.Title,
		"columns":    res.Columns,
		"rows":       res.Rows,
		"total":      res.Total,
		"truncated":  res.Truncated,
		"chart_spec": chartSpec,
	}
	if summary != "" {
		payload["summary"] = summary
	}
	st.w.frameJSON("data_result", payload)
	finish("ok", "")
}

type visualizeRequest struct {
	Question   string                      `json:"question"`
	Tables     []string                    `json:"tables"`
	Columns    []dataquery.DataQueryColumn `json:"columns"`
	RowsSample [][]any                     `json:"rows_sample"`
	TotalRows  int                         `json:"total_rows"`
	Truncated  bool                        `json:"truncated"`
}

type visualizeResponse struct {
	Summary   string          `json:"summary"`
	ChartSpec json.RawMessage `json:"chart_spec"`
}

// composeVisualize asks lab to synthesize a grounded summary and declarative
// chart_spec from a masked sample (<=50 rows). Any failure is fail-safe: the
// caller still emits the plain data_result table.
func (s *Server) composeVisualize(ctx context.Context, question string, tables []string, res *dataquery.DataQueryResult) (string, any) {
	if s.cfg.LabBaseURL == "" || len(res.Rows) == 0 {
		return "", nil
	}
	sample := res.Rows
	if len(sample) > 50 {
		sample = sample[:50]
	}
	body, err := json.Marshal(visualizeRequest{
		Question:   question,
		Tables:     tables,
		Columns:    res.Columns,
		RowsSample: sample,
		TotalRows:  res.Total,
		Truncated:  res.Truncated,
	})
	if err != nil {
		return "", nil
	}
	vctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(vctx, http.MethodPost, s.cfg.LabBaseURL+"/v1/data/visualize", bytes.NewReader(body))
	if err != nil {
		return "", nil
	}
	req.Header.Set("Content-Type", "application/json")
	if s.cfg.LabAPIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.cfg.LabAPIKey)
	}
	resp, err := assistantHTTPClient.Do(req)
	if err != nil {
		return "", nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil
	}
	var parsed visualizeResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&parsed); err != nil {
		return "", nil
	}
	return truncateRunes(strings.TrimSpace(parsed.Summary), 500), validateChartSpec(parsed.ChartSpec, res.Columns)
}

func validateChartSpec(raw json.RawMessage, cols []dataquery.DataQueryColumn) any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var spec struct {
		ChartType   string `json:"chart_type"`
		Title       string `json:"title"`
		CategoryKey string `json:"category_key"`
		DefaultView string `json:"default_view"`
		Series      []struct {
			Key        string `json:"key"`
			Label      string `json:"label"`
			YAxisIndex *int   `json:"y_axis_index"`
		} `json:"series"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil
	}
	allowedTypes := map[string]bool{
		"bar": true, "stacked_bar": true, "horizontal_bar": true,
		"line": true, "pie": true, "dual_axis": true,
	}
	if !allowedTypes[spec.ChartType] || len(spec.Series) == 0 {
		return nil
	}
	names := make(map[string]bool, len(cols))
	for _, c := range cols {
		names[strings.ToLower(c.Name)] = true
	}
	if spec.CategoryKey != "" && !names[strings.ToLower(spec.CategoryKey)] {
		return nil
	}
	for _, sr := range spec.Series {
		if sr.Key == "" || !names[strings.ToLower(sr.Key)] {
			return nil
		}
	}
	if spec.DefaultView != "" && spec.DefaultView != "chart" && spec.DefaultView != "table" {
		return nil
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return nil
	}
	out := make([]byte, compact.Len())
	copy(out, compact.Bytes())
	return json.RawMessage(out)
}

type recommendQuestion struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Question   string `json:"question"`
	Permission string `json:"permission,omitempty"`
	DemoOnly   bool   `json:"demoOnly,omitempty"`
}

// recommendQuestions loads generated questions from the KB asset when present
// (RECOMMEND_QUESTIONS_PATH, produced by scripts/kb/generate_all.py) and filters
// them by the caller's RBAC permissions and runtime mode. Falls back to a small
// built-in list when the file is missing.
func (s *Server) recommendQuestions(c *gin.Context) {
	items := s.loadRecommendQuestions(currentRoleID(c))
	out := make([]gin.H, 0, len(items))
	for _, it := range items {
		out = append(out, gin.H{"id": it.ID, "label": it.Label, "question": it.Question})
	}
	ok(c, gin.H{"items": out})
}

func (s *Server) demoQueryAvailable() bool {
	return s.cfg.LabBaseURL == "" || s.cfg.DemoQueryEnabled
}

func (s *Server) loadRecommendQuestions(roleID int64) []recommendQuestion {
	perms, perr := s.rolePermissions(roleID)
	filter := func(raw []recommendQuestion) []recommendQuestion {
		out := make([]recommendQuestion, 0, len(raw))
		for _, it := range raw {
			it.Question = strings.TrimSpace(it.Question)
			if it.Question == "" {
				continue
			}
			if it.DemoOnly && !s.demoQueryAvailable() {
				continue
			}
			if it.Permission != "" && (perr != nil || !hasPermission(perms, it.Permission)) {
				continue
			}
			if it.ID == "" {
				it.ID = fmt.Sprintf("q%d", len(out)+1)
			}
			if it.Label == "" {
				it.Label = it.Question
			}
			out = append(out, it)
		}
		return out
	}

	if raw, err := os.ReadFile(s.cfg.RecommendQuestionsPath); err == nil {
		var doc struct {
			Items []recommendQuestion `json:"items"`
		}
		if json.Unmarshal(raw, &doc) == nil && len(doc.Items) > 0 {
			if out := filter(doc.Items); len(out) > 0 {
				return out
			}
		}
	}
	fallback := []recommendQuestion{
		{ID: "kb-overview", Label: "介绍平台能力", Question: "你好，请介绍一下你的能力"},
		{ID: "demo-query", Label: "演示问数（离线演示）", Question: "演示问数", DemoOnly: true},
	}
	return filter(fallback)
}

// asrRelay forwards a multipart/JSON audio payload to lab /v1/asr/transcribe.
func (s *Server) runToolCall(ctx context.Context, st *streamState, toolName string, args map[string]any, finish func(string, string)) {
	started := time.Now()
	spec, ok := s.tools.Lookup(toolName)
	if !ok {
		st.w.frameJSON("error", gin.H{"code": "tool_not_found", "message": "请求的数据工具未注册"})
		finish("error", "tool_not_found: "+toolName)
		return
	}
	if spec.Permission != "" {
		perms, err := s.rolePermissions(st.roleID)
		if err != nil || !hasPermission(perms, spec.Permission) {
			st.w.frameJSON("error", gin.H{"code": "forbidden", "message": "当前账号无权调用该数据工具"})
			finish("error", "forbidden: "+spec.Permission)
			return
		}
	}
	res, xerr := s.tools.Execute(ctx, toolName, args)
	argsBytes, _ := json.Marshal(args)
	audit := composeAudit{
		ConversationID: st.convID,
		UserID:         st.userID,
		Question:       st.question,
		SQLDraft:       fmt.Sprintf("TOOL %s(%s)", toolName, string(argsBytes)),
	}
	if xerr != nil {
		audit.ExecutedSQL = xerr.ExecutedSQL
		audit.GuardStatus = xerr.GuardStatus
		if audit.GuardStatus == "" {
			audit.GuardStatus = "error"
		}
		audit.ErrorText = xerr.Message
		audit.DurationMs = time.Since(started).Milliseconds()
		s.insertAudit(audit)
		st.w.frameJSON("error", gin.H{"code": xerr.Code, "message": xerr.Message})
		finish("error", xerr.Code+": "+xerr.Message)
		return
	}
	audit.ExecutedSQL = res.Query.ExecutedSQL
	audit.GuardStatus = "ok"
	audit.RowCount = int64(res.Query.Total)
	audit.Truncated = res.Query.Truncated
	audit.DurationMs = time.Since(started).Milliseconds()
	s.insertAudit(audit)
	if st.histText == "" {
		cols := make([]string, 0, len(res.Query.Columns))
		for _, col := range res.Query.Columns {
			cols = append(cols, fmt.Sprintf("%s(%s)", col.Name, col.Label))
		}
		st.histText = fmt.Sprintf("[DATA_QUERY_EXECUTED] 已执行数据工具「%s」，列：%s", res.Title, strings.Join(cols, ", "))
	}
	st.w.frameJSON("data_result", gin.H{
		"title":      res.Query.Title,
		"columns":    res.Query.Columns,
		"rows":       res.Query.Rows,
		"total":      res.Query.Total,
		"truncated":  res.Query.Truncated,
		"chart_spec": nil,
	})
	finish("ok", "")
}

func (s *Server) listRuntimeTools(c *gin.Context) {
	if s.tools == nil {
		ok(c, gin.H{"items": []any{}})
		return
	}
	perms, err := s.rolePermissions(currentRoleID(c))
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询权限失败")
		return
	}
	specs := s.tools.List()
	items := make([]gin.H, 0, len(specs))
	for _, sp := range specs {
		if sp.Permission != "" && !hasPermission(perms, sp.Permission) {
			continue
		}
		items = append(items, gin.H{
			"name":            sp.Name,
			"title":           sp.Title,
			"description":     sp.Description,
			"stage":           sp.Stage,
			"access":          sp.Access,
			"permission":      sp.Permission,
			"requiresConfirm": sp.RequiresConfirm,
			"parameters":      sp.Parameters,
			"outputs":         sp.Outputs,
		})
	}
	ok(c, gin.H{"items": items})
}

type toolExecuteRequest struct {
	Tool string         `json:"tool"`
	Args map[string]any `json:"args"`
}

func (s *Server) executeRuntimeTool(c *gin.Context) {
	if s.tools == nil {
		fail(c, http.StatusNotImplemented, "工具执行器未配置")
		return
	}
	var req toolExecuteRequest
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	toolName := strings.TrimSpace(req.Tool)
	if toolName == "" {
		fail(c, http.StatusUnprocessableEntity, "tool 不能为空")
		return
	}
	spec, found := s.tools.Lookup(toolName)
	if !found {
		fail(c, http.StatusNotFound, "数据工具未注册："+toolName)
		return
	}
	if spec.Permission != "" {
		perms, err := s.rolePermissions(currentRoleID(c))
		if err != nil || !hasPermission(perms, spec.Permission) {
			fail(c, http.StatusForbidden, "当前账号无权调用该数据工具")
			return
		}
	}
	started := time.Now()
	res, xerr := s.tools.Execute(c.Request.Context(), toolName, req.Args)
	argsBytes, _ := json.Marshal(req.Args)
	audit := composeAudit{
		ConversationID: 0,
		UserID:         currentUserID(c),
		Question:       fmt.Sprintf("[tool:%s]", toolName),
		SQLDraft:       fmt.Sprintf("TOOL %s(%s)", toolName, string(argsBytes)),
	}
	if xerr != nil {
		audit.ExecutedSQL = xerr.ExecutedSQL
		audit.GuardStatus = xerr.GuardStatus
		if audit.GuardStatus == "" {
			audit.GuardStatus = "error"
		}
		audit.ErrorText = xerr.Message
		audit.DurationMs = time.Since(started).Milliseconds()
		s.insertAudit(audit)
		status := http.StatusUnprocessableEntity
		if xerr.GuardStatus == "error" {
			status = http.StatusInternalServerError
		}
		fail(c, status, xerr.Message)
		return
	}
	audit.ExecutedSQL = res.Query.ExecutedSQL
	audit.GuardStatus = "ok"
	audit.RowCount = int64(res.Query.Total)
	audit.Truncated = res.Query.Truncated
	audit.DurationMs = time.Since(started).Milliseconds()
	s.insertAudit(audit)
	ok(c, gin.H{
		"tool":      res.Tool,
		"title":     res.Title,
		"metrics":   res.Metrics,
		"outputs":   res.Outputs,
		"columns":   res.Query.Columns,
		"rows":      res.Query.Rows,
		"total":     res.Query.Total,
		"truncated": res.Query.Truncated,
	})
}

func (s *Server) asrRelay(c *gin.Context) {
	if s.cfg.LabBaseURL == "" {
		fail(c, http.StatusServiceUnavailable, "语音识别未配置（LAB_BASE_URL 为空）")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<20)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		fail(c, http.StatusRequestEntityTooLarge, "音频过大或读取失败")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 45*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.LabBaseURL+"/v1/asr/transcribe", bytes.NewReader(body))
	if err != nil {
		fail(c, http.StatusInternalServerError, "语音识别请求构造失败")
		return
	}
	req.Header.Set("Content-Type", c.GetHeader("Content-Type"))
	if s.cfg.LabAPIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.cfg.LabAPIKey)
	}
	resp, err := assistantHTTPClient.Do(req)
	if err != nil {
		fail(c, http.StatusBadGateway, "语音识别服务暂不可用")
		return
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/json; charset=utf-8"
	}
	c.Data(resp.StatusCode, ct, respBody)
}
