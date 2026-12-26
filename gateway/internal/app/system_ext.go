package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

var (
	roleCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,31}$`)
	deptCodePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{1,31}$`)
	dictCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)
	menuNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{1,63}$`)
	permCodePattern = regexp.MustCompile(`^[a-z][a-z0-9:_-]{1,63}$`)
)

type permissionItem struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type permissionGroup struct {
	Group string           `json:"group"`
	Items []permissionItem `json:"items"`
}

func permissionCatalog() []permissionGroup {
	item := func(code, label string) permissionItem { return permissionItem{Code: code, Label: label} }
	return []permissionGroup{
		{Group: "后台业务", Items: []permissionItem{
			item("dashboard:view", "查看概览"),
			item("biz:customer:view", "查看客户"), item("biz:customer:manage", "管理客户"),
			item("biz:ticket:view", "查看工单"), item("biz:ticket:manage", "管理工单"),
			item("biz:order:view", "查看合同订单"), item("biz:order:manage", "管理合同订单"),
			item("biz:approval:view", "查看审批中心"), item("biz:approval:review", "审批业务与AI操作"),
		}},
		{Group: "智能中心", Items: []permissionItem{
			item("assistant:view", "使用智能助手"), item("assistant:debug", "进入助手调试台"),
			item("conversations:view", "查看会话与记录"), item("conversations:delete", "删除会话"),
			item("kb:view", "查看知识库"), item("workflows:view", "查看工作流"),
			item("tools:view", "查看工具与契约"), item("models:view", "查看模型与转发"),
			item("evals:view", "查看评测与追踪"),
			item("mcp:view", "查看 MCP 服务"), item("mcp:manage", "管理 MCP 令牌与调试"),
		}},
		{Group: "系统管理", Items: []permissionItem{
			item("system:user:view", "查看用户"), item("system:user:manage", "管理用户"),
			item("system:role:view", "查看角色"), item("system:role:manage", "管理角色与权限"),
			item("system:menu:view", "查看菜单"), item("system:menu:manage", "管理菜单"),
			item("system:dept:view", "查看部门"), item("system:dept:manage", "管理部门"),
			item("system:dict:view", "查看字典"), item("system:dict:manage", "管理字典"),
			item("system:notice:view", "查看通知公告"), item("system:notice:manage", "发布与管理通知公告"),
			item("system:setting:view", "查看参数设置"), item("system:setting:manage", "修改参数设置"),
			item("system:log:view", "查看操作日志"),
		}},
	}
}

func knownPermission(code string) bool {
	if code == "*" {
		return true
	}
	for _, group := range permissionCatalog() {
		for _, item := range group.Items {
			if item.Code == code {
				return true
			}
		}
	}
	return false
}

func normalizePermissions(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		code := strings.TrimSpace(item)
		if code == "" {
			continue
		}
		if !knownPermission(code) {
			return nil, fmt.Errorf("未知权限码：%s", code)
		}
		if !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("至少需要选择一个权限")
	}
	return out, nil
}

func (s *Server) listPermissionCatalog(c *gin.Context) {
	ok(c, gin.H{"groups": permissionCatalog()})
}

// ── Roles ───────────────────────────────────────────────────────────────────

type roleInput struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	DataScope   string   `json:"dataScope"`
}

var validDataScopes = map[string]bool{
	"all":            true,
	"dept_and_child": true,
	"dept":           true,
	"self":           true,
}

func normalizeDataScope(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "all", nil
	}
	if !validDataScopes[s] {
		return "", fmt.Errorf("数据权限范围非法（可选：all / dept_and_child / dept / self）")
	}
	return s, nil
}

func (s *Server) createRole(c *gin.Context) {
	var req roleInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	if !roleCodePattern.MatchString(req.Code) {
		fail(c, http.StatusUnprocessableEntity, "角色标识需为 2~32 位小写字母/数字/下划线/连字符，且以字母开头")
		return
	}
	if req.Name == "" {
		fail(c, http.StatusUnprocessableEntity, "角色名称不能为空")
		return
	}
	perms, err := normalizePermissions(req.Permissions)
	if err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	scope, err := normalizeDataScope(req.DataScope)
	if err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var exists int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM roles WHERE code = ?`, req.Code).Scan(&exists); err != nil {
		fail(c, http.StatusInternalServerError, "创建角色失败")
		return
	}
	if exists > 0 {
		fail(c, http.StatusConflict, "角色标识已存在")
		return
	}
	raw, _ := json.Marshal(perms)
	res, err := s.db.Exec(`INSERT INTO roles(code, name, permissions, data_scope) VALUES(?,?,?,?)`, req.Code, req.Name, string(raw), scope)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建角色失败")
		return
	}
	id, _ := res.LastInsertId()
	ok(c, gin.H{"id": id})
}

