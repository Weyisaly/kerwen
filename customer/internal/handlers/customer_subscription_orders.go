package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== SUBSCRIPTION ORDERS ====================

// ListSubscriptionOrders returns the customer's subscription orders.
func ListSubscriptionOrders(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	statusStr := c.Query("status")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	var status *orders.SubscriptionOrderStatus
	if statusStr != "" {
		s := orders.SubscriptionOrderStatus(strings.ToUpper(statusStr))
		status = &s
	}

	subs, total, err := orders.GetSubscriptionOrders(database.DB, customerID, status, page, limit)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(subs))
	for _, s := range subs {
		items = append(items, subscriptionOrderToResponse(s))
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

// GetSubscriptionOrder returns a specific subscription order.
func GetSubscriptionOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subscription order id"})
		return
	}

	var sub orders.SubscriptionOrder
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).
		Preload("Items.Product").
		Preload("Items.Variant").
		Preload("DeliveryAddress").
		Preload("PaymentMethod").
		First(&sub).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": subscriptionOrderToResponse(sub)})
}

// CreateSubscriptionOrder creates a new subscription order.
func CreateSubscriptionOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		Frequency            string  `json:"frequency" binding:"required"` // DAILY, WEEKLY, BIWEEKLY, MONTHLY, QUARTERLY, CUSTOM
		CustomCron           string  `json:"custom_cron"`
		DayOfWeek            int     `json:"day_of_week"`                    // 0=Sunday... (for WEEKLY)
		DayOfMonth           int     `json:"day_of_month"`                   // 1-31 (for MONTHLY)
		TimeOfDay            string  `json:"time_of_day" binding:"required"` // HH:MM
		TemplateOrderID      *uint   `json:"template_order_id"`
		DeliveryType         string  `json:"delivery_type" binding:"required"` // DELIVERY, PICKUP
		DeliveryAddressID    *uint   `json:"delivery_address_id"`
		DeliveryInstructions string  `json:"delivery_instructions"`
		PaymentMethodID      *uint   `json:"payment_method_id"`
		UseWallet            bool    `json:"use_wallet"`
		EndAt                *string `json:"end_at"`              // Optional end date
		MaxOrders            int     `json:"max_orders"`          // Optional max orders
		MaxSkipsAllowed      int     `json:"max_skips_allowed"`   // Default 3
		NotifyBeforeHours    int     `json:"notify_before_hours"` // Default 24
		DiscountPercent      float64 `json:"discount_percent"`    // Subscription discount
		PromoCode            string  `json:"promo_code"`
		Items                []struct {
			ProductID   uint    `json:"product_id" binding:"required"`
			VariantID   *uint   `json:"variant_id"`
			Quantity    float64 `json:"quantity" binding:"required,gt=0"`
			IsWholesale bool    `json:"is_wholesale"`
			IsCredit    bool    `json:"is_credit"`
			Notes       string  `json:"notes"`
		} `json:"items" binding:"required,min=1"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate frequency
	freq := orders.SubscriptionFrequency(strings.ToUpper(req.Frequency))
	validFrequencies := map[string]bool{
		"DAILY": true, "WEEKLY": true, "BIWEEKLY": true,
		"MONTHLY": true, "QUARTERLY": true, "CUSTOM": true,
	}
	if !validFrequencies[req.Frequency] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid frequency"})
		return
	}
	if freq == orders.SubscriptionFrequencyCustom && req.CustomCron == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "custom_cron required for CUSTOM frequency"})
		return
	}

	// Validate items and get prices
	items := make([]orders.SubscriptionOrderItem, 0, len(req.Items))
	for _, itemReq := range req.Items {
		var product products.Product
		if err := database.DB.First(&product, itemReq.ProductID).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "product not found: " + strconv.FormatUint(uint64(itemReq.ProductID), 10)})
			return
		}

		unitPrice := product.BasePrice
		if itemReq.VariantID != nil {
			var variant products.ProductVariant
			if err := database.DB.First(&variant, *itemReq.VariantID).Error; err == nil {
				unitPrice = variant.Price
			}
		}

		items = append(items, orders.SubscriptionOrderItem{
			ProductID:            itemReq.ProductID,
			VariantID:            itemReq.VariantID,
			Quantity:             itemReq.Quantity,
			UnitPriceSnapshot:    unitPrice,
			CurrencyCodeSnapshot: product.CurrencyCode,
			IsWholesale:          itemReq.IsWholesale,
			IsCredit:             itemReq.IsCredit,
			Notes:                itemReq.Notes,
		})
	}

	// Parse end date
	var endAt *time.Time
	if req.EndAt != nil && *req.EndAt != "" {
		if t, err := time.Parse(time.RFC3339, *req.EndAt); err == nil {
			endAt = &t
		}
	}

	// Parse time of day
	if req.TimeOfDay == "" {
		req.TimeOfDay = "10:00"
	}

	sub := &orders.SubscriptionOrder{
		CustomerID:           customerID,
		Frequency:            freq,
		CustomCron:           req.CustomCron,
		DayOfWeek:            req.DayOfWeek,
		DayOfMonth:           req.DayOfMonth,
		TimeOfDay:            req.TimeOfDay,
		TemplateOrderID:      req.TemplateOrderID,
		DeliveryType:         orders.OrderType(req.DeliveryType),
		DeliveryAddressID:    req.DeliveryAddressID,
		DeliveryInstructions: req.DeliveryInstructions,
		PaymentMethodID:      req.PaymentMethodID,
		UseWallet:            req.UseWallet,
		EndAt:                endAt,
		MaxOrders:            req.MaxOrders,
		MaxSkipsAllowed:      req.MaxSkipsAllowed,
		NotifyBeforeHours:    req.NotifyBeforeHours,
		DiscountPercent:      req.DiscountPercent,
		PromoCode:            req.PromoCode,
		Items:                items,
	}

	if req.MaxSkipsAllowed == 0 {
		sub.MaxSkipsAllowed = 3
	}
	if req.NotifyBeforeHours == 0 {
		sub.NotifyBeforeHours = 24
	}

	if err := database.DB.Create(sub).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Reload with relations
	database.DB.Preload("Items.Product").Preload("Items.Variant").
		Preload("DeliveryAddress").Preload("PaymentMethod").
		First(sub, sub.ID)

	c.JSON(http.StatusCreated, gin.H{"data": subscriptionOrderToResponse(*sub)})
}

// SkipNextOrder skips the next scheduled order.
func SkipNextOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subscription order id"})
		return
	}

	var sub orders.SubscriptionOrder
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&sub).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if err := sub.SkipNextOrder(database.DB); err != nil {
		if errors.Is(err, gorm.ErrInvalidData) {
			c.JSON(http.StatusConflict, gin.H{"error": "max skips reached"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "next order skipped", "data": subscriptionOrderToResponse(sub)})
}

// PauseSubscription pauses a subscription order.
func PauseSubscription(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subscription order id"})
		return
	}

	var sub orders.SubscriptionOrder
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&sub).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if err := sub.Pause(database.DB); err != nil {
		if errors.Is(err, gorm.ErrInvalidData) {
			c.JSON(http.StatusConflict, gin.H{"error": "subscription not active"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "subscription paused", "data": subscriptionOrderToResponse(sub)})
}

// ResumeSubscription resumes a paused subscription order.
func ResumeSubscription(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subscription order id"})
		return
	}

	var sub orders.SubscriptionOrder
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&sub).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if err := sub.Resume(database.DB); err != nil {
		if errors.Is(err, gorm.ErrInvalidData) {
			c.JSON(http.StatusConflict, gin.H{"error": "subscription not paused"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "subscription resumed", "data": subscriptionOrderToResponse(sub)})
}

// CancelSubscription cancels a subscription order.
func CancelSubscription(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subscription order id"})
		return
	}

	var sub orders.SubscriptionOrder
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&sub).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if err := sub.Cancel(database.DB); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "subscription cancelled", "data": subscriptionOrderToResponse(sub)})
}

// UpdateSubscriptionOrder updates a subscription order.
func UpdateSubscriptionOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subscription order id"})
		return
	}

	var sub orders.SubscriptionOrder
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&sub).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	var req struct {
		DeliveryAddressID    *uint    `json:"delivery_address_id"`
		DeliveryInstructions *string  `json:"delivery_instructions"`
		PaymentMethodID      *uint    `json:"payment_method_id"`
		UseWallet            *bool    `json:"use_wallet"`
		EndAt                *string  `json:"end_at"`
		MaxOrders            *int     `json:"max_orders"`
		MaxSkipsAllowed      *int     `json:"max_skips_allowed"`
		NotifyBeforeHours    *int     `json:"notify_before_hours"`
		DiscountPercent      *float64 `json:"discount_percent"`
		PromoCode            *string  `json:"promo_code"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.DeliveryAddressID != nil {
		updates["delivery_address_id"] = *req.DeliveryAddressID
	}
	if req.DeliveryInstructions != nil {
		updates["delivery_instructions"] = *req.DeliveryInstructions
	}
	if req.PaymentMethodID != nil {
		updates["payment_method_id"] = *req.PaymentMethodID
	}
	if req.UseWallet != nil {
		updates["use_wallet"] = *req.UseWallet
	}
	if req.EndAt != nil {
		if t, err := time.Parse(time.RFC3339, *req.EndAt); err == nil {
			updates["end_at"] = t
		}
	}
	if req.MaxOrders != nil {
		updates["max_orders"] = *req.MaxOrders
	}
	if req.MaxSkipsAllowed != nil {
		updates["max_skips_allowed"] = *req.MaxSkipsAllowed
	}
	if req.NotifyBeforeHours != nil {
		updates["notify_before_hours"] = *req.NotifyBeforeHours
	}
	if req.DiscountPercent != nil {
		updates["discount_percent"] = *req.DiscountPercent
	}
	if req.PromoCode != nil {
		updates["promo_code"] = *req.PromoCode
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&sub).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
		database.DB.Preload("Items.Product").Preload("Items.Variant").
			Preload("DeliveryAddress").Preload("PaymentMethod").
			First(&sub, sub.ID)
	}

	c.JSON(http.StatusOK, gin.H{"data": subscriptionOrderToResponse(sub)})
}

