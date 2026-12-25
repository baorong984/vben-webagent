package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type conversationItem struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Scene       string `json:"scene"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
	RecordCount int    `json:"recordCount"`
}

func (s *Server) listConversations(c *gin.Context) {
	userID := currentUserID(c)
	page := queryInt(c, "page", 1, 1, 100000)
	pageSize := queryInt(c, "pageSize", 20, 1, 50)
	keyword := strings.TrimSpace(c.Query("keyword"))

	where := "c.user_id = ? AND c.is_deleted = 0"
	args := []any{userID}
	if keyword != "" {
		where += " AND c.title LIKE ?"
		args = append(args, "%"+keyword+"%")
	}
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM conversations c WHERE `+where, args...).Scan(&total); err != nil {
		fail(c, http.StatusInternalServerError, "查询会话失败")
		return
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(
		`SELECT c.id, c.title, c.scene, c.created_at, c.updated_at,
			(SELECT COUNT(*) FROM chat_records r WHERE r.conversation_id = c.id AND r.is_deleted = 0) AS record_count
		 FROM conversations c WHERE `+where+` ORDER BY c.updated_at DESC, c.id DESC LIMIT ? OFFSET ?`,
		queryArgs...,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询会话失败")
		return
	}
	defer rows.Close()
	items := make([]conversationItem, 0)
	for rows.Next() {
		var it conversationItem
		if err := rows.Scan(&it.ID, &it.Title, &it.Scene, &it.CreatedAt, &it.UpdatedAt, &it.RecordCount); err != nil {
			fail(c, http.StatusInternalServerError, "查询会话失败")
			return
		}
		items = append(items, it)
	}
	ok(c, gin.H{"items": items, "total": total, "page": page, "pageSize": pageSize})
}

type chatRecordItem struct {
	ID             int64  `json:"id"`
	ConversationID int64  `json:"conversationId"`
	Scene          string `json:"scene"`
	Question       string `json:"question"`
	Answer         string `json:"answer"`
	Model          string `json:"model"`
	Status         string `json:"status"`
	ErrorMsg       string `json:"errorMsg"`
	DurationMs     int64  `json:"durationMs"`
	CreatedAt      string `json:"createdAt"`
}

func (s *Server) conversationMessages(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "会话 ID 非法")
		return
	}
	userID := currentUserID(c)
	var convID int64
	err := s.db.QueryRow(`SELECT id FROM conversations WHERE id = ? AND user_id = ? AND is_deleted = 0`, id, userID).Scan(&convID)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "会话不存在或无权访问")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询会话失败")
		return
	}
	limit := queryInt(c, "limit", 100, 1, 200)
	rows, err := s.db.Query(
		`SELECT id, conversation_id, scene, question, answer, model, status, error_msg, duration_ms, created_at
		 FROM chat_records WHERE conversation_id = ? AND is_deleted = 0 ORDER BY id DESC LIMIT ?`, id, limit)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询消息失败")
		return
	}
	defer rows.Close()
	items := make([]chatRecordItem, 0, limit)
	for rows.Next() {
		var it chatRecordItem
		if err := rows.Scan(&it.ID, &it.ConversationID, &it.Scene, &it.Question, &it.Answer, &it.Model, &it.Status, &it.ErrorMsg, &it.DurationMs, &it.CreatedAt); err != nil {
			fail(c, http.StatusInternalServerError, "查询消息失败")
			return
		}
		items = append(items, it)
	}
	// Reverse to chronological order.
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	ok(c, gin.H{"items": items})
}

func (s *Server) deleteConversation(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "会话 ID 非法")
		return
	}
	userID := currentUserID(c)
	res, err := s.db.Exec(`UPDATE conversations SET is_deleted = 1 WHERE id = ? AND user_id = ? AND is_deleted = 0`, id, userID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除会话失败")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		fail(c, http.StatusNotFound, "会话不存在或无权访问")
		return
	}
	_, _ = s.db.Exec(`UPDATE chat_records SET is_deleted = 1 WHERE conversation_id = ? AND user_id = ?`, id, userID)
	ok(c, gin.H{"deleted": affected})
}

type batchDeleteRequest struct {
	IDs []int64 `json:"ids"`
}

