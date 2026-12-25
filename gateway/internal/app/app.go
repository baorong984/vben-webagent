package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"

	"webagent-console/gateway/internal/config"
	"webagent-console/gateway/internal/dataquery"
)

// Server wires configuration, storage and HTTP handlers for the gateway.
type Server struct {
	cfg    *config.Config
	driver string
	db     *sql.DB
	bizDB  *sql.DB
	dq     *dataquery.Executor
	engine *gin.Engine
}

// New initializes storage, seeds demo data and builds the HTTP router.
func New(cfg *config.Config) (*Server, error) {
	driver := strings.ToLower(strings.TrimSpace(cfg.DBDriver))
	if driver == "" {
		driver = "sqlite"
	}
	db, err := openGatewayDB(cfg, driver)
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, driver: driver, db: db}
	if err := s.migrateAndSeed(); err != nil {
		_ = db.Close()
		return nil, err
	}

	seedDemo := cfg.DataQuerySeedDemo
	demoSpec, err := dataquery.LoadOfflineDemo(cfg.DataQueryOfflineDemoPath)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init offline demo asset: %w", err)
	}
	ex, err := dataquery.NewExecutor(dataquery.ExecutorConfig{
		Driver:      cfg.DataQueryDriver,
		DSN:         cfg.DataQueryDSN,
		Timeout:     time.Duration(cfg.DataQueryTimeoutSeconds) * time.Second,
		MaskColumns: cfg.DataQueryMaskColumns,
		SeedDemo:    seedDemo,
		OfflineDemo: demoSpec,
		Guard: dataquery.GuardConfig{
			AllowedTables: cfg.DataQueryAllowedTables,
			DenyColumns:   cfg.DataQueryDenyColumns,
			MaxRows:       cfg.DataQueryMaxRows,
		},
	})
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init data query executor: %w", err)
	}
	s.dq = ex
	bizDB, err := openBusinessDB(cfg)
	if err != nil {
		s.Close()
		return nil, fmt.Errorf("init business db: %w", err)
	}
	s.bizDB = bizDB
	s.engine = s.buildRouter()
	return s, nil
}

// Handler returns the root HTTP handler (useful for tests).
func (s *Server) Handler() http.Handler { return s.engine }

// Close releases database handles.
func (s *Server) Close() {
	if s.dq != nil {
		_ = s.dq.Close()
	}
	if s.bizDB != nil {
		_ = s.bizDB.Close()
	}
	if s.db != nil {
		_ = s.db.Close()
	}
}

func openGatewayDB(cfg *config.Config, driver string) (*sql.DB, error) {
	switch driver {
	case "mysql":
		if strings.TrimSpace(cfg.DSN) == "" {
			return nil, errors.New("GATEWAY_DSN is required when GATEWAY_DB_DRIVER=mysql")
		}
		dsnCfg, err := mysql.ParseDSN(cfg.DSN)
		if err != nil {
			return nil, fmt.Errorf("parse GATEWAY_DSN: %w", err)
		}
		// Keep DATETIME scanning identical to SQLite (UTC string, no time.Time conversion).
		dsnCfg.ParseTime = false
		if dsnCfg.Params == nil {
			dsnCfg.Params = map[string]string{}
		}
		if _, ok := dsnCfg.Params["charset"]; !ok {
			dsnCfg.Params["charset"] = "utf8mb4"
		}
		if _, ok := dsnCfg.Params["loc"]; !ok {
			dsnCfg.Params["loc"] = "UTC"
		}
		db, err := sql.Open("mysql", dsnCfg.FormatDSN())
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(5)
		db.SetConnMaxLifetime(30 * time.Minute)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("mysql ping: %w", err)
		}
		return db, nil
	case "sqlite":
		if dir := filepath.Dir(cfg.DBPath); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create data dir: %w", err)
			}
		}
		db, err := sql.Open("sqlite", cfg.DBPath)
		if err != nil {
			return nil, err
		}
		// Single writer connection keeps SQLite free of SQLITE_BUSY under concurrent SSE turns.
		db.SetMaxOpenConns(1)
		for _, pragma := range []string{"PRAGMA journal_mode=WAL", "PRAGMA busy_timeout=5000"} {
			if _, err := db.Exec(pragma); err != nil {
				_ = db.Close()
				return nil, fmt.Errorf("sqlite pragma: %w", err)
			}
		}
		return db, nil
	default:
		return nil, fmt.Errorf("unsupported GATEWAY_DB_DRIVER: %s", driver)
	}
}