func (s *Server) updateRole(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "角色 ID 非法")
		return
	}
	var req roleInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var existingCode string
	err := s.db.QueryRow(`SELECT code FROM roles WHERE id = ?`, id).Scan(&existingCode)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "角色不存在")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "更新角色失败")
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	perms := req.Permissions
	if existingCode == "admin" {
		req.Code = "admin"
		perms = []string{"*"}
	} else {
		if !roleCodePattern.MatchString(req.Code) {
			fail(c, http.StatusUnprocessableEntity, "角色标识非法")
			return
		}
		var dup int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM roles WHERE code = ? AND id <> ?`, req.Code, id).Scan(&dup)
		if dup > 0 {
			fail(c, http.StatusConflict, "角色标识已存在")
			return
		}
	}
	if req.Name == "" {
		fail(c, http.StatusUnprocessableEntity, "角色名称不能为空")
		return
	}
	normalized, err := normalizePermissions(perms)
	if err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	scope, err := normalizeDataScope(req.DataScope)
	if err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if existingCode == "admin" {
		scope = "all"
	}
	raw, _ := json.Marshal(normalized)
	if _, err := s.db.Exec(`UPDATE roles SET code=?, name=?, permissions=?, data_scope=? WHERE id=?`, req.Code, req.Name, string(raw), scope, id); err != nil {
		fail(c, http.StatusInternalServerError, "更新角色失败")
		return
	}
	ok(c, gin.H{"id": id})
}

func (s *Server) deleteRole(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "角色 ID 非法")
		return
	}
	var code string
	err := s.db.QueryRow(`SELECT code FROM roles WHERE id = ?`, id).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "角色不存在")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除角色失败")
		return
	}
	if code == "admin" {
		fail(c, http.StatusUnprocessableEntity, "内置管理员角色不可删除")
		return
	}
	var used int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role_id = ?`, id).Scan(&used); err != nil {
		fail(c, http.StatusInternalServerError, "删除角色失败")
		return
	}
	if used > 0 {
		fail(c, http.StatusUnprocessableEntity, "该角色下仍有用户，无法删除")
		return
	}
	if _, err := s.db.Exec(`DELETE FROM roles WHERE id = ?`, id); err != nil {
		fail(c, http.StatusInternalServerError, "删除角色失败")
		return
	}
	ok(c, gin.H{"deleted": 1})
}

// ── Menus CRUD ──────────────────────────────────────────────────────────────

type menuInput struct {
	ParentID       int64  `json:"parentId"`
	Name           string `json:"name"`
	Title          string `json:"title"`
	Path           string `json:"path"`
	Component      string `json:"component"`
	Icon           string `json:"icon"`
	Type           string `json:"type"`
	Sort           int    `json:"sort"`
	PermissionCode string `json:"permissionCode"`
	KeepAlive      bool   `json:"keepAlive"`
}

