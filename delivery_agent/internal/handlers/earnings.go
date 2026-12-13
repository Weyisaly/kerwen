package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm/clause"
)

// ---------------------------------------------------------------
// Delivery Agent - Earnings & Payouts
// ---------------------------------------------------------------

// DeliveryAgentEarningsOverview returns earnings overview for the agent
func DeliveryAgentEarningsOverview(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	// Parse period
	period := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("period", "DAILY")))
	if period == "" {
		period = "DAILY"
	}

	fromStr := strings.TrimSpace(c.Query("from"))
	toStr := strings.TrimSpace(c.Query("to"))

	var from, to time.Time
	var err error
	now := time.Now().UTC()

	if fromStr != "" {
		from, err = time.Parse("2006-01-02", fromStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date format (YYYY-MM-DD)"})
			return
		}
	} else {
		// Default based on period
		switch period {
		case "DAILY":
			from = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		case "WEEKLY":
			from = now.AddDate(0, 0, -7)
		case "MONTHLY":
			from = now.AddDate(0, -1, 0)
		case "YEARLY":
			from = now.AddDate(-1, 0, 0)
		default:
			from = now.AddDate(0, 0, -30)
		}
	}

	if toStr != "" {
		to, err = time.Parse("2006-01-02", toStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date format (YYYY-MM-DD)"})
			return
		}
		to = to.Add(24 * time.Hour)
	} else {
		to = now
	}

	var overview struct {
		Period struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"period"`

		// Delivery metrics
		TotalDeliveries     int64 `json:"total_deliveries"`
		CompletedDeliveries int64 `json:"completed_deliveries"`
		FailedDeliveries    int64 `json:"failed_deliveries"`

		// Earnings metrics
		TotalEarnings float64 `json:"total_earnings"`
		DeliveryFees  float64 `json:"delivery_fees"`
		Tips          float64 `json:"tips"`
		Bonuses       float64 `json:"bonuses"`
		SurgeEarnings float64 `json:"surge_earnings"`
		Penalties     float64 `json:"penalties"`
		NetEarnings   float64 `json:"net_earnings"`

		// Payout metrics
		AvailableBalance float64 `json:"available_balance"`
		PendingBalance   float64 `json:"pending_balance"`
		TotalPaidOut     float64 `json:"total_paid_out"`

		// Performance
		AvgEarningsPerDelivery float64 `json:"avg_earnings_per_delivery"`
		CompletionRate         float64 `json:"completion_rate"`
	}

	overview.Period.From = from.Format("2006-01-02")
	overview.Period.To = to.Format("2006-01-02")

	// Base query for earnings
	baseQuery := database.DB.Model(&delivery.DeliveryAgentEarnings{}).
		Where("delivery_agent_id = ? AND created_at >= ? AND created_at < ?", agentID, from, to)

	// Total earnings
	baseQuery.Select("COALESCE(SUM(amount), 0)").Scan(&overview.TotalEarnings)

	// By type
	typeStats := make(map[string]float64)
	earningTypes := []string{"delivery_fee", "tip", "bonus", "penalty", "surge", "referral", "salary", "adjustment"}
	for _, t := range earningTypes {
		var sum float64
		database.DB.Model(&delivery.DeliveryAgentEarnings{}).
			Where("delivery_agent_id = ? AND type = ? AND created_at >= ? AND created_at < ?",
				agentID, t, from, to).
			Select("COALESCE(SUM(amount), 0)").Scan(&sum)
		typeStats[t] = sum
	}

	overview.DeliveryFees = typeStats["delivery_fee"]
	overview.Tips = typeStats["tip"]
	overview.Bonuses = typeStats["bonus"]
	overview.Penalties = typeStats["penalty"]
	overview.SurgeEarnings = typeStats["surge"]

	// Net earnings (excluding penalties)
	overview.NetEarnings = overview.TotalEarnings - typeStats["penalty"]

	// Delivery stats
	var agent users.DeliveryAgent
	if err := database.DB.First(&agent, middleware.GetUserID(c)).Error; err == nil {
		// Completed deliveries
		database.DB.Model(&delivery.DeliveryCall{}).
			Where("driver_id = ? AND status = ? AND created_at >= ? AND created_at < ?",
				middleware.GetUserID(c), delivery.DeliveryCallStatusCompleted, from, to).
			Count(&overview.CompletedDeliveries)

		// Total deliveries assigned
		database.DB.Model(&delivery.DeliveryCall{}).
			Where("driver_id = ? AND created_at >= ? AND created_at < ?",
				middleware.GetUserID(c), from, to).
			Count(&overview.TotalDeliveries)

		// Failed deliveries
		database.DB.Model(&delivery.DeliveryCall{}).
			Where("driver_id = ? AND status = ? AND created_at >= ? AND created_at < ?",
				middleware.GetUserID(c), delivery.DeliveryCallStatusFailed, from, to).
			Count(&overview.FailedDeliveries)
	}

	// Completion rate
	if overview.TotalDeliveries > 0 {
		overview.CompletionRate = float64(overview.CompletedDeliveries) / float64(overview.TotalDeliveries) * 100
	}

	// Average earnings per delivery
	if overview.CompletedDeliveries > 0 {
		overview.AvgEarningsPerDelivery = overview.TotalEarnings / float64(overview.CompletedDeliveries)
	}

	// Available balance (earnings with status = available)
	database.DB.Model(&delivery.DeliveryAgentEarnings{}).
		Where("delivery_agent_id = ? AND status = ?", middleware.GetUserID(c), "available").
		Select("COALESCE(SUM(amount), 0)").Scan(&overview.AvailableBalance)

	// Pending balance (earnings with status = pending)
	database.DB.Model(&delivery.DeliveryAgentEarnings{}).
		Where("delivery_agent_id = ? AND status IN ?", middleware.GetUserID(c), []string{"pending", "pending_payout"}).
		Select("COALESCE(SUM(amount), 0)").Scan(&overview.PendingBalance)

	// Total paid out
	database.DB.Model(&delivery.DeliveryAgentEarnings{}).
		Where("delivery_agent_id = ? AND status = ?", middleware.GetUserID(c), "paid_out").
		Select("COALESCE(SUM(amount), 0)").Scan(&overview.TotalPaidOut)

	c.JSON(http.StatusOK, gin.H{"data": overview})
}

// DeliveryAgentEarningsList returns paginated earnings list
func DeliveryAgentEarningsList(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	q := database.DB.Model(&delivery.DeliveryAgentEarnings{}).Where("delivery_agent_id = ?", agentID)

	// Filters
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if eType := strings.TrimSpace(c.Query("type")); eType != "" {
		q = q.Where("type = ?", eType)
	}

	// Date range
	fromStr := strings.TrimSpace(c.Query("from"))
	toStr := strings.TrimSpace(c.Query("to"))

	var from, to time.Time
	var err error
	if fromStr != "" {
		from, err = time.Parse("2006-01-02", fromStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date"})
			return
		}
	} else {
		from = time.Now().AddDate(0, 0, -30)
	}
	if toStr != "" {
		to, err = time.Parse("2006-01-02", toStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date"})
			return
		}
		to = to.Add(24 * time.Hour)
	} else {
		to = time.Now()
	}

	if fromStr != "" {
		q = q.Where("created_at >= ?", from)
	}
	if toStr != "" {
		q = q.Where("created_at < ?", to)
	}

	q = q.Preload("DeliveryCall").Order("created_at DESC")

	utils.RespondPaginated[delivery.DeliveryAgentEarnings](c, q, "type", "amount", "status", "created_at")
}

// DeliveryAgentEarningsBreakdown returns earnings breakdown by type
func DeliveryAgentEarningsBreakdown(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	fromStr := strings.TrimSpace(c.Query("from"))
	toStr := strings.TrimSpace(c.Query("to"))

	var from, to time.Time
	var err error
	now := time.Now().UTC()

	if fromStr != "" {
		from, err = time.Parse("2006-01-02", fromStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date"})
			return
		}
	} else {
		from = now.AddDate(0, 0, -30)
	}
	if toStr != "" {
		to, err = time.Parse("2006-01-02", toStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date"})
			return
		}
		to = to.Add(24 * time.Hour)
	} else {
		to = now
	}

	type BreakdownItem struct {
		Type        string  `json:"type"`
		Count       int64   `json:"count"`
		TotalAmount float64 `json:"total_amount"`
		AvgAmount   float64 `json:"avg_amount"`
	}

	var breakdown []BreakdownItem
	earningTypes := []string{"delivery_fee", "tip", "bonus", "penalty", "surge", "referral", "salary", "adjustment"}

	for _, t := range earningTypes {
		var count int64
		var totalAmount float64
		database.DB.Model(&delivery.DeliveryAgentEarnings{}).
			Where("delivery_agent_id = ? AND type = ? AND created_at >= ? AND created_at < ?",
				agentID, t, from, to).
			Count(&count)
		database.DB.Model(&delivery.DeliveryAgentEarnings{}).
			Where("delivery_agent_id = ? AND type = ? AND created_at >= ? AND created_at < ?",
				agentID, t, from, to).
			Select("COALESCE(SUM(amount), 0)").Scan(&totalAmount)

		if count > 0 {
			breakdown = append(breakdown, BreakdownItem{
				Type:        t,
				Count:       count,
				TotalAmount: totalAmount,
				AvgAmount:   totalAmount / float64(count),
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": breakdown})
}

// ---------------------------------------------------------------
// Payouts
// ---------------------------------------------------------------

// DeliveryAgentPayoutRequest creates a payout request
func DeliveryAgentPayoutRequest(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	var req struct {
		RequestedAmount float64                `json:"requested_amount" form:"requested_amount" binding:"required,gt=0"`
		Method          string                 `json:"method" form:"method" binding:"required"` // bank_transfer, card, wallet, cash
		AccountDetails  map[string]interface{} `json:"account_details,omitempty" form:"account_details"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	tx := database.DB.Begin()
	if tx.Error != nil {
		utils.InternalError(c, tx.Error)
		return
	}
	var earnings []delivery.DeliveryAgentEarnings
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("delivery_agent_id = ? AND status = ?", agentID, "available").Order("id ASC").Find(&earnings).Error; err != nil {
		tx.Rollback()
		utils.InternalError(c, err)
		return
	}
	available := 0.0
	for _, earning := range earnings {
		available += earning.Amount
	}

	if req.RequestedAmount > available {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"error": "requested amount exceeds available balance"})
		return
	}
	// The ledger stores whole earning entries, so reserve the full available
	// balance until partial-allocation records are introduced.
	if len(earnings) == 0 || req.RequestedAmount-available > 0.005 || available-req.RequestedAmount > 0.005 {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"error": "payout requests must cover the full available balance"})
		return
	}

	// Calculate fee (example: 1% fee, min 1 TMT)
	feeAmount := req.RequestedAmount * 0.01
	if feeAmount < 1 {
		feeAmount = 1
	}
	if feeAmount > req.RequestedAmount {
		feeAmount = req.RequestedAmount
	}
	netAmount := req.RequestedAmount - feeAmount
	if netAmount <= 0 {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"error": "payout amount is too small after fees"})
		return
	}

	payout := delivery.DeliveryAgentPayout{
		DeliveryAgentID: agentID,
		RequestedAmount: req.RequestedAmount,
		FeeAmount:       feeAmount,
		NetAmount:       netAmount,
		Method:          req.Method,
		AccountDetails:  datatypes.NewJSONType(req.AccountDetails),
		Status:          "pending",
	}

	if err := tx.Create(&payout).Error; err != nil {
		tx.Rollback()
		utils.InternalError(c, err)
		return
	}

	// Link available earnings to this payout
	if err := tx.Model(&delivery.DeliveryAgentEarnings{}).
		Where("delivery_agent_id = ? AND status = ?", agentID, "available").
		Updates(map[string]interface{}{"status": "pending_payout", "payout_id": payout.ID}).Error; err != nil {
		tx.Rollback()
		utils.InternalError(c, err)
		return
	}
	if err := tx.Commit().Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("DeliveryAgent").First(&payout, payout.ID)
	c.JSON(http.StatusCreated, gin.H{"message": "payout requested", "data": payout})
}