// openBusinessDB opens the business database (customers/tickets) used by the
// admin CRUD pages. Defaults to the same SQLite demo file as the data query
// executor; in MySQL deployments it points at webagent_demo.
func openBusinessDB(cfg *config.Config) (*sql.DB, error) {
	driver := strings.ToLower(strings.TrimSpace(cfg.BusinessDBDriver))
	if driver == "" {
		driver = "sqlite"
	}
	dsn := cfg.BusinessDBDSN
	switch driver {
	case "mysql":
		if strings.TrimSpace(dsn) == "" {
			return nil, errors.New("BIZ_DB_DSN is required when BIZ_DB_DRIVER=mysql")
		}
		dsnCfg, err := mysql.ParseDSN(dsn)
		if err != nil {
			return nil, fmt.Errorf("parse BIZ_DB_DSN: %w", err)
		}
		dsnCfg.ParseTime = false
		if dsnCfg.Params == nil {
			dsnCfg.Params = map[string]string{}
		}
		if _, ok := dsnCfg.Params["charset"]; !ok {
			dsnCfg.Params["charset"] = "utf8mb4"
		}
		db, err := sql.Open("mysql", dsnCfg.FormatDSN())
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(5)
		db.SetConnMaxLifetime(30 * time.Minute)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("business mysql ping: %w", err)
		}
		return db, nil
	case "sqlite":
		if strings.TrimSpace(dsn) == "" {
			dsn = "data/demo.db"
		}
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)
		for _, pragma := range []string{"PRAGMA journal_mode=WAL", "PRAGMA busy_timeout=5000"} {
			if _, err := db.Exec(pragma); err != nil {
				_ = db.Close()
				return nil, fmt.Errorf("business sqlite pragma: %w", err)
			}
		}
		return db, nil
	default:
		return nil, fmt.Errorf("unsupported BIZ_DB_DRIVER: %s", driver)
	}
}

