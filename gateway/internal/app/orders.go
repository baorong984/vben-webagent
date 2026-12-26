package app

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var (
	orderStatusSet      = map[string]bool{"pending": true, "paid": true, "delivering": true, "completed": true, "cancelled": true}
	orderProductTypeSet = map[string]bool{"标准版": true, "企业版": true, "私有化部署": true}
)

type orderItem struct {
	ID           int64   `json:"id"`
	OrderNo      string  `json:"orderNo"`
	CustomerID   int64   `json:"customerId"`
	CustomerName string  `json:"customerName"`
	Title        string  `json:"title"`
	ProductType  string  `json:"productType"`
	Status       string  `json:"status"`
	Amount       float64 `json:"amount"`
	OwnerName    string  `json:"ownerName"`
	ContactPhone string  `json:"contactPhone"`
	SignedDate   string  `json:"signedDate"`
}

type orderInput struct {
	OrderNo      string  `json:"orderNo"`
	CustomerID   int64   `json:"customerId"`
	Title        string  `json:"title"`
	ProductType  string  `json:"productType"`
	Status       string  `json:"status"`
	Amount       float64 `json:"amount"`
	OwnerName    string  `json:"ownerName"`
	ContactPhone string  `json:"contactPhone"`
	SignedDate   string  `json:"signedDate"`
}

func (in *orderInput) normalize() error {
	in.OrderNo = strings.TrimSpace(in.OrderNo)
	in.Title = strings.TrimSpace(in.Title)
	in.ProductType = strings.TrimSpace(in.ProductType)
	in.Status = strings.TrimSpace(in.Status)
	in.OwnerName = strings.TrimSpace(in.OwnerName)
	in.ContactPhone = strings.TrimSpace(in.ContactPhone)
	in.SignedDate = strings.TrimSpace(in.SignedDate)

	if in.CustomerID <= 0 {
		return errors.New("请选择所属客户")
	}
	if in.Title == "" {
		return errors.New("合同订单标题不能为空")
	}
	if len([]rune(in.Title)) > 128 {
		return errors.New("合同订单标题过长（最多 128 字）")
	}
	if in.ProductType == "" {
		in.ProductType = "标准版"
	}
	if !orderProductTypeSet[in.ProductType] {
		return errors.New("产品类型只能是：标准版 / 企业版 / 私有化部署")
	}
	if in.Status == "" {
		in.Status = "pending"
	}
	if !orderStatusSet[in.Status] {
		return errors.New("订单状态只能是：pending / paid / delivering / completed / cancelled")
	}
	if math.IsNaN(in.Amount) || math.IsInf(in.Amount, 0) || in.Amount < 0 {
		return errors.New("签约金额必须为非负数")
	}
	if in.Amount > 9999999999.99 {
		return errors.New("签约金额过大")
	}
	if in.OwnerName == "" {
		in.OwnerName = "系统管理员"
	}
	if len([]rune(in.OwnerName)) > 32 {
		return errors.New("签约负责人过长（最多 32 字）")
	}
	if len([]rune(in.ContactPhone)) > 32 {
		return errors.New("客户联系电话过长")
	}
	if in.SignedDate == "" {
		in.SignedDate = time.Now().UTC().Format(ticketDateLayout)
	} else {
		parsed, err := time.Parse(ticketDateLayout, in.SignedDate)
		if err != nil {
			return errors.New("签约日期格式必须为 YYYY-MM-DD")
		}
		in.SignedDate = parsed.Format(ticketDateLayout)
	}
	if len(in.OrderNo) > 32 {
		return errors.New("订单编号过长（最多 32 字符）")
	}
	return nil
}

