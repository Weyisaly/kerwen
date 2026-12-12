package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Order Items (Kitchen/Display Workflow)
// ---------------------------------------------------------------

// PharmacyOrderItemList lists items for one of the pharmacy's orders.
func PharmacyOrderItemList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Verify order ownership first
	var o orders.Order
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	q := database.DB.Model(&orders.OrderItem{}).Where("order_id = ?", o.ID)
	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_active = ?", raw == "true" || raw == "1")
	}
	utils.RespondPaginated[orders.OrderItem](c, q, "product_name", "quantity", "total_price", "created_at")
}

// PharmacyOrderItemGet returns a single order item.
func PharmacyOrderItemGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var o orders.Order
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("id")).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// PharmacyOrderItemCreate adds an item to one of the pharmacy's orders.
func PharmacyOrderItemCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Verify order ownership
	var o orders.Order
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	type itemReq struct {
		ProductID    uint    `json:"product_id" form:"product_id" binding:"required"`
		VariantID    *uint   `json:"variant_id,omitempty" form:"variant_id"`
		Quantity     float64 `json:"quantity" form:"quantity" binding:"required,gt=0"`
		UnitPrice    float64 `json:"unit_price,omitempty" form:"unit_price"`
		CurrencyCode string  `json:"currency_code,omitempty" form:"currency_code"`
		Notes        string  `json:"notes,omitempty" form:"notes"`
		IsWholesale  bool    `json:"is_wholesale,omitempty" form:"is_wholesale"`
		IsCredit     bool    `json:"is_credit,omitempty" form:"is_credit"`
	}
	var req itemReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify product exists
	var product products.Product
	if err := database.DB.First(&product, req.ProductID).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "product not found"})
		return
	}

	var variant *products.ProductVariant
	if req.VariantID != nil {
		var v products.ProductVariant
		if err := database.DB.Where("product_id = ? AND id = ?", req.ProductID, *req.VariantID).First(&v).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "variant not found"})
			return
		}
		variant = &v
	}

	// Calculate pricing
	now := time.Now().UTC()
	currencyCode := req.CurrencyCode
	if currencyCode == "" {
		currencyCode = "TMT"
	}

	var unitPrice float64
	if req.UnitPrice > 0 {
		unitPrice = req.UnitPrice
	} else if variant != nil {
		unitPrice = variant.EffectivePriceAt(now)
	} else {
		unitPrice = product.GetPricing(req.IsWholesale, req.IsCredit, req.Quantity, now)
	}

	totalPrice := unitPrice * req.Quantity

	orderItem := orders.OrderItem{
		OrderID:           o.ID,
		ProductID:         &product.ID,
		VariantID:         req.VariantID,
		ProductName:       product.Name,
		ProductSKU:        product.SKU,
		VariantName:       variantName(variant),
		Unit:              product.Unit,
		Quantity:          req.Quantity,
		UnitPrice:         unitPrice,
		TotalPrice:        totalPrice,
		CurrencyCode:      &currencyCode,
		OriginalUnitPrice: &unitPrice,
		OriginalCurrency:  &currencyCode,
		Notes:             req.Notes,
	}

	if err := database.DB.Create(&orderItem).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Update order totals
	o.SubtotalAmount += totalPrice
	o.TotalAmount = o.SubtotalAmount + o.DeliveryFee + o.DoorstepFee
	database.DB.Save(&o)

	c.JSON(http.StatusCreated, gin.H{"message": "item added to order", "data": orderItem})
}

// PharmacyOrderItemUpdate updates an item in one of the pharmacy's orders.
func PharmacyOrderItemUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Verify order ownership
	var o orders.Order
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("id")).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}

	type updateReq struct {
		Quantity  *float64 `json:"quantity,omitempty" form:"quantity"`
		UnitPrice *float64 `json:"unit_price,omitempty" form:"unit_price"`
		Notes     *string  `json:"notes,omitempty" form:"notes"`
	}
	var req updateReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	oldTotal := item.TotalPrice
	if req.Quantity != nil && *req.Quantity > 0 {
		item.Quantity = *req.Quantity
	}
	if req.UnitPrice != nil {
		item.UnitPrice = *req.UnitPrice
	}
	if req.Notes != nil {
		item.Notes = *req.Notes
	}
	item.TotalPrice = item.UnitPrice * item.Quantity

	if err := database.DB.Save(&item).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Update order totals
	o.SubtotalAmount = o.SubtotalAmount - oldTotal + item.TotalPrice
	o.TotalAmount = o.SubtotalAmount + o.DeliveryFee + o.DoorstepFee
	database.DB.Save(&o)

	c.JSON(http.StatusOK, gin.H{"message": "order item updated", "data": item})
}

// PharmacyOrderItemFire fires (starts) an order item - marks as in progress.
func PharmacyOrderItemFire(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var o orders.Order
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("item_id")).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}

	now := time.Now().UTC()
	item.FiredAt = &now

	if err := database.DB.Save(&item).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "order item fired", "data": item})
}

// PharmacyOrderItemPrepare marks an order item as being prepared.
func PharmacyOrderItemPrepare(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var o orders.Order
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("item_id")).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}

	now := time.Now().UTC()
	if item.FiredAt == nil {
		item.FiredAt = &now
	}
	item.PreparingAt = &now

	if err := database.DB.Save(&item).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "order item preparing", "data": item})
}

// PharmacyOrderItemReady marks an order item as ready for pickup/delivery.
func PharmacyOrderItemReady(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var o orders.Order
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("item_id")).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}

	now := time.Now().UTC()
	item.ReadyAt = &now

	if err := database.DB.Save(&item).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "order item ready", "data": item})
}

// PharmacyOrderItemServe marks an order item as served (for dine-in).
func PharmacyOrderItemServe(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var o orders.Order
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("item_id")).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}

	now := time.Now().UTC()
	item.ServedAt = &now

	if err := database.DB.Save(&item).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "order item served", "data": item})
}

// PharmacyOrderItemVoid voids (cancels) an order item.
func PharmacyOrderItemVoid(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var o orders.Order
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("item_id")).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}

	now := time.Now().UTC()
	item.VoidedAt = &now

	if err := database.DB.Save(&item).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Update order totals
	o.SubtotalAmount -= item.TotalPrice
	o.TotalAmount = o.SubtotalAmount + o.DeliveryFee + o.DoorstepFee
	database.DB.Save(&o)

	c.JSON(http.StatusOK, gin.H{"message": "order item voided", "data": item})
}

func variantName(v *products.ProductVariant) string {
	if v == nil {
		return ""
	}
	return v.Name
}
