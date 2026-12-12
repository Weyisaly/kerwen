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
// Pharmacy Finance: Earnings & Payouts
// ---------------------------------------------------------------

// PharmacyEarningsSummary returns aggregated earnings for the pharmacy.
func PharmacyEarningsSummary(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var summary vendors.VendorEarningSummary

	// Pending earnings (orders delivered but not yet payable)
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND status = ?", businessID, vendors.VendorEarningPending).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&summary.PendingAmount)

	// Payable earnings (orders past payout period)
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND status = ?", businessID, vendors.VendorEarningPayable).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&summary.PayableAmount)

	// Paid earnings
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND status = ?", businessID, vendors.VendorEarningPaid).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&summary.PaidAmount)

	// Total earned (all statuses except cancelled)
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND status != ?", businessID, vendors.VendorEarningCancelled).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&summary.TotalEarned)

	// Total commission
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ?", businessID).
		Select("COALESCE(SUM(commission), 0)").Scan(&summary.TotalCommission)

	c.JSON(http.StatusOK, gin.H{"data": summary})
}

// PharmacyEarningsList returns paginated earnings for the pharmacy.
func PharmacyEarningsList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&vendors.VendorEarning{}).Where("business_id = ?", businessID)

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", vendors.VendorEarningStatus(status))
	}

	q = q.Preload("Order").Preload("Payout").Order("created_at DESC")

	utils.RespondPaginated[vendors.VendorEarning](c, q, "net_amount", "status", "created_at")
}

// PharmacyPayoutCreate creates a payout request for the pharmacy.
func PharmacyPayoutCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorPayoutCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify available balance
	var payable float64
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND status = ?", businessID, vendors.VendorEarningPayable).
		Select("COALESCE(SUM(net_amount), 0)").Scan(&payable)

	if req.RequestedAmount > payable {
		c.JSON(http.StatusBadRequest, gin.H{"error": "requested amount exceeds available payable balance"})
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
	}

	if err := database.DB.Create(&payout).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Link payable earnings to this payout
	database.DB.Model(&vendors.VendorEarning{}).
		Where("business_id = ? AND status = ?", businessID, vendors.VendorEarningPayable).
		Update("payout_id", payout.ID).
		Update("status", vendors.VendorEarningPayable) // Keep as payable until admin processes

	c.JSON(http.StatusCreated, gin.H{"message": "payout requested", "data": payout})
}

// PharmacyPayoutList returns the pharmacy's payout requests.
func PharmacyPayoutList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&vendors.VendorPayout{}).Where("business_id = ?", businessID)

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", vendors.VendorPayoutStatus(status))
	}

	q = q.Preload("ProcessedByAdmin").Order("created_at DESC")

	utils.RespondPaginated[vendors.VendorPayout](c, q, "requested_amount", "status", "created_at")
}

// PharmacyPayoutGet returns a single payout request.
func PharmacyPayoutGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var p vendors.VendorPayout
	if err := database.DB.
		Preload("ProcessedByAdmin").
		Where("business_id = ?", businessID).
		First(&p, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "payout not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": p})
}