func (s *Server) nextOrderNo(signedDate string) string {
	datePart := strings.ReplaceAll(signedDate, "-", "")
	if len(datePart) != 8 {
		datePart = time.Now().UTC().Format("20060102")
	}
	var maxID int64
	_ = s.bizDB.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM demo_orders`).Scan(&maxID)
	return fmt.Sprintf("ORD-%s-%04d", datePart, maxID+1)
}

func (s *Server) listOrders(c *gin.Context) {
	page := queryInt(c, "page", 1, 1, 100000)
	pageSize := queryInt(c, "pageSize", 10, 1, 100)
	where := "1=1"
	args := make([]any, 0, 8)
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		where += " AND (o.order_no LIKE ? OR o.title LIKE ? OR COALESCE(c.name,'') LIKE ? OR o.owner_name LIKE ?)"
		like := "%" + keyword + "%"
		args = append(args, like, like, like, like)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		where += " AND o.status = ?"
		args = append(args, status)
	}
	if productType := strings.TrimSpace(c.Query("productType")); productType != "" {
		where += " AND o.product_type = ?"
		args = append(args, productType)
	}
	if customerID := queryInt(c, "customerId", 0, 0, 0); customerID > 0 {
		where += " AND o.customer_id = ?"
		args = append(args, customerID)
	}
	// Apply row-level DataScope when role restricts to self/dept owners.
	if allowedOwners := s.allowedOwnerNamesForScope(currentUserID(c), currentRoleID(c)); allowedOwners != nil {
		if len(allowedOwners) == 0 {
			ok(c, gin.H{"items": []orderItem{}, "total": 0, "page": page, "pageSize": pageSize})
			return
		}
		placeholders := make([]string, 0, len(allowedOwners))
		for _, name := range allowedOwners {
			placeholders = append(placeholders, "?")
			args = append(args, name)
		}
		where += " AND o.owner_name IN (" + strings.Join(placeholders, ",") + ")"
	}

	var total int
	if err := s.bizDB.QueryRow(
		`SELECT COUNT(*) FROM demo_orders o LEFT JOIN demo_customers c ON c.id = o.customer_id WHERE `+where, args...,
	).Scan(&total); err != nil {
		fail(c, http.StatusInternalServerError, "查询合同订单失败")
		return
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.bizDB.Query(
		`SELECT o.id, o.order_no, o.customer_id, COALESCE(c.name,''), o.title, o.product_type, o.status,
			o.amount, o.owner_name, COALESCE(o.contact_phone,''), o.signed_date
		 FROM demo_orders o LEFT JOIN demo_customers c ON c.id = o.customer_id
		 WHERE `+where+` ORDER BY o.id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询合同订单失败")
		return
	}
	defer rows.Close()
	items := make([]orderItem, 0)
	for rows.Next() {
		var it orderItem
		if err := rows.Scan(
			&it.ID, &it.OrderNo, &it.CustomerID, &it.CustomerName, &it.Title,
			&it.ProductType, &it.Status, &it.Amount, &it.OwnerName, &it.ContactPhone, &it.SignedDate,
		); err != nil {
			fail(c, http.StatusInternalServerError, "查询合同订单失败")
			return
		}
		if len(it.SignedDate) > 10 {
			it.SignedDate = it.SignedDate[:10]
		}
		items = append(items, it)
	}
	ok(c, gin.H{"items": items, "total": total, "page": page, "pageSize": pageSize})
}

func (s *Server) orderExists(id int64) bool {
	var count int
	if err := s.bizDB.QueryRow(`SELECT COUNT(*) FROM demo_orders WHERE id = ?`, id).Scan(&count); err != nil {
		return false
	}
	return count > 0
}

func (s *Server) createOrder(c *gin.Context) {
	var req orderInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := req.normalize(); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if !s.customerExists(req.CustomerID) {
		fail(c, http.StatusUnprocessableEntity, "所属客户不存在")
		return
	}
	if req.OrderNo == "" {
		req.OrderNo = s.nextOrderNo(req.SignedDate)
	} else {
		var dup int
		_ = s.bizDB.QueryRow(`SELECT COUNT(*) FROM demo_orders WHERE order_no = ?`, req.OrderNo).Scan(&dup)
		if dup > 0 {
			fail(c, http.StatusConflict, "订单编号已存在")
			return
		}
	}
	res, err := s.bizDB.Exec(
		`INSERT INTO demo_orders(order_no,customer_id,title,product_type,status,amount,owner_name,contact_phone,signed_date)
		 VALUES(?,?,?,?,?,?,?,?,?)`,
		req.OrderNo, req.CustomerID, req.Title, req.ProductType, req.Status, req.Amount, req.OwnerName, req.ContactPhone, req.SignedDate,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建合同订单失败")
		return
	}
	id, _ := res.LastInsertId()
	ok(c, gin.H{"id": id, "orderNo": req.OrderNo})
}

func (s *Server) updateOrder(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "订单 ID 非法")
		return
	}
	var req orderInput
	if err := decodeStrict(c, &req); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := req.normalize(); err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if !s.customerExists(req.CustomerID) {
		fail(c, http.StatusUnprocessableEntity, "所属客户不存在")
		return
	}
	var existingNo string
	if err := s.bizDB.QueryRow(`SELECT order_no FROM demo_orders WHERE id = ?`, id).Scan(&existingNo); err != nil {
		fail(c, http.StatusNotFound, "合同订单不存在")
		return
	}
	if req.OrderNo == "" {
		req.OrderNo = existingNo
	} else if req.OrderNo != existingNo {
		var dup int
		_ = s.bizDB.QueryRow(`SELECT COUNT(*) FROM demo_orders WHERE order_no = ? AND id <> ?`, req.OrderNo, id).Scan(&dup)
		if dup > 0 {
			fail(c, http.StatusConflict, "订单编号已存在")
			return
		}
	}
	if _, err := s.bizDB.Exec(
		`UPDATE demo_orders SET order_no=?, customer_id=?, title=?, product_type=?, status=?, amount=?, owner_name=?, contact_phone=?, signed_date=? WHERE id=?`,
		req.OrderNo, req.CustomerID, req.Title, req.ProductType, req.Status, req.Amount, req.OwnerName, req.ContactPhone, req.SignedDate, id,
	); err != nil {
		fail(c, http.StatusInternalServerError, "更新合同订单失败")
		return
	}
	ok(c, gin.H{"id": id, "orderNo": req.OrderNo})
}

func (s *Server) deleteOrder(c *gin.Context) {
	id, valid := pathID(c)
	if !valid {
		fail(c, http.StatusUnprocessableEntity, "订单 ID 非法")
		return
	}
	res, err := s.bizDB.Exec(`DELETE FROM demo_orders WHERE id = ?`, id)
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除合同订单失败")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		fail(c, http.StatusNotFound, "合同订单不存在")
		return
	}
	ok(c, gin.H{"deleted": 1})
}
