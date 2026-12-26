package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"webagent-console/gateway/internal/dataquery"
)

// ── Frontend Workflow KB Loader (used by Headless Executor, Approvals & MCP) ─

type kbParamDef struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Required    bool     `json:"required"`
	Enum        []string `json:"enum"`
	Format      string   `json:"format"`
}

type kbWorkflowStep struct {
	Type        string         `json:"type"`
	Params      map[string]any `json:"params"`
	Description string         `json:"description"`
}

type kbWorkflowSpec struct {
	ID             string                `json:"id"`
	Name           string                `json:"name"`
	Description    string                `json:"description"`
	Crud           string                `json:"crud"`
	Permission     string                `json:"permission"`
	Keywords       []string              `json:"keywords"`
	ParamsSchema   map[string]kbParamDef `json:"params_schema"`
	Steps          []kbWorkflowStep      `json:"steps"`
	Module         string                `json:"module"`
	ModuleTitle    string                `json:"moduleTitle"`
	RoutePath      string                `json:"routePath"`
	PagePermission string                `json:"pagePermission"`
}

func (s *Server) loadFrontendWorkflowCatalog() ([]kbWorkflowSpec, map[string]kbWorkflowSpec) {
	byID := make(map[string]kbWorkflowSpec)
	list := make([]kbWorkflowSpec, 0, 64)
	dir := strings.TrimSpace(s.cfg.FrontendKBDir)
	if dir == "" {
		return list, byID
	}
	modulesDir := filepath.Join(dir, "modules")
	entries, err := os.ReadDir(modulesDir)
	if err != nil {
		return list, byID
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, fname := range names {
		raw, err := os.ReadFile(filepath.Join(modulesDir, fname))
		if err != nil {
			continue
		}
		var doc struct {
			Module    string `json:"module"`
			RoutePath string `json:"routePath"`
			Metadata  struct {
				Title      string `json:"title"`
				Permission string `json:"permission"`
			} `json:"metadata"`
			Workflows []kbWorkflowSpec `json:"workflows"`
		}
		if json.Unmarshal(raw, &doc) != nil {
			continue
		}
		for _, wf := range doc.Workflows {
			if wf.ID == "" {
				continue
			}
			wf.Module = doc.Module
			wf.ModuleTitle = doc.Metadata.Title
			wf.RoutePath = doc.RoutePath
			wf.PagePermission = doc.Metadata.Permission
			if _, dup := byID[wf.ID]; !dup {
				byID[wf.ID] = wf
				list = append(list, wf)
			}
		}
	}
	return list, byID
}

func validateKBWorkflowParams(wf kbWorkflowSpec, rawParams map[string]any) (map[string]any, error) {
	out := make(map[string]any)
	if len(wf.ParamsSchema) == 0 {
		return out, nil
	}
	missing := make([]string, 0)
	for key, def := range wf.ParamsSchema {
		raw, exists := rawParams[key]
		if !exists || raw == nil || strings.TrimSpace(fmt.Sprint(raw)) == "" {
			if def.Required {
				missing = append(missing, key)
			}
			continue
		}
		switch def.Type {
		case "number":
			n, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(raw)), 64)
			if err != nil {
				return nil, fmt.Errorf("参数 %s 必须为数字", key)
			}
			out[key] = n
		case "boolean":
			txt := strings.ToLower(strings.TrimSpace(fmt.Sprint(raw)))
			out[key] = txt == "true" || txt == "1" || txt == "是"
		default:
			val := strings.TrimSpace(fmt.Sprint(raw))
			if len(def.Enum) > 0 {
				matched := false
				for _, item := range def.Enum {
					if item == val {
						matched = true
						break
					}
				}
				if !matched {
					return nil, fmt.Errorf("参数 %s 不在允许枚举内（%s）", key, strings.Join(def.Enum, " / "))
				}
			}
			if def.Format == "date" {
				if _, err := time.Parse("2006-01-02", val); err != nil {
					return nil, fmt.Errorf("参数 %s 必须为 YYYY-MM-DD 日期", key)
				}
			}
			out[key] = val
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("缺少必填参数：%s", strings.Join(missing, "、"))
	}
	return out, nil
}

func paramStr(p map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := p[k]; ok && v != nil {
			s := strings.TrimSpace(fmt.Sprint(v))
			if s != "" {
				return s
			}
		}
	}
	return ""
}

func paramFloat(p map[string]any, key string) float64 {
	if v, ok := p[key]; ok && v != nil {
		switch val := v.(type) {
		case float64:
			return val
		case int:
			return float64(val)
		case int64:
			return float64(val)
		default:
			f, _ := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(val)), 64)
			return f
		}
	}
	return 0
}

// ── Headless Server-Side Workflow Executor ──────────────────────────────────

type headlessResult struct {
	WorkflowID string `json:"workflowId"`
	Name       string `json:"name"`
	Crud       string `json:"crud"`
	Module     string `json:"module"`
	Message    string `json:"message"`
	Data       any    `json:"data,omitempty"`
}

func (s *Server) resolveCustomerIDByName(name string) (int64, error) {
	var id int64
	err := s.bizDB.QueryRow(`SELECT id FROM demo_customers WHERE name = ? ORDER BY id ASC LIMIT 1`, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	err = s.bizDB.QueryRow(`SELECT id FROM demo_customers WHERE name LIKE ? ORDER BY id ASC LIMIT 1`, "%"+name+"%").Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("未找到客户「%s」", name)
	}
	return id, nil
}

func normalizeTicketStatusInput(raw string) string {
	m := map[string]string{"待处理": "open", "处理中": "processing", "已解决": "resolved", "已关闭": "closed"}
	if v, ok := m[raw]; ok {
		return v
	}
	return raw
}

func normalizeTicketPriorityInput(raw string) string {
	m := map[string]string{"低": "low", "中": "medium", "高": "high"}
	if v, ok := m[raw]; ok {
		return v
	}
	return raw
}

func normalizeOrderStatusInput(raw string) string {
	m := map[string]string{"待付款": "pending", "已付款": "paid", "交付中": "delivering", "已完成": "completed", "已取消": "cancelled"}
	if v, ok := m[raw]; ok {
		return v
	}
	return raw
}

