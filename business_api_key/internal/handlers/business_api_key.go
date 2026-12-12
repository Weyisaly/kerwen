package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/observability"
	"caravan/shared/pkg/utils"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// GetScopedBusiness returns public profile details for the business bound to the API key.
func GetScopedBusiness(c *gin.Context) {
	businessID := middleware.GetAPIKeyBusinessID(c)
	var biz users.BusinessAccount
	if err := database.DB.
		Preload("BusinessCategory").
		Preload("BusinessType").
		Preload("Categories").
		First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": biz.ToPublicDetailResponse()})
}

// ListScopedCategories returns active categories with at least one sellable product
// strictly scoped to the API key's BusinessID (ignoring any client-supplied business_id).
func ListScopedCategories(c *gin.Context) {
	businessID := middleware.GetAPIKeyBusinessID(c)
	tree := strings.EqualFold(c.Query("tree"), "true") || c.Query("tree") == "1"
	counts := strings.EqualFold(c.Query("counts"), "true") || c.Query("counts") == "1"

	items, err := products.ListBusinessCategoriesCached(c.Request.Context(), database.DB, products.CategoryListOptions{
		BusinessID:     businessID,
		IncludeParents: tree,
		IncludeCounts:  counts,
		Tree:           tree,
		Now:            time.Now().UTC(),
	})
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

// ListScopedBranches lists active physical branches belonging exclusively to the API key's business.
func ListScopedBranches(c *gin.Context) {
	businessID := middleware.GetAPIKeyBusinessID(c)
	q := database.DB.Model(&users.BusinessBranch{}).
		Where("business_id = ? AND is_active = ?", businessID, true)

	p := utils.ParsePagination(c)
	q = applySearchILIKE(q, p.Search, "name", "address", "code")
	utils.RespondPaginated[users.BusinessBranch](c, q, "id", "name", "created_at")
}

// GetScopedBranch retrieves a single branch strictly scoped to the API key's business.
func GetScopedBranch(c *gin.Context) {
	businessID := middleware.GetAPIKeyBusinessID(c)
	var branch users.BusinessBranch
	if err := database.DB.
		Where("id = ? AND business_id = ? AND is_active = ?", c.Param("id"), businessID, true).
		First(&branch).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "branch not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": branch})
}

// ListScopedProducts lists active products belonging exclusively to the API key's business.
func ListScopedProducts(c *gin.Context) {
	businessID := middleware.GetAPIKeyBusinessID(c)
	q := database.DB.Model(&products.Product{}).
		Preload("Brand").
		Preload("Category").
		Preload("ProductType").
		Where("business_id = ? AND is_active = ?", businessID, true)

	if catID := strings.TrimSpace(c.Query("category_id")); catID != "" {
		q = q.Where("category_id = ?", catID)
	}
	if brandID := strings.TrimSpace(c.Query("brand_id")); brandID != "" {
		q = q.Where("brand_id = ?", brandID)
	}
	if featured := strings.TrimSpace(c.Query("is_featured")); featured != "" {
		q = q.Where("is_featured = ?", featured == "true" || featured == "1")
	}

	p := utils.ParsePagination(c)
	q = applySearchILIKE(q, p.Search, "name", "sku", "barcode", "short_description")
	utils.RespondPaginated[products.Product](c, q, "id", "name", "base_price", "created_at")
}

// GetScopedProduct retrieves a single product strictly scoped to the API key's business.
func GetScopedProduct(c *gin.Context) {
	businessID := middleware.GetAPIKeyBusinessID(c)
	var product products.Product
	if err := database.DB.
		Preload("Brand").
		Preload("Category").
		Preload("ProductType").
		Where("id = ? AND business_id = ? AND is_active = ?", c.Param("id"), businessID, true).
		First(&product).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": product})
}

// ListScopedOrders lists orders for the authenticated customer strictly scoped to the API key's business.
func ListScopedOrders(c *gin.Context) {
	businessID := middleware.GetAPIKeyBusinessID(c)
	customerID := middleware.GetUserID(c)

	q := database.DB.Model(&orders.Order{}).
		Preload("Items").
		Where("business_id = ? AND customer_id = ?", businessID, customerID)

	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", strings.ToUpper(status))
	}
	utils.RespondPaginated[orders.Order](c, q, "id", "created_at", "total_amount")
}

