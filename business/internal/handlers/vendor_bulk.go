package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/utils"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Vendor Bulk Product Operations
// ---------------------------------------------------------------

// VendorBulkUpdate updates multiple products at once (price, stock, status, active).
type vendorBulkUpdateItem struct {
	ID            uint                    `json:"id" binding:"required"`
	BasePrice     *float64                `json:"base_price,omitempty"`
	StockQuantity *float64                `json:"stock_quantity,omitempty"`
	IsActive      *bool                   `json:"is_active,omitempty"`
	IsAvailable   *bool                   `json:"is_available,omitempty"`
	Status        *products.ProductStatus `json:"status,omitempty"`
	MinStockAlert *float64                `json:"min_stock_alert,omitempty"`
}

// VendorBulkUpdateRequest is the payload for bulk product updates.
type vendorBulkUpdateRequest struct {
	Items []vendorBulkUpdateItem `json:"items" binding:"required,min=1,max=100"`
}

// VendorBulkUpdate performs bulk updates on multiple products owned by the vendor.
func VendorBulkUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendorBulkUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	tx := database.DB.Begin()
	updated := 0
	errors := []string{}

	for _, item := range req.Items {
		// Verify product ownership
		var p products.Product
		if err := tx.Where("business_id = ? AND id = ?", businessID, item.ID).
			First(&p).Error; err != nil {
			errors = append(errors, "product "+formatUint(item.ID)+" not found or not owned")
			continue
		}

		updates := map[string]any{}
		if item.BasePrice != nil {
			updates["base_price"] = *item.BasePrice
		}
		if item.StockQuantity != nil {
			updates["stock_quantity"] = *item.StockQuantity
		}
		if item.IsActive != nil {
			updates["is_active"] = *item.IsActive
		}
		if item.IsAvailable != nil {
			updates["is_available"] = *item.IsAvailable
		}
		if item.Status != nil {
			updates["status"] = *item.Status
		}
		if item.MinStockAlert != nil {
			updates["min_stock_alert"] = *item.MinStockAlert
		}

		if len(updates) > 0 {
			if err := tx.Model(&p).Updates(updates).Error; err != nil {
				errors = append(errors, "product "+formatUint(item.ID)+" update failed")
				continue
			}
			updated++
		}
	}

	if len(errors) > 0 {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "some updates failed",
			"updated": updated,
			"errors":  errors,
		})
		return
	}

	if err := tx.Commit().Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "bulk update completed", "updated": updated})
}

// VendorBulkStockUpdate updates stock for multiple products/variants at once.
type vendorBulkStockItem struct {
	ProductID uint    `json:"product_id" binding:"required"`
	VariantID *uint   `json:"variant_id,omitempty"`
	Quantity  float64 `json:"quantity" binding:"required"` // positive = restock, negative = deduct
	Reason    string  `json:"reason" binding:"required"`   // RESTOCK, SALE, DAMAGE, CORRECTION
}

// VendorBulkStockRequest is the payload for bulk stock updates.
type vendorBulkStockRequest struct {
	Items []vendorBulkStockItem `json:"items" binding:"required,min=1,max=100"`
}

// VendorBulkStockUpdate performs bulk stock adjustments on products/variants owned by the vendor.
func VendorBulkStockUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendorBulkStockRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Note: reason is per-item; validate all
	for _, it := range req.Items {
		r := strings.ToUpper(strings.TrimSpace(it.Reason))
		if r != "RESTOCK" && r != "SALE" && r != "DAMAGE" && r != "CORRECTION" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "reason must be RESTOCK, SALE, DAMAGE, or CORRECTION"})
			return
		}
	}

	tx := database.DB.Begin()
	updated := 0
	errs := []string{}

	for _, it := range req.Items {
		r := strings.ToUpper(strings.TrimSpace(it.Reason))

		// Verify product ownership
		var p products.Product
		if err := tx.Where("business_id = ? AND id = ?", businessID, it.ProductID).
			First(&p).Error; err != nil {
			errs = append(errs, "product "+formatUint(it.ProductID)+" not found")
			continue
		}

		if it.VariantID != nil {
			var v products.ProductVariant
			if err := tx.Where("product_id = ? AND id = ?", p.ID, *it.VariantID).
				First(&v).Error; err != nil {
				errs = append(errs, "variant "+formatUint(*it.VariantID)+" not found")
				continue
			}
			switch r {
			case "RESTOCK":
				v.StockQuantity += it.Quantity
			case "SALE", "DAMAGE":
				v.StockQuantity -= it.Quantity
				if v.StockQuantity < 0 {
					v.StockQuantity = 0
				}
			case "CORRECTION":
				v.StockQuantity = it.Quantity
			}
			if err := tx.Save(&v).Error; err != nil {
				errs = append(errs, "variant "+formatUint(*it.VariantID)+" update failed")
				continue
			}
		} else {
			switch r {
			case "RESTOCK":
				p.StockQuantity += it.Quantity
			case "SALE", "DAMAGE":
				p.StockQuantity -= it.Quantity
				if p.StockQuantity < 0 {
					p.StockQuantity = 0
				}
			case "CORRECTION":
				p.StockQuantity = it.Quantity
			}
			if err := tx.Save(&p).Error; err != nil {
				errs = append(errs, "product "+formatUint(it.ProductID)+" update failed")
				continue
			}
		}
		updated++
	}

	if len(errs) > 0 {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "some stock updates failed",
			"updated": updated,
			"errors":  errs,
		})
		return
	}

	if err := tx.Commit().Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "bulk stock update completed", "updated": updated})
}

// formatUint formats a uint as a string for error messages.
func formatUint(v uint) string {
	return strconv.FormatUint(uint64(v), 10)
}
