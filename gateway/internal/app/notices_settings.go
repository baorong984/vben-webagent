package app

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

var (
	noticeCategorySet = map[string]bool{"system": true, "business": true, "security": true}
	noticeLevelSet    = map[string]bool{"normal": true, "important": true, "urgent": true}
	noticeStatusSet   = map[string]bool{"draft": true, "published": true}
	settingGroupSet   = map[string]bool{"security": true, "assistant": true, "mcp": true, "ui": true}
	settingTypeSet    = map[string]bool{"string": true, "number": true, "boolean": true}
	settingKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9._-]{2,95}$`)
)

// ── Row-Level DataScope Helpers ─────────────────────────────────────────────

// allowedOwnerNamesForScope resolves the owner real_name/username list visible to
// a user under their role's data_scope. Returns nil when data_scope == "all" (unrestricted).
func (s *Server) allowedOwnerNamesForScope(userID, roleID int64) []string {
	var scope string
	if err := s.db.QueryRow(`SELECT COALESCE(data_scope, 'all') FROM roles WHERE id = ?`, roleID).Scan(&scope); err != nil {
		return nil
	}
	scope = strings.TrimSpace(scope)
	if scope == "" || scope == "all" {
		return nil
	}
	var username, realName string
	var deptID int64
	if err := s.db.QueryRow(`SELECT username, real_name, dept_id FROM users WHERE id = ?`, userID).Scan(&username, &realName, &deptID); err != nil {
		return nil
	}
	if scope == "self" {
		out := []string{username}
		if strings.TrimSpace(realName) != "" && realName != username {
			out = append(out, realName)
		}
		return out
	}

	allowedDepts := map[int64]bool{deptID: true}
	if scope == "dept_and_child" && deptID > 0 {
		rows, err := s.db.Query(`SELECT id, parent_id FROM departments`)
		if err == nil {
			children := map[int64][]int64{}
			for rows.Next() {
				var id, pid int64
				if rows.Scan(&id, &pid) == nil {
					children[pid] = append(children[pid], id)
				}
			}
			rows.Close()
			queue := []int64{deptID}
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				for _, child := range children[cur] {
					if !allowedDepts[child] {
						allowedDepts[child] = true
						queue = append(queue, child)
					}
				}
			}
		}
	}

	urows, err := s.db.Query(`SELECT username, real_name, dept_id FROM users`)
	if err != nil {
		return nil
	}
	defer urows.Close()
	seen := map[string]bool{}
	out := make([]string, 0, 8)
	for urows.Next() {
		var uname, rname string
		var did int64
		if urows.Scan(&uname, &rname, &did) == nil && allowedDepts[did] {
			if uname != "" && !seen[uname] {
				seen[uname] = true
				out = append(out, uname)
			}
			if strings.TrimSpace(rname) != "" && !seen[rname] {
				seen[rname] = true
				out = append(out, rname)
			}
		}
	}
	return out
}

// ── Self Password Update ────────────────────────────────────────────────────

type changePasswordRequest struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

func (s *Server) changeOwnPassword(c *gin.Context) {
	var req changePasswordRequest
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	minLen := s.getSettingInt("security.password_min_length", 6)
	if minLen < 6 {
		minLen = 6
	}
	if len(req.NewPassword) < minLen {
		fail(c, http.StatusUnprocessableEntity, "新密码长度不能少于 "+strconv.Itoa(minLen)+" 位")
		return
	}
	userID := currentUserID(c)
	var currentHash string
	if err := s.db.QueryRow(`SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&currentHash); err != nil {
		fail(c, http.StatusUnauthorized, "当前登录账号不存在")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(req.OldPassword)) != nil {
		fail(c, http.StatusUnprocessableEntity, "原密码不正确")
		return
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		fail(c, http.StatusInternalServerError, "修改密码失败")
		return
	}
	if _, err := s.db.Exec(`UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`, string(newHash), nowStr(), userID); err != nil {
		fail(c, http.StatusInternalServerError, "修改密码失败")
		return
	}
	ok(c, gin.H{"updated": true})
}

// ── System Notices ──────────────────────────────────────────────────────────

