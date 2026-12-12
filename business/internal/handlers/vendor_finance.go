package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Vendor Finance: Earnings, Transactions & Payouts
// ---------------------------------------------------------------

// VendorEarningsSummary returns aggregate earnings figures for the authenticated vendor.
func VendorEarningsSummary(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var pending, payable, paid, total, commission float64
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND status = ?", businessID, vendors.VendorEarningPending).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&pending)
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND status = ?", businessID, vendors.VendorEarningPayable).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&payable)
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND status = ?", businessID, vendors.VendorEarningPaid).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&paid)
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ?", businessID).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&total)
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ?", businessID).
		Select("COALESCE(SUM(commission_amount), 0)").Scan(&commission)

	c.JSON(http.StatusOK, gin.H{"data": vendors.VendorEarningSummary{
		PendingAmount:   pending,
		PayableAmount:   payable,
		PaidAmount:      paid,
		TotalEarned:     total,
		TotalCommission: commission,
	}})
}

// VendorEarningsList returns the earning ledger entries for the authenticated vendor.
func VendorEarningsList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&vendors.VendorEarning{}).Where("business_id = ?", businessID)

	t := strings.TrimSpace(c.Query("type"))
	if t != "" {
		q = q.Where("type = ?", vendors.VendorEarningType(t))
	}
	s := strings.TrimSpace(c.Query("status"))
	if s != "" {
		q = q.Where("status = ?", vendors.VendorEarningStatus(s))
	}

	utils.RespondPaginated[vendors.VendorEarning](c, q, "occurred_at", "net_amount", "gross_amount")
}

// VendorPayoutCreate requests a withdrawal from the vendor's payable earnings.
func VendorPayoutCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorPayoutCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify sufficient payable balance
	var payable float64
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND status = ?", businessID, vendors.VendorEarningPayable).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&payable)
	if req.RequestedAmount > payable {
		c.JSON(http.StatusBadRequest, gin.H{"error": "insufficient payable balance", "available": payable})
		return
	}

	payout := vendors.VendorPayout{
		BusinessID:      businessID,
		RequestedAmount: req.RequestedAmount,
		FeeAmount:       req.FeeAmount,
		NetAmount:       req.RequestedAmount - req.FeeAmount,
		Method:          req.Method,
		AccountTitle:    req.AccountTitle,
		AccountNumber:   req.AccountNumber,
		BankName:        req.BankName,
		Branch:          req.Branch,
		SWIFT:           req.SWIFT,
		IBAN:            req.IBAN,
		WalletID:        req.WalletID,
		PhoneNumber:     req.PhoneNumber,
		Status:          vendors.VendorPayoutPending,
		CurrencyCode:    "TMT",
	}

	if err := database.DB.Create(&payout).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "payout requested", "data": payout})
}

// VendorPayoutList returns payout requests for the authenticated vendor.
func VendorPayoutList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&vendors.VendorPayout{}).Where("business_id = ?", businessID)
	s := strings.TrimSpace(c.Query("status"))
	if s != "" {
		q = q.Where("status = ?", vendors.VendorPayoutStatus(s))
	}

	utils.RespondPaginated[vendors.VendorPayout](c, q, "requested_at", "requested_amount", "status")
}

// VendorPayoutGet returns a single payout owned by the authenticated vendor.
func VendorPayoutGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var p vendors.VendorPayout
	if err := database.DB.Preload("Earnings").Where("business_id = ?", businessID).
		First(&p, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "payout not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": p})
}

// ---------------------------------------------------------------
// Admin-side payout processing (protected by RequireAdmin)
// These are registered under /admin/vendor/payouts in the router.
// ---------------------------------------------------------------

// AdminVendorPayoutList lists all vendor payouts (admin).
func AdminVendorPayoutList(c *gin.Context) {
	q := database.DB.Model(&vendors.VendorPayout{})
	s := strings.TrimSpace(c.Query("status"))
	if s != "" {
		q = q.Where("status = ?", vendors.VendorPayoutStatus(s))
	}
	utils.RespondPaginated[vendors.VendorPayout](c, q, "requested_at", "requested_amount", "status")
}

// AdminVendorPayoutProcess approves/rejects/processes a vendor payout (admin).
func AdminVendorPayoutProcess(c *gin.Context) {
	var req vendors.VendorPayoutProcessRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	valid := map[vendors.VendorPayoutStatus]bool{
		vendors.VendorPayoutApproved:   true,
		vendors.VendorPayoutProcessing: true,
		vendors.VendorPayoutCompleted:  true,
		vendors.VendorPayoutFailed:     true,
		vendors.VendorPayoutCancelled:  true,
	}
	if !valid[req.Status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payout status"})
		return
	}

	var p vendors.VendorPayout
	if err := database.DB.First(&p, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "payout not found"})
		return
	}

	updates := map[string]any{
		"status":         req.Status,
		"approved_by":    middleware.GetUserID(c),
		"admin_note":     req.AdminNote,
		"reference":      req.Reference,
		"failure_reason": req.FailureReason,
	}
	now := ptrTime()
	switch req.Status {
	case vendors.VendorPayoutApproved:
		updates["approved_at"] = now
	case vendors.VendorPayoutProcessing:
		updates["processed_at"] = now
	case vendors.VendorPayoutCompleted:
		updates["completed_at"] = now
	}

	if err := database.DB.Model(&p).Updates(updates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "payout updated", "data": p})
}