func (s *Server) batchDeleteConversations(c *gin.Context) {
	var req batchDeleteRequest
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 50 {
		fail(c, http.StatusUnprocessableEntity, "ids 数量需在 1~50 之间")
		return
	}
	seen := make(map[int64]bool, len(req.IDs))
	ids := make([]any, 0, len(req.IDs))
	for _, id := range req.IDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		fail(c, http.StatusUnprocessableEntity, "ids 不合法")
		return
	}
	userID := currentUserID(c)
	args := append([]any{userID}, ids...)
	res, err := s.db.Exec(`UPDATE conversations SET is_deleted = 1 WHERE user_id = ? AND is_deleted = 0 AND id IN (`+placeholders(len(ids))+`)`, args...)
	if err != nil {
		fail(c, http.StatusInternalServerError, "批量删除会话失败")
		return
	}
	affected, _ := res.RowsAffected()
	recArgs := append(append([]any{}, ids...), userID)
	_, _ = s.db.Exec(`UPDATE chat_records SET is_deleted = 1 WHERE conversation_id IN (`+placeholders(len(ids))+`) AND user_id = ?`, recArgs...)
	ok(c, gin.H{"deleted": affected})
}

func (s *Server) listRecords(c *gin.Context) {
	userID := currentUserID(c)
	page := queryInt(c, "page", 1, 1, 100000)
	pageSize := queryInt(c, "pageSize", 10, 1, 100)
	where := "user_id = ? AND is_deleted = 0"
	args := []any{userID}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		where += " AND status = ?"
		args = append(args, status)
	}
	if scene := strings.TrimSpace(c.Query("scene")); scene != "" {
		where += " AND scene = ?"
		args = append(args, scene)
	}
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		where += " AND question LIKE ?"
		args = append(args, "%"+keyword+"%")
	}
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM chat_records WHERE `+where, args...).Scan(&total); err != nil {
		fail(c, http.StatusInternalServerError, "查询问答记录失败")
		return
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(
		`SELECT id, conversation_id, scene, question, answer, model, status, error_msg, duration_ms, created_at
		 FROM chat_records WHERE `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询问答记录失败")
		return
	}
	defer rows.Close()
	items := make([]chatRecordItem, 0)
	for rows.Next() {
		var it chatRecordItem
		if err := rows.Scan(&it.ID, &it.ConversationID, &it.Scene, &it.Question, &it.Answer, &it.Model, &it.Status, &it.ErrorMsg, &it.DurationMs, &it.CreatedAt); err != nil {
			fail(c, http.StatusInternalServerError, "查询问答记录失败")
			return
		}
		items = append(items, it)
	}
	ok(c, gin.H{"items": items, "total": total, "page": page, "pageSize": pageSize})
}

type auditItem struct {
	ID             int64  `json:"id"`
	ConversationID int64  `json:"conversationId"`
	Question       string `json:"question"`
	SQLDraft       string `json:"sqlDraft"`
	ExecutedSQL    string `json:"executedSql"`
	GuardStatus    string `json:"guardStatus"`
	RowCount       int64  `json:"rowCount"`
	Truncated      bool   `json:"truncated"`
	ErrorText      string `json:"errorText"`
	DurationMs     int64  `json:"durationMs"`
	CreatedAt      string `json:"createdAt"`
}

func (s *Server) listAudits(c *gin.Context) {
	userID := currentUserID(c)
	page := queryInt(c, "page", 1, 1, 100000)
	pageSize := queryInt(c, "pageSize", 10, 1, 100)
	where := "user_id = ?"
	args := []any{userID}
	if guardStatus := strings.TrimSpace(c.Query("guardStatus")); guardStatus != "" {
		where += " AND guard_status = ?"
		args = append(args, guardStatus)
	}
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM compose_audits WHERE `+where, args...).Scan(&total); err != nil {
		fail(c, http.StatusInternalServerError, "查询问数审计失败")
		return
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(
		`SELECT id, conversation_id, question, sql_draft, executed_sql, guard_status, row_count, truncated, error_text, duration_ms, created_at
		 FROM compose_audits WHERE `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询问数审计失败")
		return
	}
	defer rows.Close()
	items := make([]auditItem, 0)
	for rows.Next() {
		var (
			it        auditItem
			truncated int
		)
		if err := rows.Scan(&it.ID, &it.ConversationID, &it.Question, &it.SQLDraft, &it.ExecutedSQL, &it.GuardStatus, &it.RowCount, &truncated, &it.ErrorText, &it.DurationMs, &it.CreatedAt); err != nil {
			fail(c, http.StatusInternalServerError, "查询问数审计失败")
			return
		}
		it.Truncated = truncated == 1
		items = append(items, it)
	}
	ok(c, gin.H{"items": items, "total": total, "page": page, "pageSize": pageSize})
}
