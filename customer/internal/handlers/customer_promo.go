package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== PROMO CODES ====================

// ValidatePromoCode validates a promo code for the current cart/checkout.
func ValidatePromoCode(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		Code        string  `json:"code" form:"code" binding:"required"`
		OrderAmount float64 `json:"order_amount" form:"order_amount"`
		BusinessIDs []uint  `json:"business_ids" form:"business_ids"`
		CategoryIDs []uint  `json:"category_ids" form:"category_ids"`
		OrderType   string  `json:"order_type" form:"order_type"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	now := time.Now().UTC()

	var promo orders.CustomerPromo
	if err := database.DB.Where("code = ?", strings.ToUpper(req.Code)).First(&promo).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "promo code not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Check if user can use this promo
	canUse, reason := promo.CanUserUse(database.DB, customerID)
	if !canUse {
		c.JSON(http.StatusConflict, gin.H{"error": reason, "code": reason})
		return
	}

	// Full validation
	valid, reason := promo.IsValid(now, customerID, req.OrderAmount, req.BusinessIDs, req.CategoryIDs, req.OrderType)
	if !valid {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": reason, "code": reason})
		return
	}

	// Calculate discount (need cart items for Buy X Get Y)
	// For now, use order amount
	discount := promo.CalculateDiscount(req.OrderAmount, nil, now)

	c.JSON(http.StatusOK, gin.H{
		"valid":         true,
		"promo":         promoToResponse(promo),
		"discount":      discount,
		"discount_type": promo.Type,
	})
}

// ApplyPromoToCheckout applies a validated promo to the checkout.
func ApplyPromoToCheckout(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		Code        string  `json:"code" form:"code" binding:"required"`
		OrderAmount float64 `json:"order_amount" form:"order_amount"`
		BusinessIDs []uint  `json:"business_ids" form:"business_ids"`
		CategoryIDs []uint  `json:"category_ids" form:"category_ids"`
		OrderType   string  `json:"order_type" form:"order_type"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	now := time.Now().UTC()

	var promo orders.CustomerPromo
	if err := database.DB.Where("code = ?", strings.ToUpper(req.Code)).First(&promo).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "promo code not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Validate
	canUse, reason := promo.CanUserUse(database.DB, customerID)
	if !canUse {
		c.JSON(http.StatusConflict, gin.H{"error": reason, "code": reason})
		return
	}

	valid, reason := promo.IsValid(now, customerID, req.OrderAmount, req.BusinessIDs, req.CategoryIDs, req.OrderType)
	if !valid {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": reason, "code": reason})
		return
	}

	discount := promo.CalculateDiscount(req.OrderAmount, nil, now)

	// Record usage
	if err := promo.RecordUsage(database.DB, customerID, 0, discount, req.OrderAmount, map[string]any{
		"business_ids": req.BusinessIDs,
		"category_ids": req.CategoryIDs,
		"order_type":   req.OrderType,
	}); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"applied":       true,
		"promo":         promoToResponse(promo),
		"discount":      discount,
		"discount_type": promo.Type,
	})
}

// GetAvailablePromos returns all active promos for the customer.
func GetAvailablePromos(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	now := time.Now().UTC()

	// Get general active promos
	promos, err := orders.GetActivePromos(database.DB, customerID, now)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	// Get personal promos
	personalPromos, err := orders.GetPersonalPromos(database.DB, customerID, now)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	// Combine and deduplicate
	promoMap := make(map[uint]orders.CustomerPromo)
	for _, p := range promos {
		promoMap[p.ID] = p
	}
	for _, p := range personalPromos {
		promoMap[p.ID] = p
	}

	result := make([]gin.H, 0, len(promoMap))
	for _, p := range promoMap {
		result = append(result, promoToResponse(p))
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// GetPromoDetails returns details of a specific promo.
func GetPromoDetails(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid promo id"})
		return
	}

	var promo orders.CustomerPromo
	if err := database.DB.First(&promo, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "promo not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": promoToResponse(promo)})
}

// ==================== ADMIN PROMO MANAGEMENT ====================

// AdminCreatePromo creates a new promo code (admin only).
func AdminCreatePromo(c *gin.Context) {
	var req orders.CustomerPromo
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate required fields
	if strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	if req.ValidFrom.IsZero() {
		req.ValidFrom = time.Now().UTC()
	}
	if req.ValidTo.IsZero() {
		req.ValidTo = req.ValidFrom.AddDate(0, 1, 0)
	}
	if req.Code == "" {
		req.Code = strings.ToUpper(RandomString(8))
	}

	if err := database.DB.Create(&req).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": promoToResponse(req)})
}

// AdminListPromos lists all promo codes (admin only).
func AdminListPromos(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	status := c.Query("status")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	q := database.DB.Model(&orders.CustomerPromo{}).Order("created_at DESC")

	if status != "" {
		q = q.Where("status = ?", status)
	}

	var total int64
	q.Count(&total)

	var promos []orders.CustomerPromo
	q.Limit(limit).Offset(offset).Find(&promos)

	items := make([]gin.H, 0, len(promos))
	for _, p := range promos {
		items = append(items, promoToResponse(p))
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// AdminUpdatePromo updates a promo code (admin only).
func AdminUpdatePromo(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid promo id"})
		return
	}

	var promo orders.CustomerPromo
	if err := database.DB.First(&promo, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "promo not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	var req orders.CustomerPromo
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Don't allow changing code
	req.Code = promo.Code
	req.ID = promo.ID
	req.CreatedAt = promo.CreatedAt
	req.UsedCount = promo.UsedCount

	if err := database.DB.Model(&promo).Updates(req).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	database.DB.First(&promo, id)
	c.JSON(http.StatusOK, gin.H{"data": promoToResponse(promo)})
}

// AdminDeletePromo deletes a promo code (admin only).
func AdminDeletePromo(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid promo id"})
		return
	}

	if err := database.DB.Delete(&orders.CustomerPromo{}, id).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "promo deleted"})
}

// ==================== RESPONSE HELPERS ====================

func promoToResponse(p orders.CustomerPromo) gin.H {
	return gin.H{
		"id":                   p.ID,
		"code":                 p.Code,
		"name":                 p.Name,
		"description":          p.Description,
		"type":                 string(p.Type),
		"value":                p.Value,
		"max_discount":         p.MaxDiscount,
		"min_order_amount":     p.MinOrderAmount,
		"max_uses_total":       p.MaxUsesTotal,
		"max_uses_per_user":    p.MaxUsesPerUser,
		"used_count":           p.UsedCount,
		"valid_from":           p.ValidFrom,
		"valid_to":             p.ValidTo,
		"target_audience":      string(p.TargetAudience),
		"target_tier":          p.TargetTier,
		"target_business_ids":  p.TargetBusinessIDs.Data(),
		"target_category_ids":  p.TargetCategoryIDs.Data(),
		"exclude_business_ids": p.ExcludeBusinessIDs.Data(),
		"exclude_category_ids": p.ExcludeCategoryIDs.Data(),
		"target_order_types":   p.TargetOrderTypes.Data(),
		"status":               string(p.Status),
		"is_auto_apply":        p.IsAutoApply,
		"created_at":           p.CreatedAt,
		"updated_at":           p.UpdatedAt,
	}
}

// RandomString generates a random string (add to utils if not exists).
func RandomString(n int) string {
	const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[time.Now().UnixNano()%int64(len(letters))]
		time.Sleep(time.Nanosecond)
	}
	return string(b)
}