type noticeItem struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Category  string `json:"category"`
	Level     string `json:"level"`
	Content   string `json:"content"`
	Pinned    bool   `json:"pinned"`
	Status    string `json:"status"`
	Publisher string `json:"publisher"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type noticeInput struct {
	Title    string `json:"title"`
	Category string `json:"category"`
	Level    string `json:"level"`
	Content  string `json:"content"`
	Pinned   bool   `json:"pinned"`
	Status   string `json:"status"`
}

func (in *noticeInput) normalize() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Category = strings.TrimSpace(in.Category)
	in.Level = strings.TrimSpace(in.Level)
	in.Content = strings.TrimSpace(in.Content)
	in.Status = strings.TrimSpace(in.Status)
	if in.Title == "" {
		return errors.New("公告标题不能为空")
	}
	if len([]rune(in.Title)) > 128 {
		return errors.New("公告标题过长（最多 128 字）")
	}
	if in.Category == "" {
		in.Category = "system"
	}
	if !noticeCategorySet[in.Category] {
		return errors.New("公告分类只能是：system / business / security")
	}
	if in.Level == "" {
		in.Level = "normal"
	}
	if !noticeLevelSet[in.Level] {
		return errors.New("公告级别只能是：normal / important / urgent")
	}
	if in.Status == "" {
		in.Status = "published"
	}
	if !noticeStatusSet[in.Status] {
		return errors.New("公告状态只能是：draft / published")
	}
	if in.Content == "" {
		return errors.New("公告内容不能为空")
	}
	if len([]rune(in.Content)) > 4000 {
		return errors.New("公告内容过长（最多 4000 字）")
	}
	return nil
}

func (s *Server) listPublishedNotices(c *gin.Context) {
	rows, err := s.db.Query(
		`SELECT id, title, category, level, content, pinned, status, publisher, created_at, updated_at
		 FROM system_notices WHERE status = 'published'
		 ORDER BY pinned DESC, id DESC LIMIT 12`,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询通知公告失败")
		return
	}
	defer rows.Close()
	items := make([]noticeItem, 0)
	for rows.Next() {
		var it noticeItem
		var pinned int
		if err := rows.Scan(&it.ID, &it.Title, &it.Category, &it.Level, &it.Content, &pinned, &it.Status, &it.Publisher, &it.CreatedAt, &it.UpdatedAt); err == nil {
			it.Pinned = pinned == 1
			items = append(items, it)
		}
	}
	ok(c, gin.H{
		"items":         items,
		"bannerEnabled": s.getSettingBool("ui.notice_banner_enabled", true),
	})
}

func (s *Server) listNotices(c *gin.Context) {
	page := queryInt(c, "page", 1, 1, 100000)
	pageSize := queryInt(c, "pageSize", 10, 1, 100)
	where := "1=1"
	args := make([]any, 0, 6)
	if kw := strings.TrimSpace(c.Query("keyword")); kw != "" {
		where += " AND (title LIKE ? OR content LIKE ?)"
		like := "%" + kw + "%"
		args = append(args, like, like)
	}
	if cat := strings.TrimSpace(c.Query("category")); cat != "" {
		where += " AND category = ?"
		args = append(args, cat)
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		where += " AND status = ?"
		args = append(args, st)
	}
	if lvl := strings.TrimSpace(c.Query("level")); lvl != "" {
		where += " AND level = ?"
		args = append(args, lvl)
	}
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM system_notices WHERE `+where, args...).Scan(&total); err != nil {
		fail(c, http.StatusInternalServerError, "查询通知公告失败")
		return
	}
	qArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(
		`SELECT id, title, category, level, content, pinned, status, publisher, created_at, updated_at
		 FROM system_notices WHERE `+where+` ORDER BY pinned DESC, id DESC LIMIT ? OFFSET ?`, qArgs...,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询通知公告失败")
		return
	}
	defer rows.Close()
	items := make([]noticeItem, 0)
	for rows.Next() {
		var it noticeItem
		var pinned int
		if err := rows.Scan(&it.ID, &it.Title, &it.Category, &it.Level, &it.Content, &pinned, &it.Status, &it.Publisher, &it.CreatedAt, &it.UpdatedAt); err != nil {
			fail(c, http.StatusInternalServerError, "查询通知公告失败")
			return
		}
		it.Pinned = pinned == 1
		items = append(items, it)
	}
	ok(c, gin.H{"items": items, "total": total, "page": page, "pageSize": pageSize})
}

