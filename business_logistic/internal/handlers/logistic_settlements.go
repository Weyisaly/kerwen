package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"gorm.io/datatypes"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Logistics Settlements & Payouts
// ---------------------------------------------------------------

// LogisticSettlementList returns the logistics business's settlements with filtering and pagination.
func LogisticSettlementList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&logistics.LogisticsSettlement{}).Where("business_id = ?", businessID)

	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", logistics.SettlementStatus(status))
	}
	if driverID := strings.TrimSpace(c.Query("driver_id")); driverID != "" {
		q = q.Where("driver_id = ?", driverID)
	}
	if sType := strings.TrimSpace(c.Query("type")); sType != "" {
		q = q.Where("type = ?", logistics.SettlementType(sType))
	}

	// Date range
	if fromStr := strings.TrimSpace(c.Query("from")); fromStr != "" {
		if t, err := time.Parse("2006-01-02", fromStr); err == nil {
			q = q.Where("period_start >= ?", t)
		}
	}
	if toStr := strings.TrimSpace(c.Query("to")); toStr != "" {
		if t, err := time.Parse("2006-01-02", toStr); err == nil {
			q = q.Where("period_end <= ?", t.Add(24*time.Hour))
		}
	}

	q = q.Preload("Driver").Preload("Approver").Order("period_start DESC")

	utils.RespondPaginated[logistics.LogisticsSettlement](c, q, "type", "status", "net_payout", "created_at")
}

// LogisticSettlementGet returns a single settlement with details.
func LogisticSettlementGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var settlement logistics.LogisticsSettlement
	if err := database.DB.
		Preload("Driver").
		Preload("Approver").
		Where("business_id = ?", businessID).
		First(&settlement, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "settlement not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": settlement})
}

// LogisticSettlementGenerate generates a settlement for a driver and period.
func LogisticSettlementGenerate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		DriverID    uint   `json:"driver_id" form:"driver_id" binding:"required"`
		Type        string `json:"type" form:"type" binding:"required"`                 // DAILY, WEEKLY, BIWEEKLY, MONTHLY
		PeriodStart string `json:"period_start" form:"period_start" binding:"required"` // YYYY-MM-DD
		PeriodEnd   string `json:"period_end" form:"period_end" binding:"required"`     // YYYY-MM-DD
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify driver
	var driver users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, req.DriverID).First(&driver).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	periodStart, err := time.Parse("2006-01-02", req.PeriodStart)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid period_start format (YYYY-MM-DD)"})
		return
	}
	periodEnd, err := time.Parse("2006-01-02", req.PeriodEnd)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid period_end format (YYYY-MM-DD)"})
		return
	}
	periodEnd = periodEnd.Add(24 * time.Hour) // Include end date

	// Check if settlement already exists
	var existing logistics.LogisticsSettlement
	if err := database.DB.Where("business_id = ? AND driver_id = ? AND period_start = ? AND period_end = ?",
		businessID, req.DriverID, periodStart, periodEnd.Add(-24*time.Hour)).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "settlement already exists for this period", "data": existing})
		return
	}

	// Calculate settlement data
	var calls []delivery.DeliveryCall
	database.DB.Where("business_id = ? AND driver_id = ? AND created_at >= ? AND created_at < ?",
		businessID, req.DriverID, periodStart, periodEnd).Find(&calls)

	var settlement logistics.LogisticsSettlement
	settlement.BusinessID = businessID
	settlement.DriverID = req.DriverID
	settlement.Type = logistics.SettlementType(req.Type)
	settlement.PeriodStart = periodStart
	settlement.PeriodEnd = periodEnd.Add(-24 * time.Hour)

	for _, call := range calls {
		settlement.TotalDeliveries++
		settlement.TotalDistanceKm += call.DistanceKm
		settlement.TotalWeightKg += call.WeightKg

		switch call.Status {
		case delivery.DeliveryCallStatusCompleted:
			settlement.CompletedDeliveries++
			settlement.GrossEarnings += call.DeliveryFee
			settlement.PlatformCommission += call.PlatformCommission
			settlement.CashCollected += call.CashCollectedFromCustomer
		case delivery.DeliveryCallStatusFailed:
			settlement.FailedDeliveries++
		case delivery.DeliveryCallStatusCancelled:
			settlement.CancelledDeliveries++
		}
	}

	// Calculate net payout
	settlement.CalculateNetPayout()
	settlement.Status = logistics.SettlementStatusDraft

	if err := database.DB.Create(&settlement).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Driver").First(&settlement, settlement.ID)
	c.JSON(http.StatusCreated, gin.H{"message": "settlement generated", "data": settlement})
}

