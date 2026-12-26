package app

import (
	"database/sql"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var (
	ticketStatusSet   = map[string]bool{"open": true, "processing": true, "resolved": true, "closed": true}
	ticketCategorySet = map[string]bool{"巡检": true, "维修": true, "咨询": true}
	ticketPrioritySet = map[string]bool{"low": true, "medium": true, "high": true}
	ticketDateLayout  = "2006-01-02"
)

// ── Customers ───────────────────────────────────────────────────────────────

type customerItem struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Region       string `json:"region"`
	ContactPhone string `json:"contactPhone"`
	TicketCount  int    `json:"ticketCount"`
	OrderCount   int    `json:"orderCount"`
}

type customerInput struct {
	Name         string `json:"name"`
	Region       string `json:"region"`
	ContactPhone string `json:"contactPhone"`
}

func (in *customerInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Region = strings.TrimSpace(in.Region)
	in.ContactPhone = strings.TrimSpace(in.ContactPhone)
	if in.Name == "" {
		return errors.New("客户名称不能为空")
	}
	if len([]rune(in.Name)) > 64 {
		return errors.New("客户名称过长（最多 64 字）")
	}
	if in.Region == "" {
		return errors.New("所属区域不能为空")
	}
	if len([]rune(in.Region)) > 32 {
		return errors.New("所属区域过长")
	}
	if len([]rune(in.ContactPhone)) > 32 {
		return errors.New("联系电话过长")
	}
	return nil
}