func (s *Server) createNotice(c *gin.Context) {
	var req noticeInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := req.normalize(); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	pinned := 0
	if req.Pinned {
		pinned = 1
	}
	now := nowStr()
	publisher := currentUsername(c)
	if publisher == "" {
		publisher = "admin"
	}
	res, err := s.db.Exec(
		`INSERT INTO system_notices(title,category,level,content,pinned,status,publisher,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		req.Title, req.Category, req.Level, req.Content, pinned, req.Status, publisher, now, now,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建通知公告失败")
		return
	}
	id, _ := res.LastInsertId()
	ok(c, gin.H{"id": id})
}

func (s *Server) updateNotice(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "公告 ID 非法")
		return
	}
	var req noticeInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := req.normalize(); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var exists int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM system_notices WHERE id = ?`, id).Scan(&exists); err != nil || exists == 0 {
		fail(c, http.StatusNotFound, "通知公告不存在")
		return
	}
	pinned := 0
	if req.Pinned {
		pinned = 1
	}
	if _, err := s.db.Exec(
		`UPDATE system_notices SET title=?, category=?, level=?, content=?, pinned=?, status=?, updated_at=? WHERE id=?`,
		req.Title, req.Category, req.Level, req.Content, pinned, req.Status, nowStr(), id,
	); err != nil {
		fail(c, http.StatusInternalServerError, "更新通知公告失败")
		return
	}
	ok(c, gin.H{"id": id})
}

func (s *Server) deleteNotice(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "公告 ID 非法")
		return
	}
	res, err := s.db.Exec(`DELETE FROM system_notices WHERE id = ?`, id)
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除通知公告失败")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		fail(c, http.StatusNotFound, "通知公告不存在")
		return
	}
	ok(c, gin.H{"deleted": 1})
}

// ── System Settings ─────────────────────────────────────────────────────────

type settingItem struct {
	ID         int64  `json:"id"`
	ParamKey   string `json:"paramKey"`
	ParamName  string `json:"paramName"`
	ParamValue string `json:"paramValue"`
	GroupName  string `json:"groupName"`
	ValueType  string `json:"valueType"`
	Builtin    bool   `json:"builtin"`
	Remark     string `json:"remark"`
	UpdatedAt  string `json:"updatedAt"`
}

type settingInput struct {
	ParamKey   string `json:"paramKey"`
	ParamName  string `json:"paramName"`
	ParamValue string `json:"paramValue"`
	GroupName  string `json:"groupName"`
	ValueType  string `json:"valueType"`
	Remark     string `json:"remark"`
}

func validateSettingValue(valueType, val string) (string, error) {
	v := strings.TrimSpace(val)
	switch valueType {
	case "boolean":
		lower := strings.ToLower(v)
		if lower == "true" || lower == "1" || lower == "是" {
			return "true", nil
		}
		if lower == "false" || lower == "0" || lower == "否" {
			return "false", nil
		}
		return "", errors.New("布尔类型参数值只能是 true 或 false")
	case "number":
		if _, err := strconv.ParseFloat(v, 64); err != nil {
			return "", errors.New("数字类型参数值必须是有效数字")
		}
		return v, nil
	default:
		if len([]rune(v)) > 512 {
			return "", errors.New("参数值过长（最多 512 字）")
		}
		return v, nil
	}
}

func (s *Server) getSettingString(key, def string) string {
	if s.db == nil {
		return def
	}
	var val string
	if err := s.db.QueryRow(`SELECT param_value FROM system_settings WHERE param_key = ?`, key).Scan(&val); err != nil {
		return def
	}
	return strings.TrimSpace(val)
}

func (s *Server) getSettingBool(key string, def bool) bool {
	val := strings.ToLower(s.getSettingString(key, ""))
	if val == "true" || val == "1" {
		return true
	}
	if val == "false" || val == "0" {
		return false
	}
	return def
}

func (s *Server) getSettingInt(key string, def int) int {
	val := s.getSettingString(key, "")
	if n, err := strconv.Atoi(val); err == nil {
		return n
	}
	return def
}

func (s *Server) listSettings(c *gin.Context) {
	where := "1=1"
	args := make([]any, 0, 4)
	if kw := strings.TrimSpace(c.Query("keyword")); kw != "" {
		where += " AND (param_key LIKE ? OR param_name LIKE ? OR remark LIKE ?)"
		like := "%" + kw + "%"
		args = append(args, like, like, like)
	}
	if grp := strings.TrimSpace(c.Query("groupName")); grp != "" {
		where += " AND group_name = ?"
		args = append(args, grp)
	}
	rows, err := s.db.Query(
		`SELECT id, param_key, param_name, param_value, group_name, value_type, builtin, remark, updated_at
		 FROM system_settings WHERE `+where+` ORDER BY builtin DESC, id ASC`, args...,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询系统参数失败")
		return
	}
	defer rows.Close()
	items := make([]settingItem, 0)
	for rows.Next() {
		var it settingItem
		var builtin int
		if err := rows.Scan(&it.ID, &it.ParamKey, &it.ParamName, &it.ParamValue, &it.GroupName, &it.ValueType, &builtin, &it.Remark, &it.UpdatedAt); err != nil {
			fail(c, http.StatusInternalServerError, "查询系统参数失败")
			return
		}
		it.Builtin = builtin == 1
		items = append(items, it)
	}
	ok(c, gin.H{"items": items, "total": len(items)})
}