// LogisticSettlementApprove approves a settlement for payout.
func LogisticSettlementApprove(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var settlement logistics.LogisticsSettlement
	if err := database.DB.Where("business_id = ?", businessID).
		First(&settlement, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "settlement not found"})
		return
	}

	if settlement.Status != logistics.SettlementStatusDraft && settlement.Status != logistics.SettlementStatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": "settlement cannot be approved in current status"})
		return
	}

	now := time.Now().UTC()
	settlement.Status = logistics.SettlementStatusApproved
	settlement.ApprovedAt = &now
	// settlement.ApprovedBy = &businessID // Would need admin ID

	if err := database.DB.Save(&settlement).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "settlement approved", "data": settlement})
}

// LogisticSettlementPayout initiates payout for an approved settlement.
func LogisticSettlementPayout(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		Method        string `json:"method" form:"method" binding:"required"` // BANK_TRANSFER, CASH, WALLET, CARD
		Reference     string `json:"reference,omitempty" form:"reference"`
		AccountTitle  string `json:"account_title,omitempty" form:"account_title"`
		AccountNumber string `json:"account_number,omitempty" form:"account_number"`
		BankName      string `json:"bank_name,omitempty" form:"bank_name"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var settlement logistics.LogisticsSettlement
	if err := database.DB.Where("business_id = ?", businessID).
		First(&settlement, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "settlement not found"})
		return
	}

	if settlement.Status != logistics.SettlementStatusApproved {
		c.JSON(http.StatusBadRequest, gin.H{"error": "settlement must be approved before payout"})
		return
	}

	if settlement.NetPayout <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "net payout amount is zero or negative"})
		return
	}

	now := time.Now().UTC()
	settlement.Status = logistics.SettlementStatusPaid
	settlement.PaidAt = &now
	settlement.PayoutMethod = req.Method
	settlement.PayoutReference = req.Reference

	if err := database.DB.Save(&settlement).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// TODO: Integrate with payment gateway for actual payout
	// For now, just mark as paid

	c.JSON(http.StatusOK, gin.H{"message": "payout initiated", "data": settlement})
}

// LogisticSettlementAddAdjustment adds an adjustment to a settlement.
func LogisticSettlementAddAdjustment(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		Type        string  `json:"type" form:"type" binding:"required"` // BONUS, PENALTY, TIP, FUEL, OTHER
		Description string  `json:"description" form:"description" binding:"required"`
		Amount      float64 `json:"amount" form:"amount" binding:"required"`
		ReferenceID *uint   `json:"reference_id,omitempty" form:"reference_id"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var settlement logistics.LogisticsSettlement
	if err := database.DB.Where("business_id = ?", businessID).
		First(&settlement, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "settlement not found"})
		return
	}

	if settlement.Status != logistics.SettlementStatusDraft {
		c.JSON(http.StatusBadRequest, gin.H{"error": "can only add adjustments to draft settlements"})
		return
	}

	adjustment := logistics.AdjustmentDetail{
		Type:        req.Type,
		Description: req.Description,
		Amount:      req.Amount,
		ReferenceID: req.ReferenceID,
		CreatedAt:   time.Now().UTC(),
	}

	// Handle JSONType for AdjustmentDetails
	data := settlement.AdjustmentDetails.Data()
	if data == nil {
		data = []logistics.AdjustmentDetail{}
	}
	data = append(data, adjustment)
	settlement.AdjustmentDetails = datatypes.NewJSONType(data)

	// Recalculate net payout
	settlement.CalculateNetPayout()

	if err := database.DB.Save(&settlement).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "adjustment added", "data": settlement})
}