// GetScopedOrder retrieves a single order for the authenticated customer scoped to the API key's business.
func GetScopedOrder(c *gin.Context) {
	businessID := middleware.GetAPIKeyBusinessID(c)
	customerID := middleware.GetUserID(c)

	var order orders.Order
	if err := database.DB.
		Preload("Items").
		Preload("StatusHistory").
		Where("id = ? AND business_id = ? AND customer_id = ?", c.Param("id"), businessID, customerID).
		First(&order).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": order})
}

type createScopedOrderRequest struct {
	QuoteToken    string                     `json:"quote_token"`
	Items         []orders.CheckoutItemInput `json:"items"`
	BranchID      *uint                      `json:"branch_id"`
	OrderType     orders.OrderType           `json:"order_type"`
	CustomerName  string                     `json:"customer_name" binding:"required"`
	CustomerPhone string                     `json:"customer_phone" binding:"required"`
	Address       string                     `json:"address"`
	Latitude      float64                    `json:"latitude"`
	Longitude     float64                    `json:"longitude"`
	PaymentMethod string                     `json:"payment_method"`
	CustomerNotes string                     `json:"customer_notes"`
}

// QuoteScopedOrder builds a signed checkout quote strictly scoped to the API key's BusinessID.
func QuoteScopedOrder(c *gin.Context) {
	var req struct {
		Items []orders.CheckoutItemInput `json:"items" binding:"required,min=1"`
	}
	if err := utils.BindAny(c, &req); err != nil || len(req.Items) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_request", "message": "items are required"}})
		return
	}

	businessID := middleware.GetAPIKeyBusinessID(c)
	bizCurr := "TMT"
	var biz users.BusinessAccount
	if err := database.DB.Preload("Country").Select("id", "country_id").First(&biz, businessID).Error; err == nil {
		if biz.Country != nil && strings.TrimSpace(biz.Country.CurrencyCode) != "" {
			bizCurr = strings.ToUpper(strings.TrimSpace(biz.Country.CurrencyCode))
		}
	}

	resolved := make([]orders.ResolvedCheckoutItem, 0, len(req.Items))
	for _, it := range req.Items {
		var prod products.Product
		if err := database.DB.Where("id = ? AND business_id = ?", it.ProductID, businessID).First(&prod).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "product_not_found", "message": "product not found for this business"}})
			return
		}
		var variant *products.ProductVariant
		if it.VariantID != nil && *it.VariantID != 0 {
			var v products.ProductVariant
			if err := database.DB.Where("id = ? AND product_id = ?", *it.VariantID, prod.ID).First(&v).Error; err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "variant_not_found", "message": "variant not found"}})
				return
			}
			v.Product = &prod
			variant = &v
		}
		resolved = append(resolved, orders.ResolvedCheckoutItem{
			BusinessID:       businessID,
			BusinessCurrency: bizCurr,
			Product:          prod,
			Variant:          variant,
			Quantity:         it.Quantity,
			IsWholesale:      it.IsWholesale,
			IsCredit:         it.IsCredit,
		})
	}

	quote, err := orders.BuildCheckoutQuoteFromItems(c.Request.Context(), database.DB, middleware.GetUserID(c), resolved, orders.QuoteSecret(), 5*time.Minute, time.Now().UTC())
	if err != nil {
		if errors.Is(err, location.ErrRateNotFound) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "rate_not_found", "message": err.Error()}})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "quote_failed", "message": err.Error()}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"quote": quote})
}

