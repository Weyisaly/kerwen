package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Vendor Order Claims / Disputes Management
// ---------------------------------------------------------------

// VendorClaimList returns order claims for the authenticated vendor's orders.
func VendorClaimList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&orders.OrderClaim{}).
		Joins("JOIN orders ON orders.id = order_claims.order_id").
		Where("orders.business_id = ?", businessID)

	kind := strings.TrimSpace(c.Query("kind"))
	if kind != "" {
		q = q.Where("kind = ?", kind)
	}
	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", status)
	}

	utils.RespondPaginated[orders.OrderClaim](c, q, "created_at", "status", "kind")
}

// VendorClaimGet returns a single claim for one of the vendor's orders.
func VendorClaimGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var claim orders.OrderClaim
	if err := database.DB.
		Joins("JOIN orders ON orders.id = order_claims.order_id").
		Where("orders.business_id = ?", businessID).
		First(&claim, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "claim not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": claim})
}

// VendorClaimRespond allows the vendor to reply to a customer claim.
func VendorClaimRespond(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type respondReq struct {
		MerchantReply string `json:"merchant_reply" form:"merchant_reply" binding:"required"`
	}
	var req respondReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var claim orders.OrderClaim
	if err := database.DB.
		Joins("JOIN orders ON orders.id = order_claims.order_id").
		Where("orders.business_id = ?", businessID).
		First(&claim, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "claim not found"})
		return
	}

	if err := database.DB.Model(&claim).Update("merchant_reply", req.MerchantReply).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "reply posted", "data": claim})
}

// VendorClaimResolve resolves a claim (approve or reject).
func VendorClaimResolve(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type resolveReq struct {
		Status string   `json:"status" binding:"required"` // APPROVED or REJECTED
		Amount *float64 `json:"amount,omitempty" form:"amount"`
	}
	var req resolveReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Status != "APPROVED" && req.Status != "REJECTED" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status must be APPROVED or REJECTED"})
		return
	}

	var claim orders.OrderClaim
	if err := database.DB.
		Joins("JOIN orders ON orders.id = order_claims.order_id").
		Where("orders.business_id = ?", businessID).
		First(&claim, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "claim not found"})
		return
	}

	now := time.Now().UTC()
	updates := map[string]any{
		"status":      req.Status,
		"resolved_at": &now,
	}
	if req.Amount != nil {
		updates["amount"] = *req.Amount
	}

	if err := database.DB.Model(&claim).Updates(updates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "claim resolved", "data": claim})
}