// DeliveryAgentPayoutList returns payout history
func DeliveryAgentPayoutList(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	q := database.DB.Model(&delivery.DeliveryAgentPayout{}).Where("delivery_agent_id = ?", agentID)

	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}

	utils.RespondPaginated[delivery.DeliveryAgentPayout](c, q, "requested_amount", "status", "created_at")
}

// DeliveryAgentPayoutGet returns a single payout
func DeliveryAgentPayoutGet(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	var payout delivery.DeliveryAgentPayout
	if err := database.DB.Where("delivery_agent_id = ?", agentID).
		First(&payout, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "payout not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": payout})
}

// DeliveryAgentPayoutCancel cancels a pending payout
func DeliveryAgentPayoutCancel(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	var payout delivery.DeliveryAgentPayout
	if err := database.DB.Where("delivery_agent_id = ?", agentID).
		First(&payout, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "payout not found"})
		return
	}

	if !payout.CanCancel() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payout cannot be cancelled in current status"})
		return
	}

	tx := database.DB.Begin()
	if tx.Error != nil {
		utils.InternalError(c, tx.Error)
		return
	}
	var locked delivery.DeliveryAgentPayout
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("delivery_agent_id = ?", agentID).First(&locked, payout.ID).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"error": "payout not found"})
		return
	}
	if !locked.CanCancel() {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "payout cannot be cancelled in current status"})
		return
	}
	if err := tx.Model(&delivery.DeliveryAgentEarnings{}).
		Where("delivery_agent_id = ? AND payout_id = ? AND status = ?", agentID, locked.ID, "pending_payout").
		Updates(map[string]interface{}{"status": "available", "payout_id": nil}).Error; err != nil {
		tx.Rollback()
		utils.InternalError(c, err)
		return
	}
	locked.Status = "cancelled"
	if err := tx.Save(&locked).Error; err != nil {
		tx.Rollback()
		utils.InternalError(c, err)
		return
	}
	if err := tx.Commit().Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	payout = locked

	c.JSON(http.StatusOK, gin.H{"message": "payout cancelled", "data": payout})
}
