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
// Pharmacy Coupon Management
// ---------------------------------------------------------------

// PharmacyCouponList returns the authenticated pharmacy's coupons.
func PharmacyCouponList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&vendors.VendorCoupon{}).Where("business_id = ?", businessID)

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", vendors.VendorCouponStatus(status))
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR coupon_code ILIKE ?", like, like)
	}

	q = q.Order("created_at DESC")

	utils.RespondPaginated[vendors.VendorCoupon](c, q, "name", "coupon_code", "status", "created_at")
}

// PharmacyCouponCreate creates a new coupon for the pharmacy.
func PharmacyCouponCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorCouponCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	coupon := vendors.VendorCoupon{
		BusinessID:           businessID,
		CouponCode:           strings.ToUpper(strings.TrimSpace(req.CouponCode)),
		Name:                 req.Name,
		Description:          req.Description,
		Type:                 req.Type,
		Value:                req.Value,
		MaxDiscount:          req.MaxDiscountAmount,
		MinOrderAmount:       req.MinOrderAmount,
		AppliesToAllProducts: req.AppliesToAllProducts,
		ProductIDs:           req.ProductIDs,
		CategoryIDs:          req.CategoryIDs,
		IsB2BOnly:            req.IsB2BOnly,
		NewCustomersOnly:     req.NewCustomersOnly,
		UsageLimit:           req.UsageLimit,
		UsageLimitPerUser:    req.UsageLimitPerUser,
		Status:               vendors.VendorCouponActive,
		StartsAt:             req.StartsAt,
		ExpiresAt:            req.ExpiresAt,
	}

	if err := database.DB.Create(&coupon).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "coupon created", "data": coupon})
}

// PharmacyCouponGet returns a single coupon owned by the pharmacy.
func PharmacyCouponGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var coupon vendors.VendorCoupon
	if err := database.DB.Where("business_id = ?", businessID).
		First(&coupon, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "coupon not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": coupon})
}

// PharmacyCouponUpdate updates a coupon owned by the pharmacy.
func PharmacyCouponUpdate(c *gin.Context) {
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
		updates["max_discount"] = *req.MaxDiscountAmount
	}
	if req.MinOrderAmount != nil {
		updates["min_order_amount"] = *req.MinOrderAmount
	}
	if req.AppliesToAllProducts != nil {
		updates["applies_to_all_products"] = *req.AppliesToAllProducts
	}
	if len(req.ProductIDs) > 0 {
		updates["product_ids"] = req.ProductIDs
	}
	if len(req.CategoryIDs) > 0 {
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
		updates["starts_at"] = *req.StartsAt
	}
	if req.ExpiresAt != nil {
		updates["expires_at"] = *req.ExpiresAt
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

// PharmacyCouponDelete removes a coupon owned by the pharmacy.
func PharmacyCouponDelete(c *gin.Context) {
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

// PharmacyCouponUsage returns usage statistics for the pharmacy's coupons.
func PharmacyCouponUsage(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var coupons []vendors.VendorCoupon
	database.DB.Where("business_id = ?", businessID).Find(&coupons)

	usage := make([]vendors.CouponUsage, 0, len(coupons))
	for _, coupon := range coupons {
		usage = append(usage, vendors.CouponUsage{
			CouponCode: coupon.CouponCode,
			Uses:       coupon.UsedCount,
			Limit:      coupon.UsageLimit,
			Discount:   0, // Would calculate from order items in production
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": usage})
}