func (s *Server) migrateAndSeed() error {
	schema := sqliteSchema
	if s.driver == "mysql" {
		schema = mysqlSchema
	}
	for _, stmt := range schema {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return s.seed()
}

func (s *Server) seed() error {
	now := nowStr()
	seeded := false

	var roleCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM roles`).Scan(&roleCount); err != nil {
		return err
	}
	if roleCount == 0 {
		seeded = true
		roles := []struct {
			id          int64
			code, name  string
			permissions []string
		}{
			{1, "admin", "管理员", []string{"*"}},
			{2, "operator", "运维观察员", []string{
				"dashboard:view", "biz:customer:view", "biz:ticket:view", "assistant:view",
				"conversations:view", "workflows:view", "kb:view", "tools:view",
				"models:view", "evals:view",
			}},
		}
		for _, r := range roles {
			perms, _ := json.Marshal(r.permissions)
			if _, err := s.db.Exec(`INSERT INTO roles(id,code,name,permissions) VALUES(?,?,?,?)`, r.id, r.code, r.name, string(perms)); err != nil {
				return err
			}
		}
	}

	var userCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		return err
	}
	if userCount == 0 {
		seeded = true
		users := []struct {
			username, password, realName string
			roleID, deptID               int64
		}{
			{"admin", "admin123", "平台管理员", 1, 1},
			{"operator", "operator123", "运维观察员", 2, 2},
		}
		for _, u := range users {
			hash, err := bcrypt.GenerateFromPassword([]byte(u.password), bcrypt.DefaultCost)
			if err != nil {
				return err
			}
			if _, err := s.db.Exec(
				`INSERT INTO users(username,password_hash,real_name,role_id,dept_id,status,created_at,updated_at) VALUES(?,?,?,?,?,1,?,?)`,
				u.username, string(hash), u.realName, u.roleID, u.deptID, now, now,
			); err != nil {
				return err
			}
		}
	}

	var deptCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM departments`).Scan(&deptCount); err != nil {
		return err
	}
	if deptCount == 0 {
		seeded = true
		type sd struct {
			id, parentID              int64
			name, code, leader, phone string
			sort                      int
		}
		depts := []sd{
			{1, 0, "总公司", "HQ", "平台管理员", "13800000001", 1},
			{2, 1, "技术运维部", "OPS", "运维负责人", "13800000002", 2},
			{3, 1, "巡检作业部", "INSPECT", "巡检负责人", "13800000003", 3},
			{4, 1, "客户服务部", "SERVICE", "客服负责人", "13800000004", 4},
		}
		for _, d := range depts {
			if _, err := s.db.Exec(
				`INSERT INTO departments(id,parent_id,name,code,leader,phone,sort,status,created_at,updated_at) VALUES(?,?,?,?,?,?,?,1,?,?)`,
				d.id, d.parentID, d.name, d.code, d.leader, d.phone, d.sort, now, now,
			); err != nil {
				return err
			}
		}
	}

	var dictCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM dict_types`).Scan(&dictCount); err != nil {
		return err
	}
	if dictCount == 0 {
		seeded = true
		type dictSeed struct {
			id         int64
			code, name string
			items      [][2]string
		}
		dicts := []dictSeed{
			{1, "ticket_status", "工单状态", [][2]string{{"待处理", "open"}, {"处理中", "processing"}, {"已解决", "resolved"}, {"已关闭", "closed"}}},
			{2, "ticket_priority", "工单优先级", [][2]string{{"低", "low"}, {"中", "medium"}, {"高", "high"}}},
			{3, "ticket_category", "工单分类", [][2]string{{"巡检", "巡检"}, {"维修", "维修"}, {"咨询", "咨询"}}},
			{4, "customer_region", "客户区域", [][2]string{{"华东", "华东"}, {"华北", "华北"}, {"华南", "华南"}, {"西南", "西南"}}},
		}
		for _, dt := range dicts {
			if _, err := s.db.Exec(
				`INSERT INTO dict_types(id,code,name,status,remark,created_at,updated_at) VALUES(?,?,?,1,'',?,?)`,
				dt.id, dt.code, dt.name, now, now,
			); err != nil {
				return err
			}
			for idx, pair := range dt.items {
				if _, err := s.db.Exec(
					`INSERT INTO dict_items(type_id,label,value,sort,status,remark,created_at,updated_at) VALUES(?,?,?,?,1,'',?,?)`,
					dt.id, pair[0], pair[1], idx+1, now, now,
				); err != nil {
					return err
				}
			}
		}
	}

	var menuCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM menus`).Scan(&menuCount); err != nil {
		return err
	}
	if menuCount == 0 {
		seeded = true
		type sm struct {
			id, parentID         int64
			name, title, path    string
			component, icon, typ string
			perm                 string
			sort                 int
		}
		menus := []sm{
			{1, 0, "dashboard", "概览", "/dashboard", "dashboard/index", "dashboard", "menu", "dashboard:view", 1},
			{2, 0, "customers", "客户管理", "/customers", "customers/index", "customer", "menu", "biz:customer:view", 2},
			{3, 0, "tickets", "工单管理", "/tickets", "tickets/index", "ticket", "menu", "biz:ticket:view", 3},
			{4, 0, "group-system", "系统管理", "/group/system", "", "setting", "dir", "", 4},
			{5, 4, "system-users", "用户管理", "/system/users", "system/users/index", "team", "menu", "system:user:view", 5},
			{6, 4, "system-roles", "角色权限", "/system/roles", "system/roles/index", "safety", "menu", "system:role:view", 6},
			{7, 4, "system-menus", "菜单管理", "/system/menus", "system/menus/index", "menu", "menu", "system:menu:view", 7},
			{8, 4, "system-departments", "部门管理", "/system/departments", "system/departments/index", "dept", "menu", "system:dept:view", 8},
			{9, 4, "system-dicts", "字典管理", "/system/dicts", "system/dicts/index", "dict", "menu", "system:dict:view", 9},
			{10, 4, "system-logs", "操作日志", "/system/logs", "system/logs/index", "log", "menu", "system:log:view", 10},
			{11, 0, "group-intelligence", "智能中心", "/group/intelligence", "", "robot", "dir", "", 11},
			{12, 11, "conversations", "会话与记录", "/conversations", "conversations/index", "history", "menu", "conversations:view", 12},
			{13, 11, "kb", "知识库", "/kb", "kb/index", "database", "menu", "kb:view", 13},
			{14, 11, "workflows", "工作流管理", "/workflows", "workflows/index", "flow", "menu", "workflows:view", 14},
			{15, 11, "tools", "工具与契约", "/tools", "tools/index", "tool", "menu", "tools:view", 15},
			{16, 11, "models", "模型与转发", "/models", "models/index", "api", "menu", "models:view", 16},
			{17, 11, "evals", "评测与追踪", "/evals", "evals/index", "experiment", "menu", "evals:view", 17},
			{18, 11, "assistant", "助手调试台", "/assistant", "assistant/index", "robot", "menu", "assistant:debug", 18},
		}
		for _, m := range menus {
			if _, err := s.db.Exec(
				`INSERT INTO menus(id,parent_id,name,title,path,component,icon,type,sort,permission_code,keep_alive,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,0,?)`,
				m.id, m.parentID, m.name, m.title, m.path, m.component, m.icon, m.typ, m.sort, m.perm, now,
			); err != nil {
				return err
			}
		}
	}

	if seeded {
		log.Printf("seeded demo accounts: admin / admin123 (管理员), operator / operator123 (运维观察员)")
	}
	return nil
}

