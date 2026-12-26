package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type userItem struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	RealName  string `json:"realName"`
	RoleID    int64  `json:"roleId"`
	RoleName  string `json:"roleName"`
	DeptID    int64  `json:"deptId"`
	DeptName  string `json:"deptName"`
	Status    int    `json:"status"`
	CreatedAt string `json:"createdAt"`
}

func (s *Server) listUsers(c *gin.Context) {
	page := queryInt(c, "page", 1, 1, 100000)
	pageSize := queryInt(c, "pageSize", 10, 1, 100)
	keyword := strings.TrimSpace(c.Query("keyword"))

	where := "1=1"
	args := make([]any, 0, 3)
	if keyword != "" {
		where = "(u.username LIKE ? OR u.real_name LIKE ?)"
		args = append(args, "%"+keyword+"%", "%"+keyword+"%")
	}
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users u WHERE `+where, args...).Scan(&total); err != nil {
		fail(c, http.StatusInternalServerError, "查询用户失败")
		return
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(
		`SELECT u.id, u.username, u.real_name, u.role_id, COALESCE(r.name,''), u.dept_id, COALESCE(d.name,''), u.status, u.created_at
		 FROM users u LEFT JOIN roles r ON r.id = u.role_id LEFT JOIN departments d ON d.id = u.dept_id
		 WHERE `+where+` ORDER BY u.id ASC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询用户失败")
		return
	}
	defer rows.Close()
	items := make([]userItem, 0)
	for rows.Next() {
		var it userItem
		if err := rows.Scan(&it.ID, &it.Username, &it.RealName, &it.RoleID, &it.RoleName, &it.DeptID, &it.DeptName, &it.Status, &it.CreatedAt); err != nil {
			fail(c, http.StatusInternalServerError, "查询用户失败")
			return
		}
		items = append(items, it)
	}
	ok(c, gin.H{"items": items, "total": total, "page": page, "pageSize": pageSize})
}

type createUserRequest struct {
	Username string `json:"username"`
	RealName string `json:"realName"`
	Password string `json:"password"`
	RoleID   int64  `json:"roleId"`
	DeptID   int64  `json:"deptId"`
	Status   *int   `json:"status"`
}

func (s *Server) createUser(c *gin.Context) {
	var req createUserRequest
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 3 || len(req.Username) > 32 {
		fail(c, http.StatusUnprocessableEntity, "用户名长度需在 3~32 个字符之间")
		return
	}
	if len(req.Password) < 6 {
		fail(c, http.StatusUnprocessableEntity, "密码长度至少 6 位")
		return
	}
	if err := s.roleExists(req.RoleID); err != nil {
		fail(c, http.StatusUnprocessableEntity, "角色不存在")
		return
	}
	if !s.departmentExists(req.DeptID) {
		fail(c, http.StatusUnprocessableEntity, "部门不存在")
		return
	}
	var exists int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE username = ?`, req.Username).Scan(&exists); err != nil {
		fail(c, http.StatusInternalServerError, "创建用户失败")
		return
	}
	if exists > 0 {
		fail(c, http.StatusConflict, "用户名已存在")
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
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建用户失败")
		return
	}
	now := nowStr()
	res, err := s.db.Exec(
		`INSERT INTO users(username,password_hash,real_name,role_id,dept_id,status,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)`,
		req.Username, string(hash), strings.TrimSpace(req.RealName), req.RoleID, req.DeptID, status, now, now,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建用户失败")
		return
	}
	id, _ := res.LastInsertId()
	ok(c, gin.H{"id": id})
}

type updateUserRequest struct {
	RealName *string `json:"realName"`
	Password *string `json:"password"`
	RoleID   *int64  `json:"roleId"`
	DeptID   *int64  `json:"deptId"`
	Status   *int    `json:"status"`
}

func (s *Server) updateUser(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "用户 ID 非法")
		return
	}
	var req updateUserRequest
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var (
		realName string
		roleID   int64
		deptID   int64
		status   int
		hash     string
	)
	err := s.db.QueryRow(`SELECT real_name, role_id, dept_id, status, password_hash FROM users WHERE id = ?`, id).
		Scan(&realName, &roleID, &deptID, &status, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "更新用户失败")
		return
	}
	if req.RealName != nil {
		realName = strings.TrimSpace(*req.RealName)
	}
	if req.RoleID != nil {
		if err := s.roleExists(*req.RoleID); err != nil {
			fail(c, http.StatusUnprocessableEntity, "角色不存在")
			return
		}
		roleID = *req.RoleID
	}
	if req.DeptID != nil {
		if !s.departmentExists(*req.DeptID) {
			fail(c, http.StatusUnprocessableEntity, "部门不存在")
			return
		}
		deptID = *req.DeptID
	}
	if req.Status != nil {
		if *req.Status != 0 && *req.Status != 1 {
			fail(c, http.StatusUnprocessableEntity, "状态取值非法")
			return
		}
		if id == currentUserID(c) && *req.Status == 0 {
			fail(c, http.StatusUnprocessableEntity, "不能禁用当前登录账号")
			return
		}
		status = *req.Status
	}
	if req.Password != nil && *req.Password != "" {
		if len(*req.Password) < 6 {
			fail(c, http.StatusUnprocessableEntity, "密码长度至少 6 位")
			return
		}
		newHash, err := bcrypt.GenerateFromPassword([]byte(*req.Password), bcrypt.DefaultCost)
		if err != nil {
			fail(c, http.StatusInternalServerError, "更新用户失败")
			return
		}
		hash = string(newHash)
	}
	if _, err := s.db.Exec(
		`UPDATE users SET real_name=?, role_id=?, dept_id=?, status=?, password_hash=?, updated_at=? WHERE id=?`,
		realName, roleID, deptID, status, hash, nowStr(), id,
	); err != nil {
		fail(c, http.StatusInternalServerError, "更新用户失败")
		return
	}
	ok(c, gin.H{"id": id})
}

func (s *Server) deleteUser(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "用户 ID 非法")
		return
	}
	if id == currentUserID(c) {
		fail(c, http.StatusUnprocessableEntity, "不能删除当前登录账号")
		return
	}
	res, err := s.db.Exec(`DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除用户失败")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	ok(c, gin.H{"deleted": affected})
}

func (s *Server) roleExists(id int64) error {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM roles WHERE id = ?`, id).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Server) listRoles(c *gin.Context) {
	rows, err := s.db.Query(`SELECT id, code, name, permissions, COALESCE(data_scope, 'all') FROM roles ORDER BY id ASC`)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询角色失败")
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var (
			id        int64
			code      string
			name      string
			raw       string
			dataScope string
		)
		if err := rows.Scan(&id, &code, &name, &raw, &dataScope); err != nil {
			fail(c, http.StatusInternalServerError, "查询角色失败")
			return
		}
		perms := make([]string, 0)
		_ = json.Unmarshal([]byte(raw), &perms)
		if dataScope == "" {
			dataScope = "all"
		}
		items = append(items, gin.H{"id": id, "code": code, "name": name, "permissions": perms, "dataScope": dataScope})
	}
	ok(c, gin.H{"items": items})
}
