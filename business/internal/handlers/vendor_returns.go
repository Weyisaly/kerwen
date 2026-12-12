package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Vendor Return / Refund Management
// ---------------------------------------------------------------

// VendorReturnList returns return requests for the authenticated vendor's orders.
func VendorReturnList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&vendors.ReturnRequest{}).Where("business_id = ?", businessID)

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", vendors.ReturnStatus(status))
	}
	reason := strings.TrimSpace(c.Query("reason"))
	if reason != "" {
		q = q.Where("reason = ?", vendors.ReturnReason(reason))
	}

	utils.RespondPaginated[vendors.ReturnRequest](c, q, "created_at", "status", "reason")
}

// VendorReturnGet returns a single return request for one of the vendor's orders.
func VendorReturnGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var ret vendors.ReturnRequest
	if err := database.DB.Where("business_id = ?", businessID).
		First(&ret, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "return request not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": ret})
}

// VendorReturnResolve approves or rejects a return request.
func VendorReturnResolve(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type resolveReq struct {
		Status        vendors.ReturnStatus `json:"status" binding:"required"` // APPROVED or REJECTED
		RefundAmount  *float64             `json:"refund_amount,omitempty" form:"refund_amount"`
		MerchantReply string               `json:"merchant_reply,omitempty" form:"merchant_reply"`
	}
	var req resolveReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Status != vendors.ReturnStatusApproved && req.Status != vendors.ReturnStatusRejected {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status must be APPROVED or REJECTED"})
		return
	}

	var ret vendors.ReturnRequest
	if err := database.DB.Where("business_id = ?", businessID).
		First(&ret, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "return request not found"})
		return
	}

	now := time.Now().UTC()
	updates := map[string]any{
		"status":         req.Status,
		"resolved_at":    &now,
		"merchant_reply": req.MerchantReply,
	}
	if req.RefundAmount != nil {
		updates["refund_amount"] = *req.RefundAmount
	}

	if err := database.DB.Model(&ret).Updates(updates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "return resolved", "data": ret})
}
