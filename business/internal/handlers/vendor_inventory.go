package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Vendor Inventory Management
// ---------------------------------------------------------------

// VendorInventoryList lists products owned by the vendor with stock info,
// optionally filtered to low-stock items.
func VendorInventoryList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&products.Product{}).Where("business_id = ?", businessID)

	if raw := strings.TrimSpace(c.Query("low_stock")); raw == "true" {
		q = q.Where("min_stock_alert > 0 AND stock_quantity <= min_stock_alert")
	} else if raw := strings.TrimSpace(c.Query("out_of_stock")); raw == "true" {
		q = q.Where("stock_quantity <= 0 AND allow_out_of_stock_purchase = ?", false)
	}

	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR sku ILIKE ? OR barcode ILIKE ?", like, like, like)
	}

	q = q.Preload("Variants")
	utils.RespondPaginated[products.Product](c, q, "name", "stock_quantity", "min_stock_alert", "created_at")
}

// VendorStockAdjustment adjusts stock quantity for a product or variant owned
// by the vendor. Reason must be RESTOCK, SALE, DAMAGE, or CORRECTION.
func VendorStockAdjustment(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorStockAdjustmentRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.Reason = strings.ToUpper(strings.TrimSpace(req.Reason))
	if req.Reason != "RESTOCK" && req.Reason != "SALE" && req.Reason != "DAMAGE" && req.Reason != "CORRECTION" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "reason must be RESTOCK, SALE, DAMAGE, or CORRECTION"})
		return
	}

	// Verify product ownership
	var p products.Product
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, req.ProductID).First(&p).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	if req.VariantID != nil {
		var v products.ProductVariant
		if err := database.DB.Where("product_id = ? AND id = ?", p.ID, *req.VariantID).First(&v).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "variant not found"})
			return
		}

		tx := database.DB.Begin()
		switch req.Reason {
		case "RESTOCK":
			v.StockQuantity += req.StockQuantity
		case "SALE", "DAMAGE":
			v.StockQuantity -= req.StockQuantity
			if v.StockQuantity < 0 {
				v.StockQuantity = 0
			}
		case "CORRECTION":
			v.StockQuantity = req.StockQuantity
		}
		if err := tx.Save(&v).Error; err != nil {
			tx.Rollback()
			utils.InternalError(c, err)
			return
		}
		if err := tx.Commit().Error; err != nil {
			utils.InternalError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"message":        "variant stock adjusted",
			"variant_id":     v.ID,
			"stock_quantity": v.StockQuantity,
		})
		return
	}

	tx := database.DB.Begin()
	switch req.Reason {
	case "RESTOCK":
		p.StockQuantity += req.StockQuantity
	case "SALE", "DAMAGE":
		p.StockQuantity -= req.StockQuantity
		if p.StockQuantity < 0 {
			p.StockQuantity = 0
		}
	case "CORRECTION":
		p.StockQuantity = req.StockQuantity
	}
	if err := tx.Save(&p).Error; err != nil {
		tx.Rollback()
		utils.InternalError(c, err)
		return
	}
	if err := tx.Commit().Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":        "product stock adjusted",
		"product_id":     p.ID,
		"stock_quantity": p.StockQuantity,
	})
}

// VendorLowStockAlerts returns products whose stock is at/below the alert threshold.
func VendorLowStockAlerts(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var items []products.Product
	if err := database.DB.
		Where("business_id = ? AND min_stock_alert > 0 AND stock_quantity <= min_stock_alert AND is_active = ?", businessID, true).
		Preload("Variants").
		Order("stock_quantity ASC").
		Find(&items).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items, "count": len(items)})
}

// VendorExpiringProducts returns perishable products expiring within the threshold.
func VendorExpiringProducts(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	daysThreshold := 7
	if raw := strings.TrimSpace(c.Query("days")); raw != "" {
		if v, err := parseInventoryInt(raw); err == nil && v > 0 && v <= 30 {
			daysThreshold = v
		}
	}

	now := time.Now().UTC()
	cutoff := now.Add(time.Duration(daysThreshold) * 24 * time.Hour)

	type expiringItem struct {
		products.Product
		DaysLeft    int     `json:"days_left"`
		ValueAtRisk float64 `json:"value_at_risk"`
	}

	var items []expiringItem
	err := database.DB.Raw(`
		SELECT p.*,
		       EXTRACT(DAY FROM (p.expiry_date - ?))::int AS days_left,
		       (p.stock_quantity * p.base_price) AS value_at_risk
		FROM products p
		WHERE p.business_id = ? 
		  AND p.is_perishable = true 
		  AND p.expiry_date IS NOT NULL 
		  AND p.expiry_date <= ? 
		  AND p.expiry_date >= ?
		  AND p.deleted_at IS NULL 
		  AND p.is_active = true
		ORDER BY p.expiry_date ASC
	`, now, businessID, cutoff, now).Scan(&items).Error
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":           items,
		"total_products": len(items),
		"days_threshold": daysThreshold,
	})
}

// VendorReorderNeeded returns products at or below their reorder point.
func VendorReorderNeeded(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type reorderItem struct {
		products.Product
		SuggestedQty  float64 `json:"suggested_qty"`
		EstimatedCost float64 `json:"estimated_cost"`
	}

	var items []reorderItem
	err := database.DB.Raw(`
		SELECT p.*, 
		       GREATEST(p.min_stock_alert * 2 - p.stock_quantity, p.min_stock_alert) AS suggested_qty,
		       (GREATEST(p.min_stock_alert * 2 - p.stock_quantity, p.min_stock_alert) * COALESCE(p.cost_price, 0)) AS estimated_cost
		FROM products p
		WHERE p.business_id = ?
		  AND p.min_stock_alert > 0
		  AND p.stock_quantity <= p.min_stock_alert
		  AND p.deleted_at IS NULL
		  AND p.is_active = true
		ORDER BY (p.stock_quantity / NULLIF(p.min_stock_alert, 0)) ASC
	`, businessID).Scan(&items).Error
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":           items,
		"total_products": len(items),
	})
}

func parseInventoryInt(s string) (int, error) {
	var n int
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return 0, nil
		}
		n = n*10 + int(ch-'0')
	}
	return n, nil
}
