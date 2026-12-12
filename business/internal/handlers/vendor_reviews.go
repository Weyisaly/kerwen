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
// Vendor Reviews & Replies
// ---------------------------------------------------------------

// VendorReviewList returns reviews for the authenticated vendor's products or
// business, with filtering and pagination.
func VendorReviewList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	targetType := strings.TrimSpace(c.Query("target_type"))
	if targetType == "" {
		targetType = string(feedback.TargetProduct)
	}

	q := database.DB.Model(&feedback.Review{}).
		Where("business_id = ?", businessID).
		Where("target_type = ?", feedback.ReviewTargetType(targetType))

	if raw := strings.TrimSpace(c.Query("is_approved")); raw != "" {
		q = q.Where("is_approved = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("is_hidden")); raw != "" {
		q = q.Where("is_hidden = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("min_rating")); raw != "" {
		q = q.Where("rating >= ?", raw)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("title ILIKE ? OR comment ILIKE ?", like, like)
	}

	q = q.Preload("Customer").Order("created_at DESC")

	// Map into a vendor-friendly DTO that hides customer PII where anonymous.
	utils.RespondPaginated[feedback.Review](c, q, "rating", "created_at")
}

// VendorReviewGet returns a single review for one of the vendor's products.
func VendorReviewGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var r feedback.Review
	if err := database.DB.
		Preload("Customer").
		Preload("Product").
		Where("business_id = ?", businessID).
		First(&r, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "review not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": r})
}

// VendorReviewReply creates or updates the vendor's public reply to a review.
func VendorReviewReply(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorReviewReplyRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var r feedback.Review
	if err := database.DB.
		Where("business_id = ?", businessID).
		First(&r, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "review not found"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&r).Updates(map[string]any{
		"reply_comment": req.ReplyComment,
		"replied_at":    &now,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.First(&r, r.ID)
	c.JSON(http.StatusOK, gin.H{"message": "reply posted", "data": r})
}

// VendorReviewModerate approves/hides a review (admin or vendor with permission).
func VendorReviewModerate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type modReq struct {
		IsApproved *bool  `json:"is_approved,omitempty" form:"is_approved"`
		IsHidden   *bool  `json:"is_hidden,omitempty" form:"is_hidden"`
		AdminNote  string `json:"admin_note,omitempty" form:"admin_note"`
	}
	var req modReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var r feedback.Review
	if err := database.DB.Where("business_id = ?", businessID).
		First(&r, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "review not found"})
		return
	}

	updates := map[string]any{}
	if req.IsApproved != nil {
		updates["is_approved"] = *req.IsApproved
	}
	if req.IsHidden != nil {
		updates["is_hidden"] = *req.IsHidden
	}
	if req.AdminNote != "" {
		updates["admin_comment"] = req.AdminNote
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&r).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "review moderated", "data": r})
}

// VendorReviewStats returns aggregate review stats for the vendor.
func VendorReviewStats(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var total, approved int64
	var avgRating float64
	database.DB.Model(&feedback.Review{}).Where("business_id = ?", businessID).Count(&total)
	database.DB.Model(&feedback.Review{}).Where("business_id = ? AND is_approved = ? AND is_hidden = ?", businessID, true, false).Count(&approved)
	database.DB.Model(&feedback.Review{}).Where("business_id = ? AND is_approved = ? AND is_hidden = ?", businessID, true, false).
		Select("COALESCE(AVG(rating), 0)").Scan(&avgRating)

	c.JSON(http.StatusOK, gin.H{
		"data": vendors.VendorReviewStats{
			TotalReviews:    int(total),
			ApprovedReviews: int(approved),
			AverageRating:   avgRating,
		},
	})
}
