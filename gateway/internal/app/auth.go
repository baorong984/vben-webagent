package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) login(c *gin.Context) {
	var req loginRequest
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" || req.Password == "" {
		fail(c, http.StatusUnprocessableEntity, "用户名和密码不能为空")
		return
	}
	var (
		id           int64
		passwordHash string
		roleID       int64
		status       int
	)
	err := s.db.QueryRow(`SELECT id, password_hash, role_id, status FROM users WHERE username = ?`, username).
		Scan(&id, &passwordHash, &roleID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "登录失败，请稍后重试")
		return
	}
	if status != 1 {
		fail(c, http.StatusForbidden, "账号已被禁用")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)) != nil {
		fail(c, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	token, err := s.issueToken(id, roleID, username)
	if err != nil {
		fail(c, http.StatusInternalServerError, "登录失败，请稍后重试")
		return
	}
	ok(c, gin.H{"accessToken": token})
}

func (s *Server) logout(c *gin.Context) {
	ok(c, nil)
}

func (s *Server) codes(c *gin.Context) {
	perms, err := s.rolePermissions(currentRoleID(c))
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询权限失败")
		return
	}
	if perms == nil {
		perms = []string{}
	}
	ok(c, gin.H{"codes": perms})
}

func (s *Server) userInfo(c *gin.Context) {
	var (
		userId   = currentUserID(c)
		username string
		realName string
		roleCode string
		roleName string
	)
	err := s.db.QueryRow(
		`SELECT u.username, u.real_name, r.code, r.name FROM users u JOIN roles r ON r.id = u.role_id WHERE u.id = ?`,
		userId,
	).Scan(&username, &realName, &roleCode, &roleName)
	if err != nil {
		fail(c, http.StatusUnauthorized, "用户不存在或登录已过期")
		return
	}
	ok(c, gin.H{
		"userId":   userId,
		"username": username,
		"realName": realName,
		"roles":    []string{roleCode},
		"roleName": roleName,
		"homePath": "/dashboard",
	})
}

// MenuNode is the menu/route record returned to the frontend.
type MenuNode struct {
	ID             int64       `json:"id"`
	ParentID       int64       `json:"parentId"`
	Name           string      `json:"name"`
	Title          string      `json:"title"`
	Path           string      `json:"path"`
	Component      string      `json:"component"`
	Icon           string      `json:"icon"`
	Type           string      `json:"type"`
	Sort           int         `json:"sort"`
	PermissionCode string      `json:"permissionCode"`
	KeepAlive      bool        `json:"keepAlive"`
	Children       []*MenuNode `json:"children,omitempty"`
}

func (s *Server) allMenuNodes() ([]*MenuNode, error) {
	rows, err := s.db.Query(`SELECT id,parent_id,name,title,path,component,icon,type,sort,permission_code,keep_alive FROM menus ORDER BY sort, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	nodes := make([]*MenuNode, 0, 16)
	for rows.Next() {
		n := &MenuNode{}
		var keepAlive int
		if err := rows.Scan(&n.ID, &n.ParentID, &n.Name, &n.Title, &n.Path, &n.Component, &n.Icon, &n.Type, &n.Sort, &n.PermissionCode, &keepAlive); err != nil {
			return nil, err
		}
		n.KeepAlive = keepAlive == 1
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

func buildMenuTree(nodes []*MenuNode, allowed func(*MenuNode) bool) []*MenuNode {
	byID := make(map[int64]*MenuNode, len(nodes))
	childrenOf := make(map[int64][]*MenuNode, len(nodes))
	for _, n := range nodes {
		n.Children = nil
		byID[n.ID] = n
	}
	for _, n := range nodes {
		if !allowed(n) {
			continue
		}
		childrenOf[n.ParentID] = append(childrenOf[n.ParentID], n)
	}
	var attach func(list []*MenuNode) []*MenuNode
	attach = func(list []*MenuNode) []*MenuNode {
		out := make([]*MenuNode, 0, len(list))
		for _, n := range list {
			kids := attach(childrenOf[n.ID])
			n.Children = kids
			if n.Type == "dir" && len(kids) == 0 {
				continue
			}
			out = append(out, n)
		}
		return out
	}
	return attach(childrenOf[0])
}

func (s *Server) visibleMenus(roleID int64) ([]*MenuNode, error) {
	perms, err := s.rolePermissions(roleID)
	if err != nil {
		return nil, err
	}
	nodes, err := s.allMenuNodes()
	if err != nil {
		return nil, err
	}
	wildcard := false
	for _, p := range perms {
		if p == "*" {
			wildcard = true
			break
		}
	}
	tree := buildMenuTree(nodes, func(n *MenuNode) bool {
		if wildcard || n.PermissionCode == "" {
			return true
		}
		return hasPermission(perms, n.PermissionCode)
	})
	if tree == nil {
		tree = []*MenuNode{}
	}
	return tree, nil
}

func flattenMenus(tree []*MenuNode, out *[]*MenuNode) {
	for _, n := range tree {
		*out = append(*out, n)
		flattenMenus(n.Children, out)
	}
}

// authorizedPathsForRole returns the normalized leaf menu paths granted to a role.
// It is always non-nil so the upstream context serializes [] rather than null.
func (s *Server) authorizedPathsForRole(roleID int64) []string {
	tree, err := s.visibleMenus(roleID)
	if err != nil {
		return []string{}
	}
	flat := make([]*MenuNode, 0, 16)
	flattenMenus(tree, &flat)
	paths := make([]string, 0, len(flat))
	seen := make(map[string]bool, len(flat))
	for _, n := range flat {
		if n.Type != "menu" || strings.TrimSpace(n.Path) == "" {
			continue
		}
		p := strings.TrimSpace(n.Path)
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		if len(p) > 1 {
			p = strings.TrimRight(p, "/")
		}
		if !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	return paths
}

func (s *Server) menuAll(c *gin.Context) {
	tree, err := s.visibleMenus(currentRoleID(c))
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询菜单失败")
		return
	}
	ok(c, gin.H{"menus": tree, "homePath": "/dashboard"})
}

func (s *Server) listAllMenus(c *gin.Context) {
	nodes, err := s.allMenuNodes()
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询菜单失败")
		return
	}
	flat := make([]*MenuNode, 0, len(nodes))
	for _, n := range nodes {
		cp := *n
		cp.Children = nil
		flat = append(flat, &cp)
	}
	ok(c, gin.H{"items": flat})
}

func parseInt64Param(c *gin.Context, key string) int64 {
	n, _ := strconv.ParseInt(c.Param(key), 10, 64)
	return n
}

func parseInt64ParamStrict(c *gin.Context, key string) (int64, error) {
	return strconv.ParseInt(c.Param(key), 10, 64)
}
