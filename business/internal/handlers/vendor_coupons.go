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
// Vendor Coupons & Promotions
// ---------------------------------------------------------------

// VendorCouponList returns the authenticated vendor's coupons.
func VendorCouponList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&vendors.VendorCoupon{}).Where("business_id = ?", businessID)
	s := strings.TrimSpace(c.Query("status"))
	if s != "" {
		q = q.Where("status = ?", vendors.VendorCouponStatus(s))
	}
	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("status = ?", mapCouponActive(raw))
	}
	now := time.Now().UTC()
	if raw := strings.TrimSpace(c.Query("valid_now")); raw == "true" {
		q = q.Where("status = ? AND (starts_at IS NULL OR starts_at <= ?) AND (expires_at IS NULL OR expires_at > ?)",
			vendors.VendorCouponActive, now, now)
	}

	utils.RespondPaginated[vendors.VendorCoupon](c, q, "name", "value", "usage_count", "created_at")
}

func mapCouponActive(raw string) vendors.VendorCouponStatus {
	if raw == "true" || raw == "1" {
		return vendors.VendorCouponActive
	}
	return vendors.VendorCouponInactive
}

// VendorCouponCreate creates a new coupon for the authenticated vendor.
func VendorCouponCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorCouponCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Unique coupon code per business
	var existing vendors.VendorCoupon
	if err := database.DB.Where("business_id = ? AND coupon_code = ?", businessID, req.CouponCode).
		First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "coupon code already exists"})
		return
	}

	coupon := vendors.VendorCoupon{
		BusinessID:           businessID,
		CouponCode:           req.CouponCode,
		Name:                 req.Name,
		Description:          req.Description,
		Type:                 req.Type,
		Value:                req.Value,
		MaxDiscountAmount:    req.MaxDiscountAmount,
		MinOrderAmount:       req.MinOrderAmount,
		AppliesToAllProducts: req.AppliesToAllProducts,
		ProductIDs:           req.ProductIDs,
		CategoryIDs:          req.CategoryIDs,
		IsB2BOnly:            req.IsB2BOnly,
		NewCustomersOnly:     req.NewCustomersOnly,
		UsageLimit:           req.UsageLimit,
		UsageLimitPerUser:    req.UsageLimitPerUser,
		StartsAt:             req.StartsAt,
		ExpiresAt:            req.ExpiresAt,
		Status:               vendors.VendorCouponActive,
	}

	if err := database.DB.Create(&coupon).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "coupon created", "data": coupon})
}

// VendorCouponGet returns a single coupon owned by the authenticated vendor.
func VendorCouponGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var coupon vendors.VendorCoupon
	if err := database.DB.Where("business_id = ?", businessID).
		First(&coupon, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "coupon not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": coupon})
}

// VendorCouponUpdate updates a coupon owned by the authenticated vendor.
func VendorCouponUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var coupon vendors.VendorCoupon
	if err := database.DB.Where("business_id = ?", businessID).
		First(&coupon, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "coupon not found"})
		return
	}

	var req vendors.VendorCouponUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Type != nil {
		updates["type"] = *req.Type
	}
	if req.Value != nil {
		updates["value"] = *req.Value
	}
	if req.MaxDiscountAmount != nil {
		updates["max_discount_amount"] = req.MaxDiscountAmount
	}
	if req.MinOrderAmount != nil {
		updates["min_order_amount"] = *req.MinOrderAmount
	}
	if req.AppliesToAllProducts != nil {
		updates["applies_to_all_products"] = *req.AppliesToAllProducts
	}
	if req.ProductIDs != nil {
		updates["product_ids"] = req.ProductIDs
	}
	if req.CategoryIDs != nil {
		updates["category_ids"] = req.CategoryIDs
	}
	if req.IsB2BOnly != nil {
		updates["is_b2b_only"] = *req.IsB2BOnly
	}
	if req.NewCustomersOnly != nil {
		updates["new_customers_only"] = *req.NewCustomersOnly
	}
	if req.UsageLimit != nil {
		updates["usage_limit"] = *req.UsageLimit
	}
	if req.UsageLimitPerUser != nil {
		updates["usage_limit_per_user"] = *req.UsageLimitPerUser
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if req.StartsAt != nil {
		updates["starts_at"] = req.StartsAt
	}
	if req.ExpiresAt != nil {
		updates["expires_at"] = req.ExpiresAt
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&coupon).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.First(&coupon, coupon.ID)
	c.JSON(http.StatusOK, gin.H{"message": "coupon updated", "data": coupon})
}

// VendorCouponDelete soft-deletes a coupon owned by the authenticated vendor.
func VendorCouponDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var coupon vendors.VendorCoupon
	if err := database.DB.Where("business_id = ?", businessID).
		First(&coupon, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "coupon not found"})
		return
	}

	if err := database.DB.Delete(&coupon).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "coupon deleted"})
}

// VendorCouponUsage returns redemption statistics for the vendor's coupons.
func VendorCouponUsage(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var coupons []vendors.VendorCoupon
	if err := database.DB.Where("business_id = ?", businessID).
		Find(&coupons).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	type usageItem struct {
		CouponCode string  `json:"coupon_code"`
		Name       string  `json:"name"`
		Uses       int     `json:"uses"`
		Limit      int     `json:"limit"`
		Discount   float64 `json:"discount"`
	}
	items := make([]usageItem, 0, len(coupons))
	for _, c := range coupons {
		items = append(items, usageItem{
			CouponCode: c.CouponCode,
			Name:       c.Name,
			Uses:       c.UsageCount,
			Limit:      c.UsageLimit,
			Discount:   c.Value,
		})
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}