// CreateScopedOrder creates a new order from a verified quote_token (snapshot_source='quote')
// or, for backward compatibility when quote_token is omitted, creates the snapshot server-side
// inside the order flow (snapshot_source='server'). Strictly bound to API key BusinessID.
func CreateScopedOrder(c *gin.Context) {
	var req createScopedOrderRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_request", "message": err.Error()}})
		return
	}

	businessID := middleware.GetAPIKeyBusinessID(c)
	customerID := middleware.GetUserID(c)
	now := time.Now().UTC()

	var quote *orders.CheckoutQuote
	snapshotSource := "quote"

	if strings.TrimSpace(req.QuoteToken) != "" {
		verified, err := orders.VerifyCheckoutQuote(req.QuoteToken, customerID, orders.QuoteSecret(), now)
		if err != nil {
			switch {
			case errors.Is(err, orders.ErrQuoteExpired):
				c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "quote_expired", "message": err.Error()}})
			case errors.Is(err, orders.ErrQuoteMismatch):
				c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "quote_mismatch", "message": err.Error()}})
			default:
				c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_quote", "message": err.Error()}})
			}
			return
		}
		for _, g := range verified.Orders {
			if g.BusinessID != businessID {
				c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"code": "quote_mismatch", "message": "quote does not belong to this API key business"}})
				return
			}
		}
		if err := orders.ConsumeQuoteJTI(c.Request.Context(), verified.QuoteID, verified.ExpiresAt); err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "quote_already_used", "message": err.Error()}})
			return
		}
		quote = verified
	} else {
		if len(req.Items) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_request", "message": "quote_token or items are required"}})
			return
		}
		snapshotSource = "server"
		count := orders.RecordLegacyServerSnapshot()
		observability.Write(os.Stdout, observability.Event{
			EventType: "legacy_order_server_snapshot",
			Severity:  "info",
			Endpoint:  "POST /orders",
			Message:   fmt.Sprintf("created order without quote_token using server-side snapshot (count=%d)", count),
		})

		bizCurr := "TMT"
		var biz users.BusinessAccount
		if err := database.DB.Preload("Country").Select("id", "country_id").First(&biz, businessID).Error; err == nil {
			if biz.Country != nil && strings.TrimSpace(biz.Country.CurrencyCode) != "" {
				bizCurr = strings.ToUpper(strings.TrimSpace(biz.Country.CurrencyCode))
			}
		}
		resolved := make([]orders.ResolvedCheckoutItem, 0, len(req.Items))
		for _, it := range req.Items {
			var prod products.Product
			if err := database.DB.Where("id = ? AND business_id = ?", it.ProductID, businessID).First(&prod).Error; err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "product_not_found", "message": "product not found for this business"}})
				return
			}
			var variant *products.ProductVariant
			if it.VariantID != nil && *it.VariantID != 0 {
				var v products.ProductVariant
				if err := database.DB.Where("id = ? AND product_id = ?", *it.VariantID, prod.ID).First(&v).Error; err != nil {
					c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "variant_not_found", "message": "variant not found"}})
					return
				}
				v.Product = &prod
				variant = &v
			}
			resolved = append(resolved, orders.ResolvedCheckoutItem{
				BusinessID:       businessID,
				BusinessCurrency: bizCurr,
				Product:          prod,
				Variant:          variant,
				Quantity:         it.Quantity,
				IsWholesale:      it.IsWholesale,
				IsCredit:         it.IsCredit,
			})
		}
		built, err := orders.BuildCheckoutQuoteFromItems(c.Request.Context(), database.DB, customerID, resolved, orders.QuoteSecret(), 5*time.Minute, now)
		if err != nil {
			if errors.Is(err, location.ErrRateNotFound) {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "rate_not_found", "message": err.Error()}})
				return
			}
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "quote_failed", "message": err.Error()}})
			return
		}
		quote = built
	}

	if req.BranchID != nil {
		var branchCount int64
		if err := database.DB.Model(&users.BusinessBranch{}).
			Where("id = ? AND business_id = ? AND is_active = ?", *req.BranchID, businessID, true).
			Count(&branchCount).Error; err != nil || branchCount == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_branch", "message": "branch_id does not belong to this business"}})
			return
		}
	}

	ordersList := orders.BuildOrdersFromQuote(quote, req.CustomerName, req.CustomerPhone, req.Address, req.OrderType, req.PaymentMethod)
	for i := range ordersList {
		ordersList[i].BranchID = req.BranchID
		ordersList[i].Latitude = req.Latitude
		ordersList[i].Longitude = req.Longitude
		ordersList[i].CustomerNotes = strings.TrimSpace(req.CustomerNotes)
		ordersList[i].SnapshotSource = snapshotSource
	}

	if err := orders.CommitCheckoutOrders(database.DB, ordersList); err != nil {
		if errors.Is(err, products.ErrInsufficientStock) {
			c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "insufficient_stock", "message": err.Error()}})
			return
		}
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": ordersList})
}