func (s *Server) buildRouter() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), requestLogger(), corsMiddleware(s.cfg.CORSOrigins), s.operationLogger())

	r.GET("/api/healthz", s.healthz)

	api := r.Group("/api")
	api.POST("/auth/login", s.login)

	authed := api.Group("")
	authed.Use(s.authRequired())
	authed.POST("/auth/logout", s.logout)
	authed.GET("/auth/codes", s.codes)
	authed.GET("/user/info", s.userInfo)
	authed.GET("/menu/all", s.menuAll)
	authed.GET("/recommend/questions", s.recommendQuestions)
	authed.POST("/assistant/stream", s.requirePermission("assistant:view"), s.assistantStream)
	authed.POST("/asr", s.requirePermission("assistant:view"), s.asrRelay)

	authed.GET("/conversations", s.requirePermission("conversations:view"), s.listConversations)
	authed.GET("/conversations/:id/messages", s.requirePermission("conversations:view"), s.conversationMessages)
	authed.DELETE("/conversations/:id", s.requirePermission("conversations:delete"), s.deleteConversation)
	authed.POST("/conversations/batch-delete", s.requirePermission("conversations:delete"), s.batchDeleteConversations)
	authed.GET("/records", s.requirePermission("conversations:view"), s.listRecords)
	authed.GET("/audits", s.requirePermission("conversations:view"), s.listAudits)
	authed.GET("/dashboard/stats", s.dashboardStats)

	biz := authed.Group("/biz")
	biz.GET("/customers", s.requirePermission("biz:customer:view"), s.listCustomers)
	biz.POST("/customers", s.requirePermission("biz:customer:manage"), s.createCustomer)
	biz.PUT("/customers/:id", s.requirePermission("biz:customer:manage"), s.updateCustomer)
	biz.DELETE("/customers/:id", s.requirePermission("biz:customer:manage"), s.deleteCustomer)
	biz.GET("/tickets", s.requirePermission("biz:ticket:view"), s.listTickets)
	biz.POST("/tickets", s.requirePermission("biz:ticket:manage"), s.createTicket)
	biz.PUT("/tickets/:id", s.requirePermission("biz:ticket:manage"), s.updateTicket)
	biz.DELETE("/tickets/:id", s.requirePermission("biz:ticket:manage"), s.deleteTicket)

	sys := authed.Group("/system")
	sys.GET("/users", s.requirePermission("system:user:view"), s.listUsers)
	sys.POST("/users", s.requirePermission("system:user:manage"), s.createUser)
	sys.PUT("/users/:id", s.requirePermission("system:user:manage"), s.updateUser)
	sys.DELETE("/users/:id", s.requirePermission("system:user:manage"), s.deleteUser)
	sys.GET("/roles", s.requirePermission("system:role:view"), s.listRoles)
	sys.POST("/roles", s.requirePermission("system:role:manage"), s.createRole)
	sys.PUT("/roles/:id", s.requirePermission("system:role:manage"), s.updateRole)
	sys.DELETE("/roles/:id", s.requirePermission("system:role:manage"), s.deleteRole)
	sys.GET("/permissions", s.requirePermission("system:role:view"), s.listPermissionCatalog)
	sys.GET("/menus", s.requirePermission("system:menu:view"), s.listAllMenus)
	sys.POST("/menus", s.requirePermission("system:menu:manage"), s.createMenu)
	sys.PUT("/menus/:id", s.requirePermission("system:menu:manage"), s.updateMenu)
	sys.DELETE("/menus/:id", s.requirePermission("system:menu:manage"), s.deleteMenu)
	sys.GET("/departments", s.requirePermission("system:dept:view"), s.listDepartments)
	sys.POST("/departments", s.requirePermission("system:dept:manage"), s.createDepartment)
	sys.PUT("/departments/:id", s.requirePermission("system:dept:manage"), s.updateDepartment)
	sys.DELETE("/departments/:id", s.requirePermission("system:dept:manage"), s.deleteDepartment)
	sys.GET("/dicts", s.requirePermission("system:dict:view"), s.listDictTypes)
	sys.POST("/dicts", s.requirePermission("system:dict:manage"), s.createDictType)
	sys.PUT("/dicts/:id", s.requirePermission("system:dict:manage"), s.updateDictType)
	sys.DELETE("/dicts/:id", s.requirePermission("system:dict:manage"), s.deleteDictType)
	sys.GET("/dicts/:id/items", s.requirePermission("system:dict:view"), s.listDictItems)
	sys.POST("/dicts/:id/items", s.requirePermission("system:dict:manage"), s.createDictItem)
	sys.PUT("/dicts/:id/items/:itemId", s.requirePermission("system:dict:manage"), s.updateDictItem)
	sys.DELETE("/dicts/:id/items/:itemId", s.requirePermission("system:dict:manage"), s.deleteDictItem)
	sys.GET("/logs", s.requirePermission("system:log:view"), s.listOperationLogs)

	// Reverse proxy the control plane API so the SPA can stay single-origin.
	if s.cfg.ControlBaseURL != "" {
		if target, err := url.Parse(s.cfg.ControlBaseURL); err == nil {
			proxy := httputil.NewSingleHostReverseProxy(target)
			proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte(`{"detail":"control plane unavailable"}`))
			}
			r.Any("/admin-api/*path", s.authRequired(), func(c *gin.Context) {
				proxy.ServeHTTP(c.Writer, c.Request)
			})
		} else {
			log.Printf("invalid CONTROL_BASE_URL: %v", err)
		}
	}

	r.NoRoute(s.serveNoRoute)
	return r
}

