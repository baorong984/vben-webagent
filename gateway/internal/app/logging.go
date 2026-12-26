package app

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var operationResourceNames = []struct {
	prefix string
	name   string
}{
	{"/api/biz/customers", "客户管理"},
	{"/api/biz/tickets", "工单管理"},
	{"/api/biz/orders", "合同订单"},
	{"/api/approvals", "审批中心"},
	{"/api/system/users", "用户管理"},
	{"/api/system/roles", "角色权限"},
	{"/api/system/menus", "菜单管理"},
	{"/api/system/departments", "部门管理"},
	{"/api/system/dicts", "字典管理"},
	{"/api/system/notices", "通知公告"},
	{"/api/system/settings", "参数设置"},
	{"/api/mcp/tokens", "MCP服务"},
	{"/api/workflows/execute", "工作流直调"},
}

func describeOperation(path, method string) (string, string) {
	verb := map[string]string{
		http.MethodPost: "新增", http.MethodPut: "修改", http.MethodDelete: "删除",
	}[method]
	for _, item := range operationResourceNames {
		if strings.HasPrefix(path, item.prefix) {
			action := verb
			if strings.HasPrefix(path, "/api/system/dicts") && strings.Contains(path, "/items") {
				action = verb + "字典项"
			}
			return item.name, action
		}
	}
	return "其他", verb
}

// operationLogger records state-changing /api requests (POST/PUT/DELETE) into
// operation_logs. Request bodies are never stored, and auth/assistant/ASR routes
// are excluded so long-lived streams are not delayed.
func (s *Server) operationLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		method := c.Request.Method
		if method != http.MethodPost && method != http.MethodPut && method != http.MethodDelete {
			return
		}
		path := c.Request.URL.Path
		if !strings.HasPrefix(path, "/api/") ||
			strings.HasPrefix(path, "/api/auth/") ||
			strings.HasPrefix(path, "/api/assistant") ||
			strings.HasPrefix(path, "/api/asr") ||
			path == "/api/mcp" {
			return
		}
		userID := currentUserID(c)
		if userID == 0 {
			return
		}
		module, action := describeOperation(path, method)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = s.db.ExecContext(ctx,
			`INSERT INTO operation_logs(user_id, username, module, action, method, path, target, status_code, duration_ms, ip, created_at)
			 VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
			userID, currentUsername(c), module, action, method, path, c.Param("id"),
			c.Writer.Status(), time.Since(start).Milliseconds(), c.ClientIP(), nowStr(),
		)
	}
}
