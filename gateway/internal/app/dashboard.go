package app

import (
	"log"
	"math"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type trendPoint struct {
	Date          string  `json:"date"`
	Total         int     `json:"total"`
	Ok            int     `json:"ok"`
	AvgDurationMs float64 `json:"avgDurationMs"`
}

type nameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type ticketTrendPoint struct {
	Date        string  `json:"date"`
	TicketCount int     `json:"ticketCount"`
	Amount      float64 `json:"amount"`
}

type businessStats struct {
	CustomerCount        int                `json:"customerCount"`
	TicketCount          int                `json:"ticketCount"`
	ActiveTicketCount    int                `json:"activeTicketCount"`
	TotalAmount          float64            `json:"totalAmount"`
	OrderCount           int                `json:"orderCount"`
	OrderAmount          float64            `json:"orderAmount"`
	PendingApprovalCount int                `json:"pendingApprovalCount"`
	PublishedNoticeCount int                `json:"publishedNoticeCount"`
	StatusBreakdown      []nameCount        `json:"statusBreakdown"`
	CategoryBreakdown    []nameCount        `json:"categoryBreakdown"`
	PriorityBreakdown    []nameCount        `json:"priorityBreakdown"`
	Trend                []ticketTrendPoint `json:"trend"`
	RecentTickets        []ticketItem       `json:"recentTickets"`
}

type dashboardStats struct {
	ConversationCount int              `json:"conversationCount"`
	RecordCount       int              `json:"recordCount"`
	OkCount           int              `json:"okCount"`
	ErrorCount        int              `json:"errorCount"`
	InterruptedCount  int              `json:"interruptedCount"`
	DataQueryCount    int              `json:"dataQueryCount"`
	SuccessRate       float64          `json:"successRate"`
	AvgDurationMs     float64          `json:"avgDurationMs"`
	Trend             []trendPoint     `json:"trend"`
	RecentRecords     []chatRecordItem `json:"recentRecords"`
	Business          businessStats    `json:"business"`
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// collectBusinessStats aggregates the admin business tables (customers/tickets).
// Failures degrade to zeroed sections so the dashboard still loads.
func (s *Server) collectBusinessStats() businessStats {
	out := businessStats{
		StatusBreakdown:   make([]nameCount, 0),
		CategoryBreakdown: make([]nameCount, 0),
		PriorityBreakdown: make([]nameCount, 0),
		Trend:             make([]ticketTrendPoint, 0, 7),
		RecentTickets:     make([]ticketItem, 0),
	}
	if s.bizDB == nil {
		return out
	}
	if err := s.bizDB.QueryRow(`SELECT COUNT(*) FROM demo_customers`).Scan(&out.CustomerCount); err != nil {
		log.Printf("dashboard customer count failed: %v", err)
	}
	var totalAmount float64
	if err := s.bizDB.QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(CASE WHEN status IN ('open','processing') THEN 1 ELSE 0 END),0), COALESCE(SUM(amount),0) FROM demo_tickets`,
	).Scan(&out.TicketCount, &out.ActiveTicketCount, &totalAmount); err != nil {
		log.Printf("dashboard ticket aggregate failed: %v", err)
	}
	out.TotalAmount = round2(totalAmount)
	var orderAmount float64
	if err := s.bizDB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(amount),0) FROM demo_orders`).Scan(&out.OrderCount, &orderAmount); err == nil {
		out.OrderAmount = round2(orderAmount)
	}
	if s.db != nil {
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM approval_requests WHERE status = 'pending'`).Scan(&out.PendingApprovalCount)
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM system_notices WHERE status = 'published'`).Scan(&out.PublishedNoticeCount)
	}

	breakdown := func(column string) []nameCount {
		items := make([]nameCount, 0)
		rows, err := s.bizDB.Query(`SELECT ` + column + `, COUNT(*) FROM demo_tickets GROUP BY ` + column + ` ORDER BY ` + column)
		if err != nil {
			return items
		}
		defer rows.Close()
		for rows.Next() {
			var it nameCount
			if err := rows.Scan(&it.Name, &it.Count); err == nil {
				items = append(items, it)
			}
		}
		return items
	}
	out.StatusBreakdown = breakdown("status")
	out.CategoryBreakdown = breakdown("category")
	out.PriorityBreakdown = breakdown("priority")

	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	start := today.AddDate(0, 0, -6)
	type agg struct {
		count  int
		amount float64
	}
	byDay := make(map[string]agg)
	rows, err := s.bizDB.Query(
		`SELECT created_date, COUNT(*), COALESCE(SUM(amount),0) FROM demo_tickets WHERE created_date >= ? AND created_date <= ? GROUP BY created_date`,
		start.Format(ticketDateLayout), today.Format(ticketDateLayout))
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var (
				day string
				a   agg
			)
			if err := rows.Scan(&day, &a.count, &a.amount); err == nil {
				if len(day) > 10 {
					day = day[:10]
				}
				byDay[day] = a
			}
		}
	}
	for i := 0; i < 7; i++ {
		d := start.AddDate(0, 0, i).Format(ticketDateLayout)
		a := byDay[d]
		out.Trend = append(out.Trend, ticketTrendPoint{Date: d, TicketCount: a.count, Amount: round2(a.amount)})
	}

	recent, err := s.bizDB.Query(
		`SELECT t.id, t.customer_id, COALESCE(c.name,''), t.title, t.category, t.status, t.priority,
			t.amount, COALESCE(t.contact_phone,''), t.created_date
		 FROM demo_tickets t LEFT JOIN demo_customers c ON c.id = t.customer_id
		 ORDER BY t.id DESC LIMIT 6`)
	if err == nil {
		defer recent.Close()
		for recent.Next() {
			var it ticketItem
			if err := recent.Scan(&it.ID, &it.CustomerID, &it.CustomerName, &it.Title, &it.Category, &it.Status, &it.Priority, &it.Amount, &it.ContactPhone, &it.CreatedDate); err == nil {
				if len(it.CreatedDate) > 10 {
					it.CreatedDate = it.CreatedDate[:10]
				}
				out.RecentTickets = append(out.RecentTickets, it)
			}
		}
	}
	return out
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func (s *Server) dashboardStats(c *gin.Context) {
	userID := currentUserID(c)
	stats := dashboardStats{
		Trend:         make([]trendPoint, 0, 7),
		RecentRecords: make([]chatRecordItem, 0, 8),
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM conversations WHERE user_id = ? AND is_deleted = 0`, userID).Scan(&stats.ConversationCount); err != nil {
		fail(c, http.StatusInternalServerError, "查询统计失败")
		return
	}
	var avg float64
	if err := s.db.QueryRow(
		`SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'ok' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'error' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'interrupted' THEN 1 ELSE 0 END), 0),
			COALESCE(AVG(duration_ms), 0)
		 FROM chat_records WHERE user_id = ? AND is_deleted = 0`, userID,
	).Scan(&stats.RecordCount, &stats.OkCount, &stats.ErrorCount, &stats.InterruptedCount, &avg); err != nil {
		fail(c, http.StatusInternalServerError, "查询统计失败")
		return
	}
	stats.AvgDurationMs = round1(avg)
	if stats.RecordCount > 0 {
		stats.SuccessRate = round1(float64(stats.OkCount) * 100 / float64(stats.RecordCount))
	}
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM compose_audits WHERE user_id = ?`, userID).Scan(&stats.DataQueryCount)

	// Last 7 days trend (UTC dates).
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	start := today.AddDate(0, 0, -6)
	type agg struct {
		total int
		ok    int
		avg   float64
	}
	byDay := make(map[string]agg)
	rows, err := s.db.Query(
		`SELECT substr(created_at, 1, 10) AS d, COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'ok' THEN 1 ELSE 0 END), 0),
			COALESCE(AVG(duration_ms), 0)
		 FROM chat_records
		 WHERE user_id = ? AND is_deleted = 0 AND created_at >= ?
		 GROUP BY d`, userID, start.Format("2006-01-02"))
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var (
				d string
				a agg
			)
			if err := rows.Scan(&d, &a.total, &a.ok, &a.avg); err == nil {
				byDay[d] = a
			}
		}
	}
	for i := 0; i < 7; i++ {
		d := start.AddDate(0, 0, i).Format("2006-01-02")
		a := byDay[d]
		stats.Trend = append(stats.Trend, trendPoint{Date: d, Total: a.total, Ok: a.ok, AvgDurationMs: round1(a.avg)})
	}

	recRows, err := s.db.Query(
		`SELECT id, conversation_id, scene, question, answer, model, status, error_msg, duration_ms, created_at
		 FROM chat_records WHERE user_id = ? AND is_deleted = 0 ORDER BY id DESC LIMIT 8`, userID)
	if err == nil {
		defer recRows.Close()
		for recRows.Next() {
			var it chatRecordItem
			if err := recRows.Scan(&it.ID, &it.ConversationID, &it.Scene, &it.Question, &it.Answer, &it.Model, &it.Status, &it.ErrorMsg, &it.DurationMs, &it.CreatedAt); err != nil {
				continue
			}
			it.Answer = truncateRunes(it.Answer, 300)
			stats.RecentRecords = append(stats.RecentRecords, it)
		}
	}

	stats.Business = s.collectBusinessStats()
	ok(c, stats)
}