func (s *Server) validateMenuInput(req *menuInput, excludeID int64) error {
	req.Name = strings.TrimSpace(req.Name)
	req.Title = strings.TrimSpace(req.Title)
	req.Path = strings.TrimSpace(req.Path)
	req.Component = strings.TrimSpace(req.Component)
	req.Icon = strings.TrimSpace(req.Icon)
	req.Type = strings.TrimSpace(req.Type)
	req.PermissionCode = strings.TrimSpace(req.PermissionCode)
	if !menuNamePattern.MatchString(req.Name) {
		return errors.New("菜单名称需为 2~64 位字母/数字/下划线/连字符")
	}
	if req.Title == "" {
		return errors.New("菜单标题不能为空")
	}
	if req.Type != "menu" && req.Type != "dir" {
		return errors.New("菜单类型只能是 menu 或 dir")
	}
	if !strings.HasPrefix(req.Path, "/") {
		return errors.New("路由路径必须以 / 开头")
	}
	if req.Type == "menu" && req.Component == "" {
		return errors.New("菜单必须填写组件路径，例如 customers/index")
	}
	if req.PermissionCode != "" && !permCodePattern.MatchString(req.PermissionCode) {
		return errors.New("权限码格式非法")
	}
	if req.ParentID < 0 {
		return errors.New("父级非法")
	}
	if req.ParentID > 0 {
		if req.ParentID == excludeID {
			return errors.New("父级不能是自身")
		}
		var parentType string
		err := s.db.QueryRow(`SELECT type FROM menus WHERE id = ?`, req.ParentID).Scan(&parentType)
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("父级菜单不存在")
		}
		if err != nil {
			return err
		}
		if parentType != "dir" {
			return errors.New("父级必须是目录")
		}
		// Prevent cycles when editing: walk ancestors of the requested parent.
		cur := req.ParentID
		for steps := 0; cur > 0 && steps < 64; steps++ {
			if cur == excludeID {
				return errors.New("父级不能是自身的子菜单")
			}
			var next int64
			if err := s.db.QueryRow(`SELECT parent_id FROM menus WHERE id = ?`, cur).Scan(&next); err != nil {
				break
			}
			cur = next
		}
	}
	var dupName, dupPath int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM menus WHERE name = ? AND id <> ?`, req.Name, excludeID).Scan(&dupName); err != nil {
		return err
	}
	if dupName > 0 {
		return errors.New("菜单名称已存在")
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM menus WHERE path = ? AND id <> ?`, req.Path, excludeID).Scan(&dupPath); err != nil {
		return err
	}
	if dupPath > 0 {
		return errors.New("路由路径已存在")
	}
	return nil
}

func (s *Server) createMenu(c *gin.Context) {
	var req menuInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := s.validateMenuInput(&req, 0); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	keep := 0
	if req.KeepAlive {
		keep = 1
	}
	res, err := s.db.Exec(
		`INSERT INTO menus(parent_id,name,title,path,component,icon,type,sort,permission_code,keep_alive,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		req.ParentID, req.Name, req.Title, req.Path, req.Component, req.Icon, req.Type, req.Sort, req.PermissionCode, keep, nowStr(),
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建菜单失败")
		return
	}
	id, _ := res.LastInsertId()
	ok(c, gin.H{"id": id})
}

func (s *Server) updateMenu(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "菜单 ID 非法")
		return
	}
	var exists int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM menus WHERE id = ?`, id).Scan(&exists); err != nil {
		fail(c, http.StatusInternalServerError, "更新菜单失败")
		return
	}
	if exists == 0 {
		fail(c, http.StatusNotFound, "菜单不存在")
		return
	}
	var req menuInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := s.validateMenuInput(&req, id); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if req.Type == "dir" {
		req.Component = ""
	}
	keep := 0
	if req.KeepAlive {
		keep = 1
	}
	if _, err := s.db.Exec(
		`UPDATE menus SET parent_id=?, name=?, title=?, path=?, component=?, icon=?, type=?, sort=?, permission_code=?, keep_alive=? WHERE id=?`,
		req.ParentID, req.Name, req.Title, req.Path, req.Component, req.Icon, req.Type, req.Sort, req.PermissionCode, keep, id,
	); err != nil {
		fail(c, http.StatusInternalServerError, "更新菜单失败")
		return
	}
	ok(c, gin.H{"id": id})
}

func (s *Server) deleteMenu(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "菜单 ID 非法")
		return
	}
	var children int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM menus WHERE parent_id = ?`, id).Scan(&children); err != nil {
		fail(c, http.StatusInternalServerError, "删除菜单失败")
		return
	}
	if children > 0 {
		fail(c, http.StatusUnprocessableEntity, "存在子菜单，请先删除子菜单")
		return
	}
	res, err := s.db.Exec(`DELETE FROM menus WHERE id = ?`, id)
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除菜单失败")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		fail(c, http.StatusNotFound, "菜单不存在")
		return
	}
	ok(c, gin.H{"deleted": 1, "note": "菜单变更需重新登录后生效"})
}

// ── Departments ─────────────────────────────────────────────────────────────

type deptItem struct {
	ID        int64  `json:"id"`
	ParentID  int64  `json:"parentId"`
	Name      string `json:"name"`
	Code      string `json:"code"`
	Leader    string `json:"leader"`
	Phone     string `json:"phone"`
	Sort      int    `json:"sort"`
	Status    int    `json:"status"`
	UserCount int    `json:"userCount"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type deptInput struct {
	ParentID int64  `json:"parentId"`
	Name     string `json:"name"`
	Code     string `json:"code"`
	Leader   string `json:"leader"`
	Phone    string `json:"phone"`
	Sort     int    `json:"sort"`
	Status   *int   `json:"status"`
}