// LogisticSettlementDriverSummary returns settlement summary for a driver.
func LogisticSettlementDriverSummary(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	driverID := strings.TrimSpace(c.Query("driver_id"))
	if driverID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "driver_id required"})
		return
	}

	// Verify driver
	var driver users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, driverID).First(&driver).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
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
		from = time.Now().AddDate(0, -1, 0)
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

	// Get settlements in range
	var settlements []logistics.LogisticsSettlement
	database.DB.Where("business_id = ? AND driver_id = ? AND period_start >= ? AND period_end <= ?",
		businessID, driverID, from, to).Find(&settlements)

	var totalNetPayout, totalGross, totalCommission, totalAdjustments float64
	for _, s := range settlements {
		totalNetPayout += s.NetPayout
		totalGross += s.GrossEarnings
		totalCommission += s.PlatformCommission
		totalAdjustments += s.BonusAmount + s.TipAmount + s.FuelReimbursement + s.OtherAdjustments - s.PenaltyAmount
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"driver_id":         driver.ID,
			"driver_name":       driver.Name,
			"period_from":       from.Format("2006-01-02"),
			"period_to":         to.Format("2006-01-02"),
			"total_settlements": len(settlements),
			"total_net_payout":  totalNetPayout,
			"total_gross":       totalGross,
			"total_commission":  totalCommission,
			"total_adjustments": totalAdjustments,
		},
	})
}

// LogisticSettlementFinancialSummary returns financial summary for the business.
func LogisticSettlementFinancialSummary(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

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
		from = time.Now().AddDate(0, -1, 0)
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

	var settlements []logistics.LogisticsSettlement
	database.DB.Where("business_id = ? AND period_start >= ? AND period_end <= ?",
		businessID, from, to).Find(&settlements)

	var totalNetPayout, totalGross, totalCommission, totalCashCollected float64
	var totalCompleted, totalFailed, totalDeliveries int
	driverPayouts := make(map[uint]float64)

	for _, s := range settlements {
		totalNetPayout += s.NetPayout
		totalGross += s.GrossEarnings
		totalCommission += s.PlatformCommission
		totalCashCollected += s.CashCollected
		totalCompleted += s.CompletedDeliveries
		totalFailed += s.FailedDeliveries
		totalDeliveries += s.TotalDeliveries
		driverPayouts[s.DriverID] += s.NetPayout
	}

	// Top drivers by payout
	type driverPayout struct {
		DriverID   uint    `json:"driver_id"`
		DriverName string  `json:"driver_name"`
		Payout     float64 `json:"payout"`
	}
	var topDrivers []driverPayout
	for id, payout := range driverPayouts {
		var driver users.DeliveryAgent
		name := "Unknown"
		if err := database.DB.Select("name").First(&driver, id).Error; err == nil {
			name = driver.Name
		}
		topDrivers = append(topDrivers, driverPayout{DriverID: id, DriverName: name, Payout: payout})
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"period_from":          from.Format("2006-01-02"),
			"period_to":            to.Format("2006-01-02"),
			"total_settlements":    len(settlements),
			"total_net_payout":     totalNetPayout,
			"total_gross":          totalGross,
			"total_commission":     totalCommission,
			"total_cash_collected": totalCashCollected,
			"total_deliveries":     totalDeliveries,
			"total_completed":      totalCompleted,
			"total_failed":         totalFailed,
			"platform_margin":      totalCommission,
			"top_drivers":          topDrivers,
		},
	})
}