func (s *Server) createSetting(c *gin.Context) {
	var req settingInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	req.ParamKey = strings.TrimSpace(req.ParamKey)
	req.ParamName = strings.TrimSpace(req.ParamName)
	req.GroupName = strings.TrimSpace(req.GroupName)
	req.ValueType = strings.TrimSpace(req.ValueType)
	req.Remark = strings.TrimSpace(req.Remark)
	if !settingKeyPattern.MatchString(req.ParamKey) {
		fail(c, http.StatusUnprocessableEntity, "参数键名需为小写字母开头，仅含字母/数字/点/下划线/连字符")
		return
	}
	if req.ParamName == "" {
		fail(c, http.StatusUnprocessableEntity, "参数名称不能为空")
		return
	}
	if req.GroupName == "" {
		req.GroupName = "assistant"
	}
	if !settingGroupSet[req.GroupName] {
		fail(c, http.StatusUnprocessableEntity, "参数分组只能是：security / assistant / mcp / ui")
		return
	}
	if req.ValueType == "" {
		req.ValueType = "string"
	}
	if !settingTypeSet[req.ValueType] {
		fail(c, http.StatusUnprocessableEntity, "值类型只能是：string / number / boolean")
		return
	}
	normVal, err := validateSettingValue(req.ValueType, req.ParamValue)
	if err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var dup int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM system_settings WHERE param_key = ?`, req.ParamKey).Scan(&dup)
	if dup > 0 {
		fail(c, http.StatusConflict, "参数键名已存在")
		return
	}
	res, err := s.db.Exec(
		`INSERT INTO system_settings(param_key,param_name,param_value,group_name,value_type,builtin,remark,updated_at) VALUES(?,?,?,?,?,0,?,?)`,
		req.ParamKey, req.ParamName, normVal, req.GroupName, req.ValueType, req.Remark, nowStr(),
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建参数失败")
		return
	}
	id, _ := res.LastInsertId()
	ok(c, gin.H{"id": id})
}

func (s *Server) updateSetting(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "参数 ID 非法")
		return
	}
	var req settingInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var existingKey, existingType, existingGroup, existingName, existingRemark string
	var builtin int
	err := s.db.QueryRow(
		`SELECT param_key, param_name, group_name, value_type, builtin, remark FROM system_settings WHERE id = ?`, id,
	).Scan(&existingKey, &existingName, &existingGroup, &existingType, &builtin, &existingRemark)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "系统参数不存在")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "更新参数失败")
		return
	}
	valueType := strings.TrimSpace(req.ValueType)
	if builtin == 1 || valueType == "" {
		valueType = existingType
	} else if !settingTypeSet[valueType] {
		fail(c, http.StatusUnprocessableEntity, "值类型非法")
		return
	}
	normVal, verr := validateSettingValue(valueType, req.ParamValue)
	if verr != nil {
		fail(c, http.StatusUnprocessableEntity, verr.Error())
		return
	}
	paramName := strings.TrimSpace(req.ParamName)
	if paramName == "" {
		paramName = existingName
	}
	groupName := strings.TrimSpace(req.GroupName)
	if groupName == "" {
		groupName = existingGroup
	} else if !settingGroupSet[groupName] {
		fail(c, http.StatusUnprocessableEntity, "参数分组非法")
		return
	}
	remark := strings.TrimSpace(req.Remark)
	if req.Remark == "" && existingRemark != "" {
		remark = existingRemark
	}
	if _, err := s.db.Exec(
		`UPDATE system_settings SET param_name=?, param_value=?, group_name=?, value_type=?, remark=?, updated_at=? WHERE id=?`,
		paramName, normVal, groupName, valueType, remark, nowStr(), id,
	); err != nil {
		fail(c, http.StatusInternalServerError, "更新参数失败")
		return
	}
	ok(c, gin.H{"id": id, "paramKey": existingKey, "paramValue": normVal})
}

func (s *Server) deleteSetting(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "参数 ID 非法")
		return
	}
	var builtin int
	err := s.db.QueryRow(`SELECT builtin FROM system_settings WHERE id = ?`, id).Scan(&builtin)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "系统参数不存在")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除参数失败")
		return
	}
	if builtin == 1 {
		fail(c, http.StatusUnprocessableEntity, "系统内置参数不可删除")
		return
	}
	if _, err := s.db.Exec(`DELETE FROM system_settings WHERE id = ?`, id); err != nil {
		fail(c, http.StatusInternalServerError, "删除参数失败")
		return
	}
	ok(c, gin.H{"deleted": 1})
}