func (s *Server) listCustomers(c *gin.Context) {
	page := queryInt(c, "page", 1, 1, 100000)
	pageSize := queryInt(c, "pageSize", 10, 1, 100)
	where := "1=1"
	args := make([]any, 0, 4)
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		where += " AND (c.name LIKE ? OR COALESCE(c.contact_phone,'') LIKE ?)"
		like := "%" + keyword + "%"
		args = append(args, like, like)
	}
	if region := strings.TrimSpace(c.Query("region")); region != "" {
		where += " AND c.region = ?"
		args = append(args, region)
	}
	var total int
	if err := s.bizDB.QueryRow(`SELECT COUNT(*) FROM demo_customers c WHERE `+where, args...).Scan(&total); err != nil {
		fail(c, http.StatusInternalServerError, "查询客户失败")
		return
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.bizDB.Query(
		`SELECT c.id, c.name, c.region, COALESCE(c.contact_phone,''),
			(SELECT COUNT(*) FROM demo_tickets t WHERE t.customer_id = c.id) AS ticket_count,
			(SELECT COUNT(*) FROM demo_orders o WHERE o.customer_id = c.id) AS order_count
		 FROM demo_customers c WHERE `+where+` ORDER BY c.id ASC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询客户失败")
		return
	}
	defer rows.Close()
	items := make([]customerItem, 0)
	for rows.Next() {
		var it customerItem
		if err := rows.Scan(&it.ID, &it.Name, &it.Region, &it.ContactPhone, &it.TicketCount, &it.OrderCount); err != nil {
			fail(c, http.StatusInternalServerError, "查询客户失败")
			return
		}
		items = append(items, it)
	}
	ok(c, gin.H{"items": items, "total": total, "page": page, "pageSize": pageSize})
}

func (s *Server) customerExists(id int64) bool {
	var count int
	if err := s.bizDB.QueryRow(`SELECT COUNT(*) FROM demo_customers WHERE id = ?`, id).Scan(&count); err != nil {
		return false
	}
	return count > 0
}

func (s *Server) createCustomer(c *gin.Context) {
	var req customerInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := req.normalize(); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	res, err := s.bizDB.Exec(
		`INSERT INTO demo_customers(name, region, contact_phone) VALUES(?,?,?)`,
		req.Name, req.Region, req.ContactPhone,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建客户失败")
		return
	}
	id, _ := res.LastInsertId()
	ok(c, gin.H{"id": id})
}

func (s *Server) updateCustomer(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "客户 ID 非法")
		return
	}
	var req customerInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := req.normalize(); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if !s.customerExists(id) {
		fail(c, http.StatusNotFound, "客户不存在")
		return
	}
	if _, err := s.bizDB.Exec(
		`UPDATE demo_customers SET name=?, region=?, contact_phone=? WHERE id=?`,
		req.Name, req.Region, req.ContactPhone, id,
	); err != nil {
		fail(c, http.StatusInternalServerError, "更新客户失败")
		return
	}
	ok(c, gin.H{"id": id})
}

func (s *Server) deleteCustomer(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "客户 ID 非法")
		return
	}
	if !s.customerExists(id) {
		fail(c, http.StatusNotFound, "客户不存在")
		return
	}
	var tickets int
	if err := s.bizDB.QueryRow(`SELECT COUNT(*) FROM demo_tickets WHERE customer_id = ?`, id).Scan(&tickets); err != nil {
		fail(c, http.StatusInternalServerError, "删除客户失败")
		return
	}
	if tickets > 0 {
		fail(c, http.StatusUnprocessableEntity, "该客户下仍有关联工单，无法删除")
		return
	}
	var orders int
	if err := s.bizDB.QueryRow(`SELECT COUNT(*) FROM demo_orders WHERE customer_id = ?`, id).Scan(&orders); err == nil && orders > 0 {
		fail(c, http.StatusUnprocessableEntity, "该客户下仍有关联订单，无法删除")
		return
	}
	if _, err := s.bizDB.Exec(`DELETE FROM demo_customers WHERE id = ?`, id); err != nil {
		fail(c, http.StatusInternalServerError, "删除客户失败")
		return
	}
	ok(c, gin.H{"deleted": 1})
}

// ── Tickets ─────────────────────────────────────────────────────────────────

type ticketItem struct {
	ID           int64   `json:"id"`
	CustomerID   int64   `json:"customerId"`
	CustomerName string  `json:"customerName"`
	Title        string  `json:"title"`
	Category     string  `json:"category"`
	Status       string  `json:"status"`
	Priority     string  `json:"priority"`
	Amount       float64 `json:"amount"`
	ContactPhone string  `json:"contactPhone"`
	CreatedDate  string  `json:"createdDate"`
}

type ticketInput struct {
	CustomerID   int64   `json:"customerId"`
	Title        string  `json:"title"`
	Category     string  `json:"category"`
	Status       string  `json:"status"`
	Priority     string  `json:"priority"`
	Amount       float64 `json:"amount"`
	ContactPhone string  `json:"contactPhone"`
	CreatedDate  string  `json:"createdDate"`
}

func (in *ticketInput) normalize() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Category = strings.TrimSpace(in.Category)
	in.Status = strings.TrimSpace(in.Status)
	in.Priority = strings.TrimSpace(in.Priority)
	in.ContactPhone = strings.TrimSpace(in.ContactPhone)
	in.CreatedDate = strings.TrimSpace(in.CreatedDate)
	if in.CustomerID <= 0 {
		return errors.New("请选择所属客户")
	}
	if in.Title == "" {
		return errors.New("工单标题不能为空")
	}
	if len([]rune(in.Title)) > 128 {
		return errors.New("工单标题过长（最多 128 字）")
	}
	if !ticketCategorySet[in.Category] {
		return errors.New("工单分类只能是：巡检 / 维修 / 咨询")
	}
	if !ticketStatusSet[in.Status] {
		return errors.New("工单状态只能是：open / processing / resolved / closed")
	}
	if !ticketPrioritySet[in.Priority] {
		return errors.New("优先级只能是：low / medium / high")
	}
	if math.IsNaN(in.Amount) || math.IsInf(in.Amount, 0) || in.Amount < 0 {
		return errors.New("工单金额必须为非负数")
	}
	if in.Amount > 9999999999.99 {
		return errors.New("工单金额过大")
	}
	if len([]rune(in.ContactPhone)) > 32 {
		return errors.New("联系电话过长")
	}
	if in.CreatedDate == "" {
		in.CreatedDate = time.Now().UTC().Format(ticketDateLayout)
	} else {
		parsed, err := time.Parse(ticketDateLayout, in.CreatedDate)
		if err != nil {
			return errors.New("创建日期格式必须为 YYYY-MM-DD")
		}
		in.CreatedDate = parsed.Format(ticketDateLayout)
	}
	return nil
}

func (s *Server) listTickets(c *gin.Context) {
	page := queryInt(c, "page", 1, 1, 100000)
	pageSize := queryInt(c, "pageSize", 10, 1, 100)
	where := "1=1"
	args := make([]any, 0, 8)
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		where += " AND (t.title LIKE ? OR COALESCE(c.name,'') LIKE ? OR COALESCE(t.contact_phone,'') LIKE ?)"
		like := "%" + keyword + "%"
		args = append(args, like, like, like)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		where += " AND t.status = ?"
		args = append(args, status)
	}
	if category := strings.TrimSpace(c.Query("category")); category != "" {
		where += " AND t.category = ?"
		args = append(args, category)
	}
	if priority := strings.TrimSpace(c.Query("priority")); priority != "" {
		where += " AND t.priority = ?"
		args = append(args, priority)
	}
	if customerID := queryInt(c, "customerId", 0, 0, 0); customerID > 0 {
		where += " AND t.customer_id = ?"
		args = append(args, customerID)
	}
	var total int
	if err := s.bizDB.QueryRow(
		`SELECT COUNT(*) FROM demo_tickets t LEFT JOIN demo_customers c ON c.id = t.customer_id WHERE `+where, args...,
	).Scan(&total); err != nil {
		fail(c, http.StatusInternalServerError, "查询工单失败")
		return
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.bizDB.Query(
		`SELECT t.id, t.customer_id, COALESCE(c.name,''), t.title, t.category, t.status, t.priority,
			t.amount, COALESCE(t.contact_phone,''), t.created_date
		 FROM demo_tickets t LEFT JOIN demo_customers c ON c.id = t.customer_id
		 WHERE `+where+` ORDER BY t.id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询工单失败")
		return
	}
	defer rows.Close()
	items := make([]ticketItem, 0)
	for rows.Next() {
		var it ticketItem
		if err := rows.Scan(&it.ID, &it.CustomerID, &it.CustomerName, &it.Title, &it.Category, &it.Status, &it.Priority, &it.Amount, &it.ContactPhone, &it.CreatedDate); err != nil {
			fail(c, http.StatusInternalServerError, "查询工单失败")
			return
		}
		items = append(items, it)
	}
	ok(c, gin.H{"items": items, "total": total, "page": page, "pageSize": pageSize})
}

