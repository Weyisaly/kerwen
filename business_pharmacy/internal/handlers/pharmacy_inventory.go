package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Inventory Management
// ---------------------------------------------------------------

// PharmacyInventoryList returns the authenticated pharmacy's inventory with filtering and pagination.
func PharmacyInventoryList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&products.Product{}).Where("business_id = ?", businessID)

	if raw := strings.TrimSpace(c.Query("low_stock")); raw == "true" {
		q = q.Where("min_stock_alert > 0 AND stock_quantity <= min_stock_alert")
	}
	if raw := strings.TrimSpace(c.Query("out_of_stock")); raw == "true" {
		q = q.Where("stock_quantity <= 0")
	}
	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_active = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("is_b2b")); raw != "" {
		q = q.Where("is_b2b = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("category_id")); raw != "" {
		q = q.Where("category_id = ?", raw)
	}
	if raw := strings.TrimSpace(c.Query("expiring_days")); raw != "" {
		if days, err := strconv.Atoi(raw); err == nil && days > 0 {
			cutoff := time.Now().UTC().AddDate(0, 0, days)
			q = q.Where("expiry_date IS NOT NULL AND expiry_date <= ?", cutoff)
		}
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR sku ILIKE ? OR barcode ILIKE ?", like, like, like)
	}

	q = q.Preload("Category").Preload("Variants").Order("name ASC")

	utils.RespondPaginated[products.Product](c, q, "name", "stock_quantity", "min_stock_alert", "created_at")
}

// PharmacyStockAdjustment adjusts the stock quantity for a product or variant.
func PharmacyStockAdjustment(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorStockAdjustmentRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify product ownership
	var p products.Product
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&p, req.ProductID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	tx := database.DB.Begin()

	if req.VariantID != nil {
		// Adjust variant stock
		var v products.ProductVariant
		if err := tx.Where("product_id = ? AND id = ?", p.ID, *req.VariantID).First(&v).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusNotFound, gin.H{"error": "variant not found"})
			return
		}
		v.StockQuantity = req.StockQuantity
		if err := tx.Save(&v).Error; err != nil {
			tx.Rollback()
			utils.InternalError(c, err)
			return
		}
	} else {
		// Adjust product stock
		p.StockQuantity = req.StockQuantity
		if err := tx.Save(&p).Error; err != nil {
			tx.Rollback()
			utils.InternalError(c, err)
			return
		}
	}

	// Record stock adjustment in history (could be extended to a separate table)
	if req.ReferenceID != nil && req.ReferenceType != "" {
		// Could create a StockAdjustment record here
	}

	if err := tx.Commit().Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "stock adjusted", "product_id": p.ID, "stock_quantity": req.StockQuantity})
}

// PharmacyLowStockAlerts returns products with low stock.
func PharmacyLowStockAlerts(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&products.Product{}).
		Where("business_id = ? AND min_stock_alert > 0 AND stock_quantity <= min_stock_alert AND is_active = ?", businessID, true).
		Preload("Category").Preload("Variants")

	utils.RespondPaginated[products.Product](c, q, "name", "stock_quantity", "min_stock_alert", "created_at")
}

// PharmacyExpiringProducts returns products nearing expiry.
func PharmacyExpiringProducts(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	days := 7
	if raw := strings.TrimSpace(c.Query("days")); raw != "" {
		if d, err := strconv.Atoi(raw); err == nil && d > 0 {
			days = d
		}
	}

	cutoff := time.Now().UTC().AddDate(0, 0, days)

	q := database.DB.Model(&products.Product{}).
		Where("business_id = ? AND expiry_date IS NOT NULL AND expiry_date <= ? AND is_active = ?", businessID, cutoff, true).
		Preload("Category").Preload("Variants").
		Order("expiry_date ASC")

	utils.RespondPaginated[products.Product](c, q, "name", "expiry_date", "stock_quantity", "created_at")
}

// PharmacyReorderNeeded returns products that need reordering based on stock levels.
func PharmacyReorderNeeded(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&products.Product{}).
		Where("business_id = ? AND min_stock_alert > 0 AND stock_quantity <= min_stock_alert * 1.5 AND is_active = ?", businessID, true).
		Preload("Category").Preload("Variants").
		Order("stock_quantity ASC")

	utils.RespondPaginated[products.Product](c, q, "name", "stock_quantity", "min_stock_alert", "created_at")
}