func (s *Server) listDepartments(c *gin.Context) {
	rows, err := s.db.Query(
		`SELECT d.id, d.parent_id, d.name, d.code, d.leader, d.phone, d.sort, d.status, d.created_at, d.updated_at,
			(SELECT COUNT(*) FROM users u WHERE u.dept_id = d.id) AS user_count
		 FROM departments d ORDER BY d.sort ASC, d.id ASC`)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询部门失败")
		return
	}
	defer rows.Close()
	items := make([]deptItem, 0)
	for rows.Next() {
		var it deptItem
		if err := rows.Scan(&it.ID, &it.ParentID, &it.Name, &it.Code, &it.Leader, &it.Phone, &it.Sort, &it.Status, &it.CreatedAt, &it.UpdatedAt, &it.UserCount); err != nil {
			fail(c, http.StatusInternalServerError, "查询部门失败")
			return
		}
		items = append(items, it)
	}
	ok(c, gin.H{"items": items})
}

func (s *Server) departmentExists(id int64) bool {
	if id <= 0 {
		return true
	}
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM departments WHERE id = ?`, id).Scan(&count); err != nil {
		return false
	}
	return count > 0
}

func (s *Server) validateDeptInput(req *deptInput, excludeID int64) error {
	req.Name = strings.TrimSpace(req.Name)
	req.Code = strings.TrimSpace(req.Code)
	req.Leader = strings.TrimSpace(req.Leader)
	req.Phone = strings.TrimSpace(req.Phone)
	if req.Name == "" {
		return errors.New("部门名称不能为空")
	}
	if !deptCodePattern.MatchString(req.Code) {
		return errors.New("部门编码需为 2~32 位字母/数字/下划线/连字符，且以字母开头")
	}
	if req.ParentID < 0 {
		return errors.New("上级部门非法")
	}
	if req.ParentID > 0 {
		if req.ParentID == excludeID {
			return errors.New("上级部门不能是自身")
		}
		var exists int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM departments WHERE id = ?`, req.ParentID).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return errors.New("上级部门不存在")
		}
		cur := req.ParentID
		for steps := 0; cur > 0 && steps < 64; steps++ {
			if cur == excludeID {
				return errors.New("上级部门不能是自身的下级部门")
			}
			var next int64
			if err := s.db.QueryRow(`SELECT parent_id FROM departments WHERE id = ?`, cur).Scan(&next); err != nil {
				break
			}
			cur = next
		}
	}
	var dup int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM departments WHERE code = ? AND id <> ?`, req.Code, excludeID).Scan(&dup); err != nil {
		return err
	}
	if dup > 0 {
		return errors.New("部门编码已存在")
	}
	return nil
}

func (s *Server) createDepartment(c *gin.Context) {
	var req deptInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := s.validateDeptInput(&req, 0); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	status := 1
	if req.Status != nil {
		if *req.Status != 0 && *req.Status != 1 {
			fail(c, http.StatusUnprocessableEntity, "状态取值非法")
			return
		}
		status = *req.Status
	}
	now := nowStr()
	res, err := s.db.Exec(
		`INSERT INTO departments(parent_id,name,code,leader,phone,sort,status,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		req.ParentID, req.Name, req.Code, req.Leader, req.Phone, req.Sort, status, now, now,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建部门失败")
		return
	}
	id, _ := res.LastInsertId()
	ok(c, gin.H{"id": id})
}