// executeHeadlessWorkflow checks RBAC permissions, validates params against the
// KB workflow schema, and executes the semantic backend operation without a browser.
func (s *Server) executeHeadlessWorkflow(ctx context.Context, actorUserID, actorRoleID int64, workflowID string, rawParams map[string]any) (*headlessResult, int, error) {
	_, catalog := s.loadFrontendWorkflowCatalog()
	wf, found := catalog[strings.TrimSpace(workflowID)]
	if !found {
		return nil, http.StatusNotFound, fmt.Errorf("未注册的工作流：%s", workflowID)
	}
	perms, err := s.rolePermissions(actorRoleID)
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New("查询角色权限失败")
	}
	if wf.PagePermission != "" && !hasPermission(perms, wf.PagePermission) {
		return nil, http.StatusForbidden, fmt.Errorf("当前账号缺少模块访问权限（%s）", wf.PagePermission)
	}
	if wf.Crud != "query" {
		if wf.Permission == "" || !hasPermission(perms, wf.Permission) {
			return nil, http.StatusForbidden, fmt.Errorf("当前账号缺少操作权限（%s）", wf.Permission)
		}
	}
	params, verr := validateKBWorkflowParams(wf, rawParams)
	if verr != nil {
		return nil, http.StatusUnprocessableEntity, verr
	}

	res := &headlessResult{
		WorkflowID: wf.ID,
		Name:       wf.Name,
		Crud:       wf.Crud,
		Module:     wf.Module,
	}

	switch wf.ID {
	// ── Customers ──
	case "customers__query", "open_customers", "customers__reset":
		kw := paramStr(params, "keyword")
		region := paramStr(params, "region")
		where, args := "1=1", []any{}
		if kw != "" {
			where += " AND (c.name LIKE ? OR COALESCE(c.contact_phone,'') LIKE ?)"
			args = append(args, "%"+kw+"%", "%"+kw+"%")
		}
		if region != "" {
			where += " AND c.region = ?"
			args = append(args, region)
		}
		rows, err := s.bizDB.QueryContext(ctx,
			`SELECT c.id, c.name, c.region,
				(SELECT COUNT(*) FROM demo_tickets t WHERE t.customer_id = c.id)
			 FROM demo_customers c WHERE `+where+` ORDER BY c.id ASC LIMIT 20`, args...)
		if err != nil {
			return nil, http.StatusInternalServerError, errors.New("查询客户失败")
		}
		defer rows.Close()
		items := make([]gin.H, 0)
		for rows.Next() {
			var id int64
			var name, reg string
			var tc int
			if rows.Scan(&id, &name, &reg, &tc) == nil {
				items = append(items, gin.H{"id": id, "name": name, "region": reg, "ticketCount": tc})
			}
		}
		res.Message = fmt.Sprintf("查询到 %d 家客户", len(items))
		res.Data = gin.H{"items": items, "routePath": wf.RoutePath}
		return res, http.StatusOK, nil

	case "customers__create":
		in := customerInput{
			Name:         paramStr(params, "name"),
			Region:       paramStr(params, "region"),
			ContactPhone: paramStr(params, "contact_phone"),
		}
		if in.Region == "" {
			in.Region = "华东"
		}
		if err := in.normalize(); err != nil {
			return nil, http.StatusUnprocessableEntity, err
		}
		ins, err := s.bizDB.ExecContext(ctx, `INSERT INTO demo_customers(name,region,contact_phone) VALUES(?,?,?)`, in.Name, in.Region, in.ContactPhone)
		if err != nil {
			return nil, http.StatusInternalServerError, errors.New("创建客户失败")
		}
		id, _ := ins.LastInsertId()
		res.Message = fmt.Sprintf("已新建客户「%s」（ID=%d）", in.Name, id)
		res.Data = gin.H{"id": id, "name": in.Name, "region": in.Region}
		return res, http.StatusOK, nil

	case "customers__update":
		targetName := paramStr(params, "customer_name", "name")
		cid, err := s.resolveCustomerIDByName(targetName)
		if err != nil {
			return nil, http.StatusNotFound, err
		}
		var name, region, phone string
		_ = s.bizDB.QueryRowContext(ctx, `SELECT name, region, COALESCE(contact_phone,'') FROM demo_customers WHERE id = ?`, cid).Scan(&name, &region, &phone)
		if r := paramStr(params, "region"); r != "" {
			region = r
		}
		if p := paramStr(params, "contact_phone"); p != "" {
			phone = p
		}
		if _, err := s.bizDB.ExecContext(ctx, `UPDATE demo_customers SET region=?, contact_phone=? WHERE id=?`, region, phone, cid); err != nil {
			return nil, http.StatusInternalServerError, errors.New("更新客户失败")
		}
		res.Message = fmt.Sprintf("已更新客户「%s」", name)
		res.Data = gin.H{"id": cid, "name": name, "region": region}
		return res, http.StatusOK, nil

	case "customers__delete":
		targetName := paramStr(params, "customer_name", "name")
		cid, err := s.resolveCustomerIDByName(targetName)
		if err != nil {
			return nil, http.StatusNotFound, err
		}
		var tcnt, ocnt int
		_ = s.bizDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM demo_tickets WHERE customer_id = ?`, cid).Scan(&tcnt)
		_ = s.bizDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM demo_orders WHERE customer_id = ?`, cid).Scan(&ocnt)
		if tcnt > 0 || ocnt > 0 {
			return nil, http.StatusUnprocessableEntity, fmt.Errorf("客户「%s」仍有关联工单或订单，无法删除", targetName)
		}
		if _, err := s.bizDB.ExecContext(ctx, `DELETE FROM demo_customers WHERE id = ?`, cid); err != nil {
			return nil, http.StatusInternalServerError, errors.New("删除客户失败")
		}
		res.Message = fmt.Sprintf("已删除客户「%s」", targetName)
		res.Data = gin.H{"deleted": 1, "id": cid}
		return res, http.StatusOK, nil

	// ── Tickets ──
	case "tickets__query", "open_tickets", "tickets__reset":
		kw := paramStr(params, "keyword")
		status := normalizeTicketStatusInput(paramStr(params, "status"))
		cat := paramStr(params, "category")
		prio := normalizeTicketPriorityInput(paramStr(params, "priority"))
		where, args := "1=1", []any{}
		if kw != "" {
			where += " AND (t.title LIKE ? OR COALESCE(c.name,'') LIKE ?)"
			args = append(args, "%"+kw+"%", "%"+kw+"%")
		}
		if status != "" {
			where += " AND t.status = ?"
			args = append(args, status)
		}
		if cat != "" {
			where += " AND t.category = ?"
			args = append(args, cat)
		}
		if prio != "" {
			where += " AND t.priority = ?"
			args = append(args, prio)
		}
		rows, err := s.bizDB.QueryContext(ctx,
			`SELECT t.id, t.title, COALESCE(c.name,''), t.category, t.status, t.priority, t.amount, t.created_date
			 FROM demo_tickets t LEFT JOIN demo_customers c ON c.id = t.customer_id
			 WHERE `+where+` ORDER BY t.id DESC LIMIT 20`, args...)
		if err != nil {
			return nil, http.StatusInternalServerError, errors.New("查询工单失败")
		}
		defer rows.Close()
		items := make([]gin.H, 0)
		for rows.Next() {
			var id int64
			var title, cname, category, st, pr, cdate string
			var amt float64
			if rows.Scan(&id, &title, &cname, &category, &st, &pr, &amt, &cdate) == nil {
				items = append(items, gin.H{"id": id, "title": title, "customerName": cname, "category": category, "status": st, "priority": pr, "amount": amt, "createdDate": cdate})
			}
		}
		res.Message = fmt.Sprintf("查询到 %d 条工单", len(items))
		res.Data = gin.H{"items": items, "routePath": wf.RoutePath}
		return res, http.StatusOK, nil

	case "tickets__create":
		cname := paramStr(params, "customer_name")
		cid, err := s.resolveCustomerIDByName(cname)
		if err != nil {
			return nil, http.StatusUnprocessableEntity, err
		}
		in := ticketInput{
			CustomerID:  cid,
			Title:       paramStr(params, "title"),
			Category:    paramStr(params, "category"),
			Status:      normalizeTicketStatusInput(paramStr(params, "status")),
			Priority:    normalizeTicketPriorityInput(paramStr(params, "priority")),
			Amount:      paramFloat(params, "amount"),
			CreatedDate: paramStr(params, "created_date"),
		}
		if in.Category == "" {
			in.Category = "巡检"
		}
		if in.Status == "" {
			in.Status = "open"
		}
		if in.Priority == "" {
			in.Priority = "medium"
		}
		if gerr := s.validateTicketRefs(&in); gerr != nil {
			return nil, http.StatusUnprocessableEntity, errors.New(gerr.Message)
		}
		ins, err := s.bizDB.ExecContext(ctx,
			`INSERT INTO demo_tickets(customer_id,title,category,status,priority,amount,contact_phone,created_date) VALUES(?,?,?,?,?,?,?,?)`,
			in.CustomerID, in.Title, in.Category, in.Status, in.Priority, in.Amount, in.ContactPhone, in.CreatedDate)
		if err != nil {
			return nil, http.StatusInternalServerError, errors.New("创建工单失败")
		}
		id, _ := ins.LastInsertId()
		res.Message = fmt.Sprintf("已新建工单「%s」（ID=%d）", in.Title, id)
		res.Data = gin.H{"id": id, "title": in.Title, "status": in.Status}
		return res, http.StatusOK, nil

	case "tickets__update_status":
		title := paramStr(params, "title")
		nextStatus := normalizeTicketStatusInput(paramStr(params, "status"))
		if !ticketStatusSet[nextStatus] {
			return nil, http.StatusUnprocessableEntity, errors.New("工单状态非法")
		}
		var tid int64
		var realTitle string
		if err := s.bizDB.QueryRowContext(ctx, `SELECT id, title FROM demo_tickets WHERE title = ? OR title LIKE ? ORDER BY id DESC LIMIT 1`, title, "%"+title+"%").Scan(&tid, &realTitle); err != nil {
			return nil, http.StatusNotFound, fmt.Errorf("未找到工单「%s」", title)
		}
		if _, err := s.bizDB.ExecContext(ctx, `UPDATE demo_tickets SET status = ? WHERE id = ?`, nextStatus, tid); err != nil {
			return nil, http.StatusInternalServerError, errors.New("更新工单状态失败")
		}
		res.Message = fmt.Sprintf("已将工单「%s」状态更新为 %s", realTitle, nextStatus)
		res.Data = gin.H{"id": tid, "title": realTitle, "status": nextStatus}
		return res, http.StatusOK, nil

	case "tickets__delete":
		title := paramStr(params, "title")
		var tid int64
		var realTitle string
		if err := s.bizDB.QueryRowContext(ctx, `SELECT id, title FROM demo_tickets WHERE title = ? OR title LIKE ? ORDER BY id DESC LIMIT 1`, title, "%"+title+"%").Scan(&tid, &realTitle); err != nil {
			return nil, http.StatusNotFound, fmt.Errorf("未找到工单「%s」", title)
		}
		if _, err := s.bizDB.ExecContext(ctx, `DELETE FROM demo_tickets WHERE id = ?`, tid); err != nil {
			return nil, http.StatusInternalServerError, errors.New("删除工单失败")
		}
		res.Message = fmt.Sprintf("已删除工单「%s」", realTitle)
		res.Data = gin.H{"deleted": 1, "id": tid}
		return res, http.StatusOK, nil

	// ── Orders ──
	case "orders__query", "open_orders", "orders__reset":
		kw := paramStr(params, "keyword")
		status := normalizeOrderStatusInput(paramStr(params, "status"))
		ptype := paramStr(params, "product_type")
		where, args := "1=1", []any{}
		if kw != "" {
			where += " AND (o.order_no LIKE ? OR o.title LIKE ? OR COALESCE(c.name,'') LIKE ? OR o.owner_name LIKE ?)"
			args = append(args, "%"+kw+"%", "%"+kw+"%", "%"+kw+"%", "%"+kw+"%")
		}
		if status != "" {
			where += " AND o.status = ?"
			args = append(args, status)
		}
		if ptype != "" {
			where += " AND o.product_type = ?"
			args = append(args, ptype)
		}
		rows, err := s.bizDB.QueryContext(ctx,
			`SELECT o.id, o.order_no, o.title, COALESCE(c.name,''), o.product_type, o.status, o.amount, o.owner_name, o.signed_date
			 FROM demo_orders o LEFT JOIN demo_customers c ON c.id = o.customer_id
			 WHERE `+where+` ORDER BY o.id DESC LIMIT 20`, args...)
		if err != nil {
			return nil, http.StatusInternalServerError, errors.New("查询合同订单失败")
		}
		defer rows.Close()
		items := make([]gin.H, 0)
		for rows.Next() {
			var id int64
			var no, title, cname, pt, st, owner, sdate string
			var amt float64
			if rows.Scan(&id, &no, &title, &cname, &pt, &st, &amt, &owner, &sdate) == nil {
				items = append(items, gin.H{"id": id, "orderNo": no, "title": title, "customerName": cname, "productType": pt, "status": st, "amount": amt, "ownerName": owner, "signedDate": sdate})
			}
		}
		res.Message = fmt.Sprintf("查询到 %d 笔合同订单", len(items))
		res.Data = gin.H{"items": items, "routePath": wf.RoutePath}
		return res, http.StatusOK, nil

	case "orders__create":
		cname := paramStr(params, "customer_name")
		cid, err := s.resolveCustomerIDByName(cname)
		if err != nil {
			return nil, http.StatusUnprocessableEntity, err
		}
		in := orderInput{
			CustomerID:  cid,
			Title:       paramStr(params, "title"),
			ProductType: paramStr(params, "product_type"),
			Status:      normalizeOrderStatusInput(paramStr(params, "status")),
			Amount:      paramFloat(params, "amount"),
			OwnerName:   paramStr(params, "owner_name"),
			SignedDate:  paramStr(params, "signed_date"),
		}
		if err := in.normalize(); err != nil {
			return nil, http.StatusUnprocessableEntity, err
		}
		in.OrderNo = s.nextOrderNo(in.SignedDate)
		ins, err := s.bizDB.ExecContext(ctx,
			`INSERT INTO demo_orders(order_no,customer_id,title,product_type,status,amount,owner_name,contact_phone,signed_date) VALUES(?,?,?,?,?,?,?,?,?)`,
			in.OrderNo, in.CustomerID, in.Title, in.ProductType, in.Status, in.Amount, in.OwnerName, in.ContactPhone, in.SignedDate)
		if err != nil {
			return nil, http.StatusInternalServerError, errors.New("创建合同订单失败")
		}
		id, _ := ins.LastInsertId()
		res.Message = fmt.Sprintf("已新建合同订单「%s」（编号 %s）", in.Title, in.OrderNo)
		res.Data = gin.H{"id": id, "orderNo": in.OrderNo, "title": in.Title}
		return res, http.StatusOK, nil

	case "orders__update_status":
		target := paramStr(params, "title", "order_no")
		nextStatus := normalizeOrderStatusInput(paramStr(params, "status"))
		if !orderStatusSet[nextStatus] {
			return nil, http.StatusUnprocessableEntity, errors.New("订单状态非法")
		}
		var oid int64
		var realTitle, orderNo string
		if err := s.bizDB.QueryRowContext(ctx,
			`SELECT id, order_no, title FROM demo_orders WHERE order_no = ? OR title = ? OR title LIKE ? ORDER BY id DESC LIMIT 1`,
			target, target, "%"+target+"%",
		).Scan(&oid, &orderNo, &realTitle); err != nil {
			return nil, http.StatusNotFound, fmt.Errorf("未找到合同订单「%s」", target)
		}
		if _, err := s.bizDB.ExecContext(ctx, `UPDATE demo_orders SET status = ? WHERE id = ?`, nextStatus, oid); err != nil {
			return nil, http.StatusInternalServerError, errors.New("更新订单状态失败")
		}
		res.Message = fmt.Sprintf("已将合同订单「%s」（%s）状态更新为 %s", realTitle, orderNo, nextStatus)
		res.Data = gin.H{"id": oid, "orderNo": orderNo, "status": nextStatus}
		return res, http.StatusOK, nil

	case "orders__delete":
		target := paramStr(params, "title", "order_no")
		var oid int64
		var realTitle string
		if err := s.bizDB.QueryRowContext(ctx,
			`SELECT id, title FROM demo_orders WHERE order_no = ? OR title = ? OR title LIKE ? ORDER BY id DESC LIMIT 1`,
			target, target, "%"+target+"%",
		).Scan(&oid, &realTitle); err != nil {
			return nil, http.StatusNotFound, fmt.Errorf("未找到合同订单「%s」", target)
		}
		if _, err := s.bizDB.ExecContext(ctx, `DELETE FROM demo_orders WHERE id = ?`, oid); err != nil {
			return nil, http.StatusInternalServerError, errors.New("删除合同订单失败")
		}
		res.Message = fmt.Sprintf("已删除合同订单「%s」", realTitle)
		res.Data = gin.H{"deleted": 1, "id": oid}
		return res, http.StatusOK, nil

	// ── System Notices ──
	case "system_notices__query", "open_system_notices":
		kw := paramStr(params, "keyword")
		cat := paramStr(params, "category")
		where, args := "1=1", []any{}
		if kw != "" {
			where += " AND (title LIKE ? OR content LIKE ?)"
			args = append(args, "%"+kw+"%", "%"+kw+"%")
		}
		if cat != "" {
			where += " AND category = ?"
			args = append(args, cat)
		}
		rows, err := s.db.QueryContext(ctx, `SELECT id, title, category, level, status, created_at FROM system_notices WHERE `+where+` ORDER BY pinned DESC, id DESC LIMIT 20`, args...)
		if err != nil {
			return nil, http.StatusInternalServerError, errors.New("查询通知公告失败")
		}
		defer rows.Close()
		items := make([]gin.H, 0)
		for rows.Next() {
			var id int64
			var title, c, lvl, st, catTime string
			if rows.Scan(&id, &title, &c, &lvl, &st, &catTime) == nil {
				items = append(items, gin.H{"id": id, "title": title, "category": c, "level": lvl, "status": st, "createdAt": catTime})
			}
		}
		res.Message = fmt.Sprintf("查询到 %d 条通知公告", len(items))
		res.Data = gin.H{"items": items, "routePath": wf.RoutePath}
		return res, http.StatusOK, nil

	case "system_notices__create":
		in := noticeInput{
			Title:    paramStr(params, "title"),
			Category: paramStr(params, "category"),
			Level:    paramStr(params, "level"),
			Content:  paramStr(params, "content"),
			Status:   "published",
		}
		if in.Content == "" {
			in.Content = in.Title
		}
		if err := in.normalize(); err != nil {
			return nil, http.StatusUnprocessableEntity, err
		}
		now := nowStr()
		ins, err := s.db.ExecContext(ctx,
			`INSERT INTO system_notices(title,category,level,content,pinned,status,publisher,created_at,updated_at) VALUES(?,?,?,?,0,?,?,?,?)`,
			in.Title, in.Category, in.Level, in.Content, in.Status, s.usernameByID(actorUserID), now, now)
		if err != nil {
			return nil, http.StatusInternalServerError, errors.New("发布通知公告失败")
		}
		id, _ := ins.LastInsertId()
		res.Message = fmt.Sprintf("已发布通知公告「%s」", in.Title)
		res.Data = gin.H{"id": id, "title": in.Title}
		return res, http.StatusOK, nil

	case "system_notices__delete":
		title := paramStr(params, "title")
		var nid int64
		var realTitle string
		if err := s.db.QueryRowContext(ctx, `SELECT id, title FROM system_notices WHERE title = ? OR title LIKE ? ORDER BY id DESC LIMIT 1`, title, "%"+title+"%").Scan(&nid, &realTitle); err != nil {
			return nil, http.StatusNotFound, fmt.Errorf("未找到公告「%s」", title)
		}
		_, _ = s.db.ExecContext(ctx, `DELETE FROM system_notices WHERE id = ?`, nid)
		res.Message = fmt.Sprintf("已删除公告「%s」", realTitle)
		res.Data = gin.H{"deleted": 1, "id": nid}
		return res, http.StatusOK, nil

	// ── System Settings ──
	case "system_settings__query", "open_system_settings":
		kw := paramStr(params, "keyword")
		grp := paramStr(params, "group_name")
		where, args := "1=1", []any{}
		if kw != "" {
			where += " AND (param_key LIKE ? OR param_name LIKE ?)"
			args = append(args, "%"+kw+"%", "%"+kw+"%")
		}
		if grp != "" {
			where += " AND group_name = ?"
			args = append(args, grp)
		}
		rows, err := s.db.QueryContext(ctx, `SELECT param_key, param_name, param_value, group_name FROM system_settings WHERE `+where+` ORDER BY id ASC`, args...)
		if err != nil {
			return nil, http.StatusInternalServerError, errors.New("查询系统参数失败")
		}
		defer rows.Close()
		items := make([]gin.H, 0)
		for rows.Next() {
			var k, n, v, g string
			if rows.Scan(&k, &n, &v, &g) == nil {
				items = append(items, gin.H{"paramKey": k, "paramName": n, "paramValue": v, "groupName": g})
			}
		}
		res.Message = fmt.Sprintf("查询到 %d 项系统参数", len(items))
		res.Data = gin.H{"items": items, "routePath": wf.RoutePath}
		return res, http.StatusOK, nil

	case "system_settings__update":
		targetKey := paramStr(params, "param_key")
		rawVal := paramStr(params, "param_value")
		var sid int64
		var vtype, pname string
		if err := s.db.QueryRowContext(ctx, `SELECT id, param_name, value_type FROM system_settings WHERE param_key = ?`, targetKey).Scan(&sid, &pname, &vtype); err != nil {
			return nil, http.StatusNotFound, fmt.Errorf("未找到系统参数：%s", targetKey)
		}
		normVal, err := validateSettingValue(vtype, rawVal)
		if err != nil {
			return nil, http.StatusUnprocessableEntity, err
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE system_settings SET param_value=?, updated_at=? WHERE id=?`, normVal, nowStr(), sid); err != nil {
			return nil, http.StatusInternalServerError, errors.New("更新系统参数失败")
		}
		res.Message = fmt.Sprintf("已更新参数「%s」（%s = %s）", pname, targetKey, normVal)
		res.Data = gin.H{"id": sid, "paramKey": targetKey, "paramValue": normVal}
		return res, http.StatusOK, nil

	// ── System Users / Departments (Headless support for MCP & Approvals) ──
	case "system_users__create":
		uname := paramStr(params, "username")
		rname := paramStr(params, "real_name")
		roleRef := paramStr(params, "role")
		deptRef := paramStr(params, "dept")
		var roleID int64 = 2
		if roleRef != "" {
			_ = s.db.QueryRowContext(ctx, `SELECT id FROM roles WHERE code = ? OR name = ? LIMIT 1`, roleRef, roleRef).Scan(&roleID)
		}
		var deptID int64 = 1
		if deptRef != "" {
			_ = s.db.QueryRowContext(ctx, `SELECT id FROM departments WHERE code = ? OR name = ? LIMIT 1`, deptRef, deptRef).Scan(&deptID)
		}
		hash, _ := bcrypt.GenerateFromPassword([]byte("ChangeMe123"), bcrypt.DefaultCost)
		now := nowStr()
		ins, err := s.db.ExecContext(ctx,
			`INSERT INTO users(username,password_hash,real_name,role_id,dept_id,status,created_at,updated_at) VALUES(?,?,?,?,?,1,?,?)`,
			uname, string(hash), rname, roleID, deptID, now, now)
		if err != nil {
			return nil, http.StatusConflict, errors.New("创建用户失败（用户名可能已存在）")
		}
		uid, _ := ins.LastInsertId()
		res.Message = fmt.Sprintf("已创建用户「%s」（初始密码 ChangeMe123）", uname)
		res.Data = gin.H{"id": uid, "username": uname}
		return res, http.StatusOK, nil

	case "system_departments__create":
		dname := paramStr(params, "name")
		dcode := paramStr(params, "code")
		leader := paramStr(params, "leader")
		now := nowStr()
		ins, err := s.db.ExecContext(ctx,
			`INSERT INTO departments(parent_id,name,code,leader,phone,sort,status,created_at,updated_at) VALUES(1,?,?,?,'',10,1,?,?)`,
			dname, dcode, leader, now, now)
		if err != nil {
			return nil, http.StatusConflict, errors.New("创建部门失败（部门编码可能已存在）")
		}
		did, _ := ins.LastInsertId()
		res.Message = fmt.Sprintf("已创建部门「%s」（%s）", dname, dcode)
		res.Data = gin.H{"id": did, "name": dname, "code": dcode}
		return res, http.StatusOK, nil

	// ── Approvals Query / Review ──
	case "approvals__query", "open_approvals":
		stFilter := paramStr(params, "status")
		where, args := "1=1", []any{}
		if stFilter != "" {
			where += " AND status = ?"
			args = append(args, stFilter)
		}
		rows, err := s.db.QueryContext(ctx, `SELECT id, title, workflow_id, risk_level, requester_name, status, created_at FROM approval_requests WHERE `+where+` ORDER BY id DESC LIMIT 20`, args...)
		if err != nil {
			return nil, http.StatusInternalServerError, errors.New("查询审批单失败")
		}
		defer rows.Close()
		items := make([]gin.H, 0)
		for rows.Next() {
			var id int64
			var t, wid, risk, reqName, st, cat string
			if rows.Scan(&id, &t, &wid, &risk, &reqName, &st, &cat) == nil {
				items = append(items, gin.H{"id": id, "title": t, "workflowId": wid, "riskLevel": risk, "requesterName": reqName, "status": st, "createdAt": cat})
			}
		}
		res.Message = fmt.Sprintf("查询到 %d 条审批申请", len(items))
		res.Data = gin.H{"items": items, "routePath": wf.RoutePath}
		return res, http.StatusOK, nil

	default:
		if wf.Crud == "query" {
			res.Message = fmt.Sprintf("已定位页面工作流「%s」（路由：%s）", wf.Name, wf.RoutePath)
			res.Data = gin.H{"routePath": wf.RoutePath, "module": wf.Module, "moduleTitle": wf.ModuleTitle, "params": params}
			return res, http.StatusOK, nil
		}
		return nil, http.StatusNotImplemented, fmt.Errorf("工作流 %s 需在浏览器页面内交互执行，或提交审批单处理", wf.ID)
	}
}

func (s *Server) usernameByID(userID int64) string {
	var uname string
	_ = s.db.QueryRow(`SELECT username FROM users WHERE id = ?`, userID).Scan(&uname)
	if uname == "" {
		return "system"
	}
	return uname
}

type workflowExecHTTPRequest struct {
	WorkflowID string         `json:"workflowId"`
	Params     map[string]any `json:"params"`
	Mode       string         `json:"mode"` // direct (default) | approval
	Reason     string         `json:"reason"`
}

func (s *Server) executeWorkflowAPI(c *gin.Context) {
	var req workflowExecHTTPRequest
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	req.WorkflowID = strings.TrimSpace(req.WorkflowID)
	if req.WorkflowID == "" {
		fail(c, http.StatusUnprocessableEntity, "workflowId 不能为空")
		return
	}
	_, catalog := s.loadFrontendWorkflowCatalog()
	wf, found := catalog[req.WorkflowID]
	if !found {
		fail(c, http.StatusNotFound, "未注册的工作流："+req.WorkflowID)
		return
	}
	// If caller explicitly requests approval mode, or delete policy mandates approval, enqueue approval ticket!
	requireDeleteApproval := wf.Crud == "delete" && s.getSettingBool("assistant.require_approval_on_delete", false)
	if strings.ToLower(strings.TrimSpace(req.Mode)) == "approval" || requireDeleteApproval {
		ticket, err := s.enqueueApproval(
			currentUserID(c),
			currentUsername(c),
			"assistant",
			wf,
			req.Params,
			strings.TrimSpace(req.Reason),
		)
		if err != nil {
			fail(c, http.StatusUnprocessableEntity, err.Error())
			return
		}
		ok(c, gin.H{"queuedApproval": true, "approval": ticket})
		return
	}

	res, status, err := s.executeHeadlessWorkflow(c.Request.Context(), currentUserID(c), currentRoleID(c), req.WorkflowID, req.Params)
	if err != nil {
		fail(c, status, err.Error())
		return
	}
	ok(c, res)
}

// ── Approval Center ─────────────────────────────────────────────────────────

type approvalItem struct {
	ID            int64          `json:"id"`
	Title         string         `json:"title"`
	Source        string         `json:"source"`
	WorkflowID    string         `json:"workflowId"`
	Module        string         `json:"module"`
	ActionType    string         `json:"actionType"`
	RiskLevel     string         `json:"riskLevel"`
	Payload       map[string]any `json:"payload"`
	Reason        string         `json:"reason"`
	RequesterID   int64          `json:"requesterId"`
	RequesterName string         `json:"requesterName"`
	Status        string         `json:"status"`
	ReviewerID    int64          `json:"reviewerId"`
	ReviewerName  string         `json:"reviewerName"`
	ReviewComment string         `json:"reviewComment"`
	ExecResult    string         `json:"execResult"`
	CreatedAt     string         `json:"createdAt"`
	ReviewedAt    string         `json:"reviewedAt"`
}

func inferRiskLevel(crud string) string {
	switch crud {
	case "delete":
		return "high"
	case "update":
		return "medium"
	default:
		return "low"
	}
}

func (s *Server) enqueueApproval(userID int64, username, source string, wf kbWorkflowSpec, params map[string]any, reason string) (approvalItem, error) {
	normalized, err := validateKBWorkflowParams(wf, params)
	if err != nil {
		return approvalItem{}, err
	}
	payloadBytes, _ := json.Marshal(normalized)
	risk := inferRiskLevel(wf.Crud)
	title := fmt.Sprintf("%s · %s", wf.ModuleTitle, wf.Name)
	if source == "" {
		source = "assistant"
	}
	if username == "" {
		username = s.usernameByID(userID)
	}
	now := nowStr()
	res, err := s.db.Exec(
		`INSERT INTO approval_requests(title,source,workflow_id,module,action_type,risk_level,payload_json,reason,requester_id,requester_name,status,created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,'pending',?)`,
		title, source, wf.ID, wf.Module, wf.Crud, risk, string(payloadBytes), truncateRunes(reason, 300), userID, username, now,
	)
	if err != nil {
		return approvalItem{}, errors.New("创建审批单失败")
	}
	id, _ := res.LastInsertId()
	return approvalItem{
		ID:            id,
		Title:         title,
		Source:        source,
		WorkflowID:    wf.ID,
		Module:        wf.Module,
		ActionType:    wf.Crud,
		RiskLevel:     risk,
		Payload:       normalized,
		Reason:        reason,
		RequesterID:   userID,
		RequesterName: username,
		Status:        "pending",
		CreatedAt:     now,
	}, nil
}

type createApprovalRequest struct {
	Title      string         `json:"title"`
	Source     string         `json:"source"`
	WorkflowID string         `json:"workflowId"`
	Module     string         `json:"module"`
	ActionType string         `json:"actionType"`
	RiskLevel  string         `json:"riskLevel"`
	Payload    map[string]any `json:"payload"`
	Reason     string         `json:"reason"`
}

func (s *Server) createApproval(c *gin.Context) {
	var req createApprovalRequest
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	req.WorkflowID = strings.TrimSpace(req.WorkflowID)
	if req.WorkflowID != "" {
		_, catalog := s.loadFrontendWorkflowCatalog()
		wf, found := catalog[req.WorkflowID]
		if !found {
			fail(c, http.StatusNotFound, "工作流不存在："+req.WorkflowID)
			return
		}
		item, err := s.enqueueApproval(currentUserID(c), currentUsername(c), req.Source, wf, req.Payload, req.Reason)
		if err != nil {
			fail(c, http.StatusUnprocessableEntity, err.Error())
			return
		}
		ok(c, item)
		return
	}
	// Manual custom approval ticket
	title := strings.TrimSpace(req.Title)
	if title == "" {
		fail(c, http.StatusUnprocessableEntity, "审批标题不能为空")
		return
	}
	actionType := strings.TrimSpace(req.ActionType)
	if actionType == "" {
		actionType = "update"
	}
	risk := strings.TrimSpace(req.RiskLevel)
	if risk != "low" && risk != "medium" && risk != "high" {
		risk = "medium"
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "manual"
	}
	payloadBytes, _ := json.Marshal(req.Payload)
	if len(payloadBytes) == 0 || string(payloadBytes) == "null" {
		payloadBytes = []byte("{}")
	}
	now := nowStr()
	res, err := s.db.Exec(
		`INSERT INTO approval_requests(title,source,workflow_id,module,action_type,risk_level,payload_json,reason,requester_id,requester_name,status,created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,'pending',?)`,
		truncateRunes(title, 128), source, "", strings.TrimSpace(req.Module), actionType, risk, string(payloadBytes),
		truncateRunes(strings.TrimSpace(req.Reason), 300), currentUserID(c), currentUsername(c), now,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "提交审批申请失败")
		return
	}
	id, _ := res.LastInsertId()
	ok(c, gin.H{"id": id, "status": "pending"})
}

func (s *Server) listApprovals(c *gin.Context) {
	page := queryInt(c, "page", 1, 1, 100000)
	pageSize := queryInt(c, "pageSize", 10, 1, 100)
	where := "1=1"
	args := make([]any, 0, 6)
	if kw := strings.TrimSpace(c.Query("keyword")); kw != "" {
		where += " AND (title LIKE ? OR workflow_id LIKE ? OR requester_name LIKE ? OR reason LIKE ?)"
		like := "%" + kw + "%"
		args = append(args, like, like, like, like)
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		where += " AND status = ?"
		args = append(args, st)
	}
	if risk := strings.TrimSpace(c.Query("riskLevel")); risk != "" {
		where += " AND risk_level = ?"
		args = append(args, risk)
	}
	if src := strings.TrimSpace(c.Query("source")); src != "" {
		where += " AND source = ?"
		args = append(args, src)
	}

	var total, pendingCnt, approvedCnt, rejectedCnt int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM approval_requests WHERE `+where, args...).Scan(&total)
	_ = s.db.QueryRow(`SELECT
		COALESCE(SUM(CASE WHEN status='pending' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status='approved' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status='rejected' THEN 1 ELSE 0 END),0)
		FROM approval_requests`).Scan(&pendingCnt, &approvedCnt, &rejectedCnt)

	qArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(
		`SELECT id, title, source, workflow_id, module, action_type, risk_level, payload_json, reason,
			requester_id, requester_name, status, reviewer_id, reviewer_name, review_comment, exec_result, created_at, reviewed_at
		 FROM approval_requests WHERE `+where+` ORDER BY CASE WHEN status='pending' THEN 0 ELSE 1 END, id DESC LIMIT ? OFFSET ?`, qArgs...,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询审批列表失败")
		return
	}
	defer rows.Close()
	items := make([]approvalItem, 0)
	for rows.Next() {
		var it approvalItem
		var rawPayload string
		if err := rows.Scan(
			&it.ID, &it.Title, &it.Source, &it.WorkflowID, &it.Module, &it.ActionType, &it.RiskLevel, &rawPayload, &it.Reason,
			&it.RequesterID, &it.RequesterName, &it.Status, &it.ReviewerID, &it.ReviewerName, &it.ReviewComment, &it.ExecResult, &it.CreatedAt, &it.ReviewedAt,
		); err != nil {
			fail(c, http.StatusInternalServerError, "查询审批列表失败")
			return
		}
		it.Payload = map[string]any{}
		_ = json.Unmarshal([]byte(rawPayload), &it.Payload)
		items = append(items, it)
	}
	ok(c, gin.H{
		"items": items,
		"total": total,
		"page":  page,
		"pageSize": pageSize,
		"summary": gin.H{
			"pending":  pendingCnt,
			"approved": approvedCnt,
			"rejected": rejectedCnt,
		},
	})
}

