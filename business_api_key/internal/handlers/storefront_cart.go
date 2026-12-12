package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/utils"

	"github.com/gin-gonic/gin"
)

func getScopedCart(c *gin.Context) (*orders.CartWithItems, error) {
	cart, err := orders.GetCartWithItems(database.DB, middleware.GetUserID(c), time.Now().UTC())
	if err != nil {
		return nil, err
	}
	businessID := middleware.GetAPIKeyBusinessID(c)
	filtered := make([]orders.CartItemWithProduct, 0, len(cart.Items))
	for _, item := range cart.Items {
		if item.Product != nil && item.Product.BusinessID == businessID {
			filtered = append(filtered, item)
		}
	}
	cart.Items = filtered
	// The shared cart is customer-wide. Do not expose a promo that may have
	// been applied by another business storefront.
	cart.PromoCode = nil
	cart.PromoDiscount = 0
	return cart, nil
}

func respondScopedCart(c *gin.Context) {
	cart, err := getScopedCart(c)
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": cart})
}

// GetStorefrontCart returns only cart items owned by the business selected by the API key.
func GetStorefrontCart(c *gin.Context) { respondScopedCart(c) }

// GetStorefrontCartCount returns the item count for this business in the customer's shared cart.
func GetStorefrontCartCount(c *gin.Context) {
	var count int64
	err := database.DB.Model(&orders.CartItem{}).
		Joins("JOIN carts ON carts.id = cart_items.cart_id").
		Joins("JOIN products ON products.id = cart_items.product_id").
		Where("carts.customer_id = ? AND products.business_id = ?", middleware.GetUserID(c), middleware.GetAPIKeyBusinessID(c)).
		Count(&count).Error
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": count})
}

// AddStorefrontCartItem adds only a product belonging to the selected business.
func AddStorefrontCartItem(c *gin.Context) {
	var req orders.AddToCartRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var product products.Product
	if err := database.DB.Select("id", "business_id").Where("id = ? AND business_id = ?", req.ProductID, middleware.GetAPIKeyBusinessID(c)).First(&product).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found for this business"})
		return
	}
	_, err := orders.AddItemToCart(database.DB, middleware.GetUserID(c), req, time.Now().UTC())
	if err != nil {
		if errors.Is(err, orders.ErrProductNotSellable) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "product_not_sellable", "message": err.Error()}})
			return
		}
		utils.InternalError(c, err)
		return
	}
	respondScopedCart(c)
}

func scopedCartItem(c *gin.Context) (uint, bool) {
	itemID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || itemID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cart item id"})
		return 0, false
	}
	var count int64
	err = database.DB.Model(&orders.CartItem{}).
		Joins("JOIN carts ON carts.id = cart_items.cart_id").
		Joins("JOIN products ON products.id = cart_items.product_id").
		Where("cart_items.id = ? AND carts.customer_id = ? AND products.business_id = ?", itemID, middleware.GetUserID(c), middleware.GetAPIKeyBusinessID(c)).
		Count(&count).Error
	if err != nil {
		utils.InternalError(c, err)
		return 0, false
	}
	if count == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "cart item not found"})
		return 0, false
	}
	return uint(itemID), true
}

func UpdateStorefrontCartItem(c *gin.Context) {
	itemID, ok := scopedCartItem(c)
	if !ok {
		return
	}
	var req orders.UpdateCartItemRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if _, err := orders.UpdateCartItem(database.DB, middleware.GetUserID(c), itemID, req, time.Now().UTC()); err != nil {
		utils.InternalError(c, err)
		return
	}
	respondScopedCart(c)
}

func RemoveStorefrontCartItem(c *gin.Context) {
	itemID, ok := scopedCartItem(c)
	if !ok {
		return
	}
	if _, err := orders.RemoveCartItem(database.DB, middleware.GetUserID(c), itemID); err != nil {
		utils.InternalError(c, err)
		return
	}
	respondScopedCart(c)
}

// ClearStorefrontCart removes only this business's items from the shared customer cart.
func ClearStorefrontCart(c *gin.Context) {
	cart, err := orders.GetOrCreateCart(database.DB, middleware.GetUserID(c))
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	subquery := database.DB.Model(&products.Product{}).Select("id").Where("business_id = ?", middleware.GetAPIKeyBusinessID(c))
	if err := database.DB.Where("cart_id = ? AND product_id IN (?)", cart.ID, subquery).Delete(&orders.CartItem{}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	respondScopedCart(c)
}

// ValidateStorefrontCart validates only this business's items and returns no other tenant IDs.
func ValidateStorefrontCart(c *gin.Context) {
	cart, err := getScopedCart(c)
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	result := orders.CartValidationResult{
		Valid:       true,
		ItemResults: make([]orders.CartItemValidation, 0, len(cart.Items)),
		Warnings:    []string{},
		Errors:      []string{},
		BusinessIDs: []uint{middleware.GetAPIKeyBusinessID(c)},
	}
	for _, item := range cart.Items {
		validation := orders.CartItemValidation{CartItemID: item.ID, ProductID: item.ProductID, VariantID: item.VariantID, Valid: item.IsSellable}
		if !item.IsSellable {
			validation.Error = "product is not available for purchase or stock is insufficient"
			result.Valid = false
			result.Errors = append(result.Errors, validation.Error)
		}
		result.ItemResults = append(result.ItemResults, validation)
	}
	c.JSON(http.StatusOK, gin.H{"data": result})
}
