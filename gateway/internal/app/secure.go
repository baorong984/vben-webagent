package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const (
	ctxUserID   = "webagent_user_id"
	ctxRoleID   = "webagent_role_id"
	ctxUsername = "webagent_username"
)

type authClaims struct {
	jwt.RegisteredClaims
	RoleID   int64  `json:"role_id"`
	Username string `json:"username"`
}

func (s *Server) issueToken(userID, roleID int64, username string) (string, error) {
	now := time.Now()
	claims := authClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(s.cfg.TokenTTLHours) * time.Hour)),
		},
		RoleID:   roleID,
		Username: username,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.cfg.JWTSecret))
}

func (s *Server) parseToken(raw string) (*authClaims, error) {
	claims := &authClaims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if t.Method == nil || t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(s.cfg.JWTSecret), nil
	})
	if err != nil || !token.Valid {
		return nil, errors.New("invalid token")
	}
	if claims.Subject == "" {
		return nil, errors.New("token missing subject")
	}
	return claims, nil
}

func (s *Server) authRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			fail(c, http.StatusUnauthorized, "未登录或登录已过期")
			c.Abort()
			return
		}
		raw := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		claims, err := s.parseToken(raw)
		if err != nil {
			fail(c, http.StatusUnauthorized, "未登录或登录已过期")
			c.Abort()
			return
		}
		uid, err := strconv.ParseInt(claims.Subject, 10, 64)
		if err != nil {
			fail(c, http.StatusUnauthorized, "未登录或登录已过期")
			c.Abort()
			return
		}
		c.Set(ctxUserID, uid)
		c.Set(ctxRoleID, claims.RoleID)
		c.Set(ctxUsername, claims.Username)
		c.Next()
	}
}

func (s *Server) requirePermission(code string) gin.HandlerFunc {
	return func(c *gin.Context) {
		roleID := currentRoleID(c)
		perms, err := s.rolePermissions(roleID)
		if err != nil {
			fail(c, http.StatusInternalServerError, "查询用户权限失败")
			c.Abort()
			return
		}
		if !hasPermission(perms, code) {
			fail(c, http.StatusForbidden, "无权限访问："+code)
			c.Abort()
			return
		}
		c.Next()
	}
}

func (s *Server) rolePermissions(roleID int64) ([]string, error) {
	var raw string
	err := s.db.QueryRow(`SELECT permissions FROM roles WHERE id = ?`, roleID).Scan(&raw)
	if err != nil {
		return nil, err
	}
	perms := make([]string, 0, 8)
	if err := json.Unmarshal([]byte(raw), &perms); err != nil {
		return nil, err
	}
	return perms, nil
}

func hasPermission(perms []string, code string) bool {
	for _, p := range perms {
		if p == "*" || p == code {
			return true
		}
	}
	return false
}

func currentUserID(c *gin.Context) int64 {
	if v, ok := c.Get(ctxUserID); ok {
		if id, ok := v.(int64); ok {
			return id
		}
	}
	return 0
}

func currentUsername(c *gin.Context) string {
	if v, ok := c.Get(ctxUsername); ok {
		if name, ok := v.(string); ok {
			return name
		}
	}
	return ""
}

func currentRoleID(c *gin.Context) int64 {
	if v, ok := c.Get(ctxRoleID); ok {
		if id, ok := v.(int64); ok {
			return id
		}
	}
	return 0
}

func ok(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": data, "message": "ok"})
}

func fail(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"code": status, "data": nil, "message": msg})
}

func assistantDetail(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"code": status, "message": msg, "detail": msg})
}

func decodeStrict(c *gin.Context, dst any) error {
	if c.Request.Body == nil {
		return errors.New("<root>: 请求体不能为空")
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("<root>: 请求体必须是合法 JSON 且不含未列出字段: %v", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("<root>: 请求体只能包含一个 JSON 对象")
	}
	return nil
}

func queryInt(c *gin.Context, key string, def, min, max int) int {
	raw := c.Query(key)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	if min > 0 && n < min {
		n = min
	}
	if max > 0 && n > max {
		n = max
	}
	return n
}

func pathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimRight(strings.Repeat("?,", n), ",")
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func truncateBytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	b := []byte(s)[:max]
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return string(b)
}

func jsonString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