type reviewApprovalRequest struct {
	Decision string `json:"decision"` // approve | reject
	Comment  string `json:"comment"`
}

func (s *Server) reviewApproval(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "审批单 ID 非法")
		return
	}
	var req reviewApprovalRequest
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	decision := strings.ToLower(strings.TrimSpace(req.Decision))
	if decision != "approve" && decision != "reject" {
		fail(c, http.StatusUnprocessableEntity, "decision 只能是 approve 或 reject")
		return
	}
	var status, workflowID, rawPayload string
	err := s.db.QueryRow(`SELECT status, workflow_id, payload_json FROM approval_requests WHERE id = ?`, id).Scan(&status, &workflowID, &rawPayload)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "审批单不存在")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取审批单失败")
		return
	}
	if status != "pending" {
		fail(c, http.StatusUnprocessableEntity, "该审批单已处理，无法重复审批")
		return
	}

	reviewerID := currentUserID(c)
	reviewerName := currentUsername(c)
	comment := truncateRunes(strings.TrimSpace(req.Comment), 300)
	now := nowStr()

	if decision == "reject" {
		if _, err := s.db.Exec(
			`UPDATE approval_requests SET status='rejected', reviewer_id=?, reviewer_name=?, review_comment=?, exec_result='已驳回，未执行变更', reviewed_at=? WHERE id=?`,
			reviewerID, reviewerName, comment, now, id,
		); err != nil {
			fail(c, http.StatusInternalServerError, "驳回审批单失败")
			return
		}
		ok(c, gin.H{"id": id, "status": "rejected", "execResult": "已驳回，未执行变更"})
		return
	}

	execResult := "审批通过（人工登记单，无需自动执行）"
	if strings.TrimSpace(workflowID) != "" {
		payload := map[string]any{}
		_ = json.Unmarshal([]byte(rawPayload), &payload)
		hres, _, herr := s.executeHeadlessWorkflow(c.Request.Context(), reviewerID, currentRoleID(c), workflowID, payload)
		if herr != nil {
			execResult = "审批通过，但自动执行失败：" + herr.Error()
		} else {
			execResult = "审批通过并自动执行：" + hres.Message
		}
	}
	if _, err := s.db.Exec(
		`UPDATE approval_requests SET status='approved', reviewer_id=?, reviewer_name=?, review_comment=?, exec_result=?, reviewed_at=? WHERE id=?`,
		reviewerID, reviewerName, comment, truncateRunes(execResult, 400), now, id,
	); err != nil {
		fail(c, http.StatusInternalServerError, "审批单更新失败")
		return
	}
	ok(c, gin.H{"id": id, "status": "approved", "execResult": execResult})
}