func (s *Server) ticketExists(id int64) bool {
	var count int
	if err := s.bizDB.QueryRow(`SELECT COUNT(*) FROM demo_tickets WHERE id = ?`, id).Scan(&count); err != nil {
		return false
	}
	return count > 0
}

func (s *Server) validateTicketRefs(req *ticketInput) *GuardError {
	if err := req.normalize(); err != nil {
		return &GuardError{Code: "invalid_ticket", Message: err.Error()}
	}
	if !s.customerExists(req.CustomerID) {
		return &GuardError{Code: "customer_not_found", Message: "所属客户不存在"}
	}
	return nil
}

type GuardError struct {
	Code    string
	Message string
}

func (s *Server) createTicket(c *gin.Context) {
	var req ticketInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if gerr := s.validateTicketRefs(&req); gerr != nil {
		fail(c, http.StatusUnprocessableEntity, gerr.Message)
		return
	}
	res, err := s.bizDB.Exec(
		`INSERT INTO demo_tickets(customer_id,title,category,status,priority,amount,contact_phone,created_date) VALUES(?,?,?,?,?,?,?,?)`,
		req.CustomerID, req.Title, req.Category, req.Status, req.Priority, req.Amount, req.ContactPhone, req.CreatedDate,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建工单失败")
		return
	}
	id, _ := res.LastInsertId()
	ok(c, gin.H{"id": id})
}

func (s *Server) updateTicket(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "工单 ID 非法")
		return
	}
	var req ticketInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if gerr := s.validateTicketRefs(&req); gerr != nil {
		fail(c, http.StatusUnprocessableEntity, gerr.Message)
		return
	}
	if !s.ticketExists(id) {
		fail(c, http.StatusNotFound, "工单不存在")
		return
	}
	if _, err := s.bizDB.Exec(
		`UPDATE demo_tickets SET customer_id=?, title=?, category=?, status=?, priority=?, amount=?, contact_phone=?, created_date=? WHERE id=?`,
		req.CustomerID, req.Title, req.Category, req.Status, req.Priority, req.Amount, req.ContactPhone, req.CreatedDate, id,
	); err != nil {
		fail(c, http.StatusInternalServerError, "更新工单失败")
		return
	}
	ok(c, gin.H{"id": id})
}

func (s *Server) deleteTicket(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "工单 ID 非法")
		return
	}
	res, err := s.bizDB.Exec(`DELETE FROM demo_tickets WHERE id = ?`, id)
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除工单失败")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		fail(c, http.StatusNotFound, "工单不存在")
		return
	}
	ok(c, gin.H{"deleted": 1})
}

// keep database/sql imported for null handling helpers in future tweaks.
var _ = sql.ErrNoRows
