package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/feedback"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Review Management
// ---------------------------------------------------------------

// PharmacyReviewList returns reviews for the pharmacy's products.
func PharmacyReviewList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&feedback.Review{}).
		Joins("JOIN products ON products.id = reviews.product_id").
		Where("products.business_id = ?", businessID)

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		switch status {
		case "approved":
			q = q.Where("is_approved = ? AND is_verified = ?", true, true)
		case "pending":
			q = q.Where("is_approved = ?", false)
		case "rejected":
			q = q.Where("is_approved = ? AND is_verified = ?", false, true)
		}
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("title ILIKE ? OR comment ILIKE ? OR customer_name ILIKE ?", like, like, like)
	}

	q = q.Preload("Product").Order("created_at DESC")

	utils.RespondPaginated[feedback.Review](c, q, "rating", "title", "created_at")
}

// PharmacyReviewGet returns a single review for the pharmacy's product.
func PharmacyReviewGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var review feedback.Review
	if err := database.DB.
		Preload("Product").
		Joins("JOIN products ON products.id = reviews.product_id").
		Where("products.business_id = ?", businessID).
		First(&review, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "review not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": review})
}

// PharmacyReviewReply replies to a customer review.
func PharmacyReviewReply(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorReviewReplyRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var review feedback.Review
	if err := database.DB.
		Joins("JOIN products ON products.id = reviews.product_id").
		Where("products.business_id = ?", businessID).
		First(&review, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "review not found"})
		return
	}

	review.ReplyComment = req.ReplyComment
	now := time.Now().UTC()
	review.RepliedAt = &now

	if err := database.DB.Save(&review).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "reply added", "data": review})
}

// PharmacyReviewModerate moderates a review (approve/reject).
func PharmacyReviewModerate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type moderateReq struct {
		IsApproved   bool   `json:"is_approved" binding:"required"`
		RejectReason string `json:"reject_reason,omitempty"`
	}
	var req moderateReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var review feedback.Review
	if err := database.DB.
		Joins("JOIN products ON products.id = reviews.product_id").
		Where("products.business_id = ?", businessID).
		First(&review, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "review not found"})
		return
	}

	review.IsApproved = req.IsApproved
	if !req.IsApproved && req.RejectReason != "" {
		review.ReportReason = req.RejectReason
	}

	if err := database.DB.Save(&review).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "review moderated", "data": review})
}

// PharmacyReviewStats returns aggregated review statistics for the pharmacy.
func PharmacyReviewStats(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var stats vendors.VendorReviewStats
	var total, approved int64

	// Total reviews
	database.DB.Model(&feedback.Review{}).
		Joins("JOIN products ON products.id = reviews.product_id").
		Where("products.business_id = ?", businessID).
		Count(&total)

	// Approved reviews
	database.DB.Model(&feedback.Review{}).
		Joins("JOIN products ON products.id = reviews.product_id").
		Where("products.business_id = ? AND is_approved = ? AND is_verified = ?", businessID, true, true).
		Count(&approved)

	stats.TotalReviews = int(total)
	stats.ApprovedReviews = int(approved)

	// Average rating (approved only)
	database.DB.Model(&feedback.Review{}).
		Joins("JOIN products ON products.id = reviews.product_id").
		Where("products.business_id = ? AND is_approved = ? AND is_verified = ?", businessID, true, true).
		Select("COALESCE(AVG(rating), 0)").Scan(&stats.AverageRating)

	c.JSON(http.StatusOK, gin.H{"data": stats})
}