func (s *Server) updateDepartment(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "部门 ID 非法")
		return
	}
	var req deptInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var exists int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM departments WHERE id = ?`, id).Scan(&exists); err != nil {
		fail(c, http.StatusInternalServerError, "更新部门失败")
		return
	}
	if exists == 0 {
		fail(c, http.StatusNotFound, "部门不存在")
		return
	}
	if err := s.validateDeptInput(&req, id); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	status := 1
	if req.Status != nil {
		if *req.Status != 0 && *req.Status != 1 {
			fail(c, http.StatusUnprocessableEntity, "状态取值非法")
			return
		}
		status = *req.Status
	}
	if _, err := s.db.Exec(
		`UPDATE departments SET parent_id=?, name=?, code=?, leader=?, phone=?, sort=?, status=?, updated_at=? WHERE id=?`,
		req.ParentID, req.Name, req.Code, req.Leader, req.Phone, req.Sort, status, nowStr(), id,
	); err != nil {
		fail(c, http.StatusInternalServerError, "更新部门失败")
		return
	}
	ok(c, gin.H{"id": id})
}

func (s *Server) deleteDepartment(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "部门 ID 非法")
		return
	}
	var children, users int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM departments WHERE parent_id = ?`, id).Scan(&children); err != nil {
		fail(c, http.StatusInternalServerError, "删除部门失败")
		return
	}
	if children > 0 {
		fail(c, http.StatusUnprocessableEntity, "存在下级部门，请先删除下级部门")
		return
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE dept_id = ?`, id).Scan(&users); err != nil {
		fail(c, http.StatusInternalServerError, "删除部门失败")
		return
	}
	if users > 0 {
		fail(c, http.StatusUnprocessableEntity, "该部门下仍有用户，无法删除")
		return
	}
	res, err := s.db.Exec(`DELETE FROM departments WHERE id = ?`, id)
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除部门失败")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		fail(c, http.StatusNotFound, "部门不存在")
		return
	}
	ok(c, gin.H{"deleted": 1})
}

// ── Dictionaries ────────────────────────────────────────────────────────────

type dictTypeItem struct {
	ID        int64  `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Status    int    `json:"status"`
	Remark    string `json:"remark"`
	ItemCount int    `json:"itemCount"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type dictTypeInput struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Status *int   `json:"status"`
	Remark string `json:"remark"`
}

func (s *Server) listDictTypes(c *gin.Context) {
	rows, err := s.db.Query(
		`SELECT t.id, t.code, t.name, t.status, t.remark, t.created_at, t.updated_at,
			(SELECT COUNT(*) FROM dict_items i WHERE i.type_id = t.id) AS item_count
		 FROM dict_types t ORDER BY t.id ASC`)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询字典失败")
		return
	}
	defer rows.Close()
	items := make([]dictTypeItem, 0)
	for rows.Next() {
		var it dictTypeItem
		if err := rows.Scan(&it.ID, &it.Code, &it.Name, &it.Status, &it.Remark, &it.CreatedAt, &it.UpdatedAt, &it.ItemCount); err != nil {
			fail(c, http.StatusInternalServerError, "查询字典失败")
			return
		}
		items = append(items, it)
	}
	ok(c, gin.H{"items": items})
}

func (s *Server) createDictType(c *gin.Context) {
	var req dictTypeInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.Remark = strings.TrimSpace(req.Remark)
	if !dictCodePattern.MatchString(req.Code) {
		fail(c, http.StatusUnprocessableEntity, "字典编码需为 2~64 位小写字母/数字/下划线，且以字母开头")
		return
	}
	if req.Name == "" {
		fail(c, http.StatusUnprocessableEntity, "字典名称不能为空")
		return
	}
	var exists int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM dict_types WHERE code = ?`, req.Code).Scan(&exists); err != nil {
		fail(c, http.StatusInternalServerError, "创建字典失败")
		return
	}
	if exists > 0 {
		fail(c, http.StatusConflict, "字典编码已存在")
		return
	}
	status := 1
	if req.Status != nil {
		if *req.Status != 0 && *req.Status != 1 {
			fail(c, http.StatusUnprocessableEntity, "状态取值非法")
			return
		}
		status = *req.Status
	}
	now := nowStr()
	res, err := s.db.Exec(
		`INSERT INTO dict_types(code,name,status,remark,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
		req.Code, req.Name, status, req.Remark, now, now,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建字典失败")
		return
	}
	id, _ := res.LastInsertId()
	ok(c, gin.H{"id": id})
}

func (s *Server) updateDictType(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "字典 ID 非法")
		return
	}
	var req dictTypeInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.Remark = strings.TrimSpace(req.Remark)
	if !dictCodePattern.MatchString(req.Code) || req.Name == "" {
		fail(c, http.StatusUnprocessableEntity, "字典编码或名称非法")
		return
	}
	var exists, dup int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM dict_types WHERE id = ?`, id).Scan(&exists); err != nil {
		fail(c, http.StatusInternalServerError, "更新字典失败")
		return
	}
	if exists == 0 {
		fail(c, http.StatusNotFound, "字典不存在")
		return
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM dict_types WHERE code = ? AND id <> ?`, req.Code, id).Scan(&dup); err != nil {
		fail(c, http.StatusInternalServerError, "更新字典失败")
		return
	}
	if dup > 0 {
		fail(c, http.StatusConflict, "字典编码已存在")
		return
	}
	status := 1
	if req.Status != nil {
		if *req.Status != 0 && *req.Status != 1 {
			fail(c, http.StatusUnprocessableEntity, "状态取值非法")
			return
		}
		status = *req.Status
	}
	if _, err := s.db.Exec(
		`UPDATE dict_types SET code=?, name=?, status=?, remark=?, updated_at=? WHERE id=?`,
		req.Code, req.Name, status, req.Remark, nowStr(), id,
	); err != nil {
		fail(c, http.StatusInternalServerError, "更新字典失败")
		return
	}
	ok(c, gin.H{"id": id})
}

func (s *Server) deleteDictType(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "字典 ID 非法")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除字典失败")
		return
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(`DELETE FROM dict_types WHERE id = ?`, id)
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除字典失败")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		fail(c, http.StatusNotFound, "字典不存在")
		return
	}
	if _, err := tx.Exec(`DELETE FROM dict_items WHERE type_id = ?`, id); err != nil {
		fail(c, http.StatusInternalServerError, "删除字典失败")
		return
	}
	if err := tx.Commit(); err != nil {
		fail(c, http.StatusInternalServerError, "删除字典失败")
		return
	}
	ok(c, gin.H{"deleted": 1})
}

type dictItem struct {
	ID        int64  `json:"id"`
	TypeID    int64  `json:"typeId"`
	Label     string `json:"label"`
	Value     string `json:"value"`
	Sort      int    `json:"sort"`
	Status    int    `json:"status"`
	Remark    string `json:"remark"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type dictItemInput struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	Sort   int    `json:"sort"`
	Status *int   `json:"status"`
	Remark string `json:"remark"`
}