func (s *Server) healthz(c *gin.Context) {
	mode := "demo"
	if s.cfg.LabBaseURL != "" {
		mode = "lab"
	}
	ok(c, gin.H{
		"status":         "ok",
		"service":        "webagent-gateway",
		"mode":           mode,
		"lab_configured": s.cfg.LabBaseURL != "",
		"time":           time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) serveNoRoute(c *gin.Context) {
	p := c.Request.URL.Path
	if strings.HasPrefix(p, "/api/") || p == "/api" || strings.HasPrefix(p, "/admin-api") {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "not found", "data": nil})
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "not found", "data": nil})
		return
	}
	dist := s.cfg.WebDistPath
	if dist == "" {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "web dist not configured", "data": nil})
		return
	}
	if st, err := os.Stat(dist); err != nil || !st.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "web dist not built yet", "data": nil})
		return
	}
	cleaned := filepath.Clean("/" + p)
	fp := filepath.Join(dist, filepath.FromSlash(strings.TrimPrefix(cleaned, "/")))
	absDist, _ := filepath.Abs(dist)
	absFp, _ := filepath.Abs(fp)
	if !strings.HasPrefix(absFp, absDist+string(os.PathSeparator)) && absFp != absDist {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "not found", "data": nil})
		return
	}
	if st, err := os.Stat(fp); err == nil && !st.IsDir() {
		c.File(fp)
		return
	}
	index := filepath.Join(absDist, "index.html")
	if _, err := os.Stat(index); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "web index.html not found", "data": nil})
		return
	}
	c.File(index)
}

func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Printf("%s %s -> %d (%s)", c.Request.Method, c.Request.URL.Path, c.Writer.Status(), time.Since(start).Round(time.Millisecond))
	}
}

func corsMiddleware(origins []string) gin.HandlerFunc {
	allowAll := false
	allowed := make(map[string]bool, len(origins))
	for _, o := range origins {
		if o == "*" {
			allowAll = true
		}
		allowed[o] = true
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && (allowAll || allowed[origin]) {
			if allowAll {
				c.Header("Access-Control-Allow-Origin", "*")
			} else {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
				c.Header("Access-Control-Allow-Credentials", "true")
			}
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, Accept-Language")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func nowStr() string {
	return time.Now().UTC().Format("2006-01-02 15:04:05")
}