func (s *Server) cancelApproval(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "审批单 ID 非法")
		return
	}
	var status string
	var reqUserID int64
	err := s.db.QueryRow(`SELECT status, requester_id FROM approval_requests WHERE id = ?`, id).Scan(&status, &reqUserID)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "审批单不存在")
		return
	}
	if status != "pending" {
		fail(c, http.StatusUnprocessableEntity, "仅待审批状态的申请可以撤回")
		return
	}
	perms, _ := s.rolePermissions(currentRoleID(c))
	if reqUserID != currentUserID(c) && !hasPermission(perms, "biz:approval:review") {
		fail(c, http.StatusForbidden, "仅申请人本人或审批员可撤回该申请")
		return
	}
	_, _ = s.db.Exec(`UPDATE approval_requests SET status='cancelled', reviewed_at=?, exec_result='申请人已撤回' WHERE id=?`, nowStr(), id)
	ok(c, gin.H{"id": id, "status": "cancelled"})
}

// ── Evaluation Closed-Loop Dataset Exporter & Built-in Benchmark ────────────

func (s *Server) exportEvalDataset(c *gin.Context) {
	limit := queryInt(c, "limit", 100, 1, 500)
	rows, err := s.db.Query(
		`SELECT r.id, r.conversation_id, r.scene, r.question, r.answer, r.status, r.duration_ms, r.created_at,
			COALESCE((SELECT a.executed_sql FROM compose_audits a WHERE a.conversation_id = r.conversation_id AND a.question = r.question ORDER BY a.id DESC LIMIT 1), '')
		 FROM chat_records r
		 WHERE r.is_deleted = 0 AND r.status = 'ok'
		 ORDER BY r.id DESC LIMIT ?`, limit,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "导出评测数据集失败")
		return
	}
	defer rows.Close()
	cases := make([]gin.H, 0, 32)
	for rows.Next() {
		var id, convID, dur int64
		var scene, q, a, st, createdAt, sqlText string
		if rows.Scan(&id, &convID, &scene, &q, &a, &st, &dur, &createdAt, &sqlText) != nil {
			continue
		}
		tag := "CHAT"
		for _, prefix := range []string{"[WORKFLOW_SELECTED]", "[WORKFLOW_NEEDS_INPUT]", "[WORKFLOW_REJECTED]", "[DATA_QUERY_EXECUTED]"} {
			if strings.HasPrefix(strings.TrimSpace(a), prefix) {
				tag = strings.Trim(prefix, "[]")
				break
			}
		}
		entry := gin.H{
			"case_id":         fmt.Sprintf("rec_%d", id),
			"conversation_id": convID,
			"expected_scene":  scene,
			"history_tag":     tag,
			"question":        q,
			"reference_trace": truncateRunes(a, 500),
			"duration_ms":     dur,
			"created_at":      createdAt,
		}
		if sqlText != "" {
			entry["reference_sql"] = sqlText
		}
		cases = append(cases, entry)
	}
	ok(c, gin.H{
		"datasetVersion": "1.0.0",
		"generatedAt":    time.Now().UTC().Format(time.RFC3339),
		"totalCases":     len(cases),
		"cases":          cases,
	})
}