func (s *Server) dictTypeExists(id int64) bool {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM dict_types WHERE id = ?`, id).Scan(&count); err != nil {
		return false
	}
	return count > 0
}

func (s *Server) listDictItems(c *gin.Context) {
	typeID, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "字典 ID 非法")
		return
	}
	if !s.dictTypeExists(typeID) {
		fail(c, http.StatusNotFound, "字典不存在")
		return
	}
	rows, err := s.db.Query(
		`SELECT id, type_id, label, value, sort, status, remark, created_at, updated_at
		 FROM dict_items WHERE type_id = ? ORDER BY sort ASC, id ASC`, typeID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询字典项失败")
		return
	}
	defer rows.Close()
	items := make([]dictItem, 0)
	for rows.Next() {
		var it dictItem
		if err := rows.Scan(&it.ID, &it.TypeID, &it.Label, &it.Value, &it.Sort, &it.Status, &it.Remark, &it.CreatedAt, &it.UpdatedAt); err != nil {
			fail(c, http.StatusInternalServerError, "查询字典项失败")
			return
		}
		items = append(items, it)
	}
	ok(c, gin.H{"items": items})
}

func (s *Server) createDictItem(c *gin.Context) {
	typeID, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "字典 ID 非法")
		return
	}
	if !s.dictTypeExists(typeID) {
		fail(c, http.StatusNotFound, "字典不存在")
		return
	}
	var req dictItemInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	req.Label = strings.TrimSpace(req.Label)
	req.Value = strings.TrimSpace(req.Value)
	req.Remark = strings.TrimSpace(req.Remark)
	if req.Label == "" || req.Value == "" {
		fail(c, http.StatusUnprocessableEntity, "字典项标签与键值不能为空")
		return
	}
	status := 1
	if req.Status != nil {
		if *req.Status != 0 && *req.Status != 1 {
			fail(c, http.StatusUnprocessableEntity, "状态取值非法")
			return
		}
		status = *req.Status
	}
	now := nowStr()
	res, err := s.db.Exec(
		`INSERT INTO dict_items(type_id,label,value,sort,status,remark,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)`,
		typeID, req.Label, req.Value, req.Sort, status, req.Remark, now, now,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建字典项失败")
		return
	}
	id, _ := res.LastInsertId()
	ok(c, gin.H{"id": id})
}

func (s *Server) updateDictItem(c *gin.Context) {
	typeID, okType := pathID(c)
	itemID, errID := parseInt64ParamStrict(c, "itemId")
	if !okType || errID != nil || itemID <= 0 {
		fail(c, http.StatusUnprocessableEntity, "字典项 ID 非法")
		return
	}
	var req dictItemInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	req.Label = strings.TrimSpace(req.Label)
	req.Value = strings.TrimSpace(req.Value)
	req.Remark = strings.TrimSpace(req.Remark)
	if req.Label == "" || req.Value == "" {
		fail(c, http.StatusUnprocessableEntity, "字典项标签与键值不能为空")
		return
	}
	status := 1
	if req.Status != nil {
		if *req.Status != 0 && *req.Status != 1 {
			fail(c, http.StatusUnprocessableEntity, "状态取值非法")
			return
		}
		status = *req.Status
	}
	res, err := s.db.Exec(
		`UPDATE dict_items SET label=?, value=?, sort=?, status=?, remark=?, updated_at=? WHERE id=? AND type_id=?`,
		req.Label, req.Value, req.Sort, status, req.Remark, nowStr(), itemID, typeID,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "更新字典项失败")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		fail(c, http.StatusNotFound, "字典项不存在")
		return
	}
	ok(c, gin.H{"id": itemID})
}

func (s *Server) deleteDictItem(c *gin.Context) {
	typeID, okType := pathID(c)
	itemID, errID := parseInt64ParamStrict(c, "itemId")
	if !okType || errID != nil || itemID <= 0 {
		fail(c, http.StatusUnprocessableEntity, "字典项 ID 非法")
		return
	}
	res, err := s.db.Exec(`DELETE FROM dict_items WHERE id = ? AND type_id = ?`, itemID, typeID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除字典项失败")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		fail(c, http.StatusNotFound, "字典项不存在")
		return
	}
	ok(c, gin.H{"deleted": 1})
}

// ── Operation logs ──────────────────────────────────────────────────────────

type operationLogItem struct {
	ID         int64  `json:"id"`
	UserID     int64  `json:"userId"`
	Username   string `json:"username"`
	Module     string `json:"module"`
	Action     string `json:"action"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	Target     string `json:"target"`
	StatusCode int    `json:"statusCode"`
	DurationMs int64  `json:"durationMs"`
	IP         string `json:"ip"`
	CreatedAt  string `json:"createdAt"`
}

