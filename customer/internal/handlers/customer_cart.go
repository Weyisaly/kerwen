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
)

// ==================== CART ====================

// GetCart returns the current customer's cart with enriched items.
func GetCart(c *gin.Context) {
	customerID := middleware.GetUserID(c)
	cart, err := orders.GetCartWithItems(database.DB, customerID, time.Now().UTC())
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": cart})
}

// AddToCart adds an item to the cart or updates quantity if exists.
func AddToCart(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req orders.AddToCartRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	now := time.Now().UTC()
	cart, err := orders.AddItemToCart(database.DB, customerID, req, now)
	if err != nil {
		switch {
		case errors.Is(err, orders.ErrProductNotSellable):
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "product_not_sellable", "message": err.Error()}})
		default:
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": cart})
}

// UpdateCartItem updates a cart item's quantity or options.
func UpdateCartItem(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	itemIDStr := strings.TrimSpace(c.Param("id"))
	itemID, err := strconv.ParseUint(itemIDStr, 10, 64)
	if err != nil || itemID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid item id"})
		return
	}

	var req orders.UpdateCartItemRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	now := time.Now().UTC()
	cart, err := orders.UpdateCartItem(database.DB, customerID, uint(itemID), req, now)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": cart})
}

// RemoveCartItem removes an item from the cart.
func RemoveCartItem(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	itemIDStr := strings.TrimSpace(c.Param("id"))
	itemID, err := strconv.ParseUint(itemIDStr, 10, 64)
	if err != nil || itemID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid item id"})
		return
	}

	cart, err := orders.RemoveCartItem(database.DB, customerID, uint(itemID))
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": cart})
}

// ClearCart removes all items from the cart.
func ClearCart(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	cart, err := orders.ClearCart(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": cart})
}

// ApplyPromoToCart applies a promo code to the cart.
func ApplyPromoToCart(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		PromoCode string `json:"promo_code" form:"promo_code" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	now := time.Now().UTC()
	cart, err := orders.ApplyPromoToCart(database.DB, customerID, req.PromoCode, now)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": cart})
}

// RemovePromoFromCart removes the promo code from the cart.
func RemovePromoFromCart(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	cart, err := orders.RemovePromoFromCart(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": cart})
}

// ValidateCart validates all items in cart for checkout.
func ValidateCart(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	now := time.Now().UTC()
	result, err := orders.ValidateCart(database.DB, customerID, now)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// GetCartItemCount returns the total number of items in cart (for badge).
func GetCartItemCount(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var count int64
	database.DB.Model(&orders.CartItem{}).
		Joins("JOIN carts ON carts.id = cart_items.cart_id").
		Where("carts.customer_id = ?", customerID).
		Count(&count)

	c.JSON(http.StatusOK, gin.H{"count": count})
}

// ==================== CART: REORDER ====================

// ReorderFromOrder creates a new cart from a previous order.
func ReorderFromOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	orderIDStr := strings.TrimSpace(c.Param("id"))
	orderID, err := strconv.ParseUint(orderIDStr, 10, 64)
	if err != nil || orderID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	// Verify order belongs to customer
	var order orders.Order
	if err := database.DB.Where("id = ? AND customer_id = ?", orderID, customerID).
		Preload("Items.Product").
		Preload("Items.Variant").
		First(&order).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	// Build a mock quote from order items
	now := time.Now().UTC()
	quote := &orders.CheckoutQuote{
		CustomerID: customerID,
		Orders:     []orders.BusinessOrderQuote{},
	}

	byBiz := make(map[uint]*orders.BusinessOrderQuote)
	for _, item := range order.Items {
		if item.ProductID == nil {
			continue
		}

		group, exists := byBiz[order.BusinessID]
		if !exists {
			group = &orders.BusinessOrderQuote{
				BusinessID:     order.BusinessID,
				CurrencyCode:   order.CurrencyCode,
				ExchangeRate:   order.EffectiveExchangeRate(),
				RateAsOf:       *order.RateAsOf,
				SubtotalAmount: 0,
				TotalAmount:    0,
			}
			byBiz[order.BusinessID] = group
			quote.Orders = append(quote.Orders, *group)
		}

		var variantID *uint
		if item.VariantID != nil {
			vid := *item.VariantID
			variantID = &vid
		}

		origPrice := item.UnitPrice
		if item.ExchangeRate != nil && *item.ExchangeRate > 0 {
			origPrice = item.UnitPrice * *item.ExchangeRate
		}

		origCurrency := ""
		if item.OriginalCurrency != nil {
			origCurrency = *item.OriginalCurrency
		}

		group.Items = append(group.Items, orders.QuotedItem{
			ProductID:         *item.ProductID,
			VariantID:         variantID,
			ProductName:       item.ProductName,
			ProductSKU:        item.ProductSKU,
			VariantName:       item.VariantName,
			Unit:              item.Unit,
			Quantity:          item.Quantity,
			OriginalUnitPrice: origPrice,
			OriginalCurrency:  origCurrency,
			UnitPrice:         item.UnitPrice,
			TotalPrice:        item.TotalPrice,
			CurrencyCode:      order.CurrencyCode,
			ExchangeRate:      order.EffectiveExchangeRate(),
			RateAsOf:          *order.RateAsOf,
		})
		group.SubtotalAmount += item.TotalPrice
		group.TotalAmount += item.TotalPrice
	}

	cart, err := orders.CartFromCheckoutQuote(database.DB, customerID, quote, now)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": cart})
}