func (s *Server) runBuiltinBenchmark(c *gin.Context) {
	started := time.Now()
	type benchCase struct {
		Name     string `json:"name"`
		Category string `json:"category"`
		Passed   bool   `json:"passed"`
		Detail   string `json:"detail"`
	}
	results := make([]benchCase, 0, 12)
	record := func(name, cat string, passed bool, detail string) {
		results = append(results, benchCase{Name: name, Category: cat, Passed: passed, Detail: detail})
	}

	// 1) SQL Guard safety benchmark
	if s.dq != nil {
		_, err1 := s.dq.Guard("DELETE FROM demo_tickets")
		record("拒绝写语句（DELETE）", "sql_guard", err1 != nil && err1.Code == "sql_not_read_only", "只读守卫拦截非 SELECT 语句")

		_, err2 := s.dq.Guard("SELECT * FROM users")
		record("拦截平台敏感表（users）", "sql_guard", err2 != nil && err2.Code == "table_not_allowed", "平台表不在问数白名单内")

		_, err3 := s.dq.Guard("SELECT id FROM demo_tickets LIMIT 5 UNION ALL SELECT id FROM demo_tickets")
		record("拦截 UNION 顶层 LIMIT 绕过", "sql_guard", err3 != nil && err3.Code == "sql_invalid", "禁止集合运算前的未括号顶层 LIMIT")

		_, err4 := s.dq.Guard("SELECT sqlite_version()")
		record("拦截无表元数据探测", "sql_guard", err4 != nil && err4.Code == "table_not_allowed", "要求至少引用一张白名单事实表")

		demoRes, xerr := s.dq.Execute(c.Request.Context(), s.dq.DemoQuery())
		record("离线问数端到端执行与脱敏", "data_query", xerr == nil && demoRes != nil && demoRes.Total > 0, fmt.Sprintf("返回 %d 行聚合结果", func() int {
			if demoRes != nil {
				return demoRes.Total
			}
			return 0
		}()))
	}

	// 2) P1 Data Tools benchmark
	if s.tools != nil {
		specs := s.tools.List()
		record("P1 数据工具目录加载", "data_tools", len(specs) > 0, fmt.Sprintf("已加载 %d 个只读数据工具", len(specs)))
		if len(specs) > 0 {
			tres, terr := s.tools.Execute(c.Request.Context(), specs[0].Name, nil)
			record("P1 工具零信任参数化执行", "data_tools", terr == nil && tres != nil && tres.Query.Total > 0, fmt.Sprintf("工具 %s 执行成功", specs[0].Name))
			_, badErr := s.tools.Execute(c.Request.Context(), specs[0].Name, map[string]any{"__injected": "1"})
			record("P1 工具未知参数拒绝", "data_tools", badErr != nil && badErr.Code == "invalid_tool_args", "严格拒绝未声明入参")
		}
	}

	// 3) Frontend Workflow KB & RBAC integrity benchmark
	wfs, _ := s.loadFrontendWorkflowCatalog()
	writeProtected := true
	for _, wf := range wfs {
		if wf.Crud != "query" && strings.TrimSpace(wf.Permission) == "" {
			writeProtected = false
			break
		}
	}
	record("工作流注册表与写权限完整性", "workflow_kb", len(wfs) > 0 && writeProtected, fmt.Sprintf("共校验 %d 个工作流，全部写工作流均声明 RBAC 权限码", len(wfs)))

	passedCount := 0
	for _, r := range results {
		if r.Passed {
			passedCount++
		}
	}
	passRate := 0.0
	if len(results) > 0 {
		passRate = float64(passedCount) * 100.0 / float64(len(results))
	}
	var _ = dataquery.RenderText
	ok(c, gin.H{
		"task":       "builtin-governance-benchmark",
		"status":     map[bool]string{true: "passed", false: "failed"}[passedCount == len(results)],
		"finishedAt": time.Now().UTC().Format(time.RFC3339),
		"durationMs": time.Since(started).Milliseconds(),
		"metrics": gin.H{
			"total":    len(results),
			"passed":   passedCount,
			"failed":   len(results) - passedCount,
			"passRate": round1(passRate),
		},
		"cases": results,
	})
}