func (s *Server) listOperationLogs(c *gin.Context) {
	page := queryInt(c, "page", 1, 1, 100000)
	pageSize := queryInt(c, "pageSize", 10, 1, 100)
	where := "1=1"
	args := make([]any, 0, 6)
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		where += " AND (username LIKE ? OR path LIKE ? OR module LIKE ? OR action LIKE ?)"
		like := "%" + keyword + "%"
		args = append(args, like, like, like, like)
	}
	if username := strings.TrimSpace(c.Query("username")); username != "" {
		where += " AND username = ?"
		args = append(args, username)
	}
	if module := strings.TrimSpace(c.Query("module")); module != "" {
		where += " AND module = ?"
		args = append(args, module)
	}
	if method := strings.TrimSpace(c.Query("method")); method != "" {
		where += " AND method = ?"
		args = append(args, strings.ToUpper(method))
	}
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM operation_logs WHERE `+where, args...).Scan(&total); err != nil {
		fail(c, http.StatusInternalServerError, "查询操作日志失败")
		return
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(
		`SELECT id, user_id, username, module, action, method, path, target, status_code, duration_ms, ip, created_at
		 FROM operation_logs WHERE `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询操作日志失败")
		return
	}
	defer rows.Close()
	items := make([]operationLogItem, 0)
	for rows.Next() {
		var it operationLogItem
		if err := rows.Scan(&it.ID, &it.UserID, &it.Username, &it.Module, &it.Action, &it.Method, &it.Path, &it.Target, &it.StatusCode, &it.DurationMs, &it.IP, &it.CreatedAt); err != nil {
			fail(c, http.StatusInternalServerError, "查询操作日志失败")
			return
		}
		items = append(items, it)
	}
	ok(c, gin.H{"items": items, "total": total, "page": page, "pageSize": pageSize})
}