// ==================== RESPONSE HELPERS ====================

func subscriptionOrderToResponse(s orders.SubscriptionOrder) gin.H {
	items := make([]gin.H, 0, len(s.Items))
	for _, item := range s.Items {
		productName := ""
		if item.Product != nil {
			productName = item.Product.Name
		}
		variantName := ""
		if item.Variant != nil {
			variantName = item.Variant.Name
		}
		items = append(items, gin.H{
			"id":                  item.ID,
			"product_id":          item.ProductID,
			"product_name":        productName,
			"variant_id":          item.VariantID,
			"variant_name":        variantName,
			"quantity":            item.Quantity,
			"unit_price_snapshot": item.UnitPriceSnapshot,
			"currency_code":       item.CurrencyCodeSnapshot,
			"is_wholesale":        item.IsWholesale,
			"is_credit":           item.IsCredit,
			"notes":               item.Notes,
		})
	}

	var nextOrderAt *string
	if s.NextOrderAt != nil {
		t := s.NextOrderAt.Format(time.RFC3339)
		nextOrderAt = &t
	}
	var lastOrderAt *string
	if s.LastOrderAt != nil {
		t := s.LastOrderAt.Format(time.RFC3339)
		lastOrderAt = &t
	}
	var endAt *string
	if s.EndAt != nil {
		t := s.EndAt.Format(time.RFC3339)
		endAt = &t
	}

	return gin.H{
		"id":                    s.ID,
		"frequency":             string(s.Frequency),
		"custom_cron":           s.CustomCron,
		"day_of_week":           s.DayOfWeek,
		"day_of_month":          s.DayOfMonth,
		"time_of_day":           s.TimeOfDay,
		"delivery_type":         string(s.DeliveryType),
		"delivery_address_id":   s.DeliveryAddressID,
		"delivery_instructions": s.DeliveryInstructions,
		"payment_method_id":     s.PaymentMethodID,
		"use_wallet":            s.UseWallet,
		"end_at":                endAt,
		"max_orders":            s.MaxOrders,
		"orders_count":          s.OrdersCount,
		"max_skips_allowed":     s.MaxSkipsAllowed,
		"skip_count":            s.SkipCount,
		"notify_before_hours":   s.NotifyBeforeHours,
		"discount_percent":      s.DiscountPercent,
		"promo_code":            s.PromoCode,
		"status":                string(s.Status),
		"next_order_at":         nextOrderAt,
		"last_order_at":         lastOrderAt,
		"items":                 items,
		"created_at":            s.CreatedAt,
		"updated_at":            s.UpdatedAt,
	}
}
