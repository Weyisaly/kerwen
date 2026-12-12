package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type customerCheckoutQuoteRequest struct {
	Items []orders.CheckoutItemInput `json:"items" binding:"required,min=1"`
}

// CustomerCheckoutQuote computes a multi-business checkout quote with a signed quote_token
// and consistent FX rate snapshots.
func CustomerCheckoutQuote(c *gin.Context) {
	var req customerCheckoutQuoteRequest
	if err := utils.BindAny(c, &req); err != nil || len(req.Items) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_request", "message": "items are required"}})
		return
	}

	resolved := make([]orders.ResolvedCheckoutItem, 0, len(req.Items))
	bizCurrCache := make(map[uint]string)

	for _, item := range req.Items {
		if item.ProductID == 0 || item.Quantity <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_amount", "message": "valid product_id and positive quantity are required"}})
			return
		}
		var prod products.Product
		if err := database.DB.First(&prod, item.ProductID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "product_not_found", "message": "product not found"}})
			return
		}

		var variant *products.ProductVariant
		if item.VariantID != nil && *item.VariantID != 0 {
			var v products.ProductVariant
			if err := database.DB.Where("id = ? AND product_id = ?", *item.VariantID, prod.ID).First(&v).Error; err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "variant_not_found", "message": "product variant not found"}})
				return
			}
			v.Product = &prod
			variant = &v
		}

		bizCurr, ok := bizCurrCache[prod.BusinessID]
		if !ok {
			bizCurr = "TMT"
			var biz users.BusinessAccount
			if err := database.DB.Preload("Country").Select("id", "country_id", "status").First(&biz, prod.BusinessID).Error; err == nil {
				if biz.Country != nil && strings.TrimSpace(biz.Country.CurrencyCode) != "" {
					bizCurr = strings.ToUpper(strings.TrimSpace(biz.Country.CurrencyCode))
				}
			}
			bizCurrCache[prod.BusinessID] = bizCurr
		}

		resolved = append(resolved, orders.ResolvedCheckoutItem{
			BusinessID:       prod.BusinessID,
			BusinessCurrency: bizCurr,
			Product:          prod,
			Variant:          variant,
			Quantity:         item.Quantity,
			IsWholesale:      item.IsWholesale,
			IsCredit:         item.IsCredit,
		})
	}

	quote, err := orders.BuildCheckoutQuoteFromItems(
		c.Request.Context(),
		database.DB,
		middleware.GetUserID(c),
		resolved,
		orders.QuoteSecret(),
		5*time.Minute,
		time.Now().UTC(),
	)
	if err != nil {
		switch {
		case errors.Is(err, location.ErrRateNotFound):
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "rate_not_found", "message": err.Error()}})
		case errors.Is(err, location.ErrCurrencyInactive):
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "currency_inactive", "message": err.Error()}})
		case errors.Is(err, location.ErrInvalidAmount):
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_amount", "message": err.Error()}})
		case errors.Is(err, orders.ErrProductNotSellable):
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "product_not_sellable", "message": err.Error()}})
		default:
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"quote": quote})
}

type customerCheckoutConfirmRequest struct {
	QuoteToken    string           `json:"quote_token" form:"quote_token" binding:"required"`
	CustomerName  string           `json:"customer_name" form:"customer_name" binding:"required"`
	CustomerPhone string           `json:"customer_phone" form:"customer_phone" binding:"required"`
	Address       string           `json:"address" form:"address"`
	OrderType     orders.OrderType `json:"order_type" form:"order_type"`
	PaymentMethod string           `json:"payment_method" form:"payment_method"`
}

// CustomerCheckoutConfirm verifies the signed quote_token and atomically creates
// one Order per business with full FX snapshots.
func CustomerCheckoutConfirm(c *gin.Context) {
	var req customerCheckoutConfirmRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_request", "message": err.Error()}})
		return
	}

	quote, err := orders.VerifyCheckoutQuote(req.QuoteToken, middleware.GetUserID(c), orders.QuoteSecret(), time.Now().UTC())
	if err != nil {
		if errors.Is(err, orders.ErrQuoteExpired) {
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "quote_expired", "message": err.Error()}})
			return
		}
		if errors.Is(err, orders.ErrQuoteMismatch) {
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "quote_mismatch", "message": err.Error()}})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_quote", "message": err.Error()}})
		return
	}
	if err := orders.ConsumeQuoteJTI(c.Request.Context(), quote.QuoteID, quote.ExpiresAt); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "quote_already_used", "message": err.Error()}})
		return
	}

	ordersList := orders.BuildOrdersFromQuote(quote, req.CustomerName, req.CustomerPhone, req.Address, req.OrderType, req.PaymentMethod)
	for i := range ordersList {
		ordersList[i].SnapshotSource = "quote"
	}
	if err := orders.CommitCheckoutOrders(database.DB, ordersList); err != nil {
		if errors.Is(err, products.ErrInsufficientStock) {
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "insufficient_stock", "message": err.Error()}})
			return
		}
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"orders": ordersList})
}
