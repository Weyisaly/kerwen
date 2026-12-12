package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/utils"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Bulk Operations
// ---------------------------------------------------------------

// PharmacyBulkUpdate performs bulk updates on products.
func PharmacyBulkUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type bulkReq struct {
		ProductIDs []uint         `json:"product_ids" binding:"required"`
		Updates    map[string]any `json:"updates" binding:"required"`
	}
	var req bulkReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(req.ProductIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "product_ids required"})
		return
	}

	if len(req.Updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "updates required"})
		return
	}

	// Verify all products belong to this business
	var count int64
	database.DB.Model(&products.Product{}).
		Where("business_id = ? AND id IN ?", businessID, req.ProductIDs).
		Count(&count)

	if count != int64(len(req.ProductIDs)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "some products not found or not owned by this business"})
		return
	}

	// Remove fields that shouldn't be bulk updated
	delete(req.Updates, "id")
	delete(req.Updates, "business_id")
	delete(req.Updates, "code")
	delete(req.Updates, "slug")
	delete(req.Updates, "created_at")
	delete(req.Updates, "updated_at")

	if err := database.DB.Model(&products.Product{}).
		Where("id IN ?", req.ProductIDs).
		Updates(req.Updates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "products updated", "count": count})
}

// PharmacyBulkStockUpdate performs bulk stock updates.
func PharmacyBulkStockUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type stockReq struct {
		Items []struct {
			ProductID uint    `json:"product_id" binding:"required"`
			VariantID *uint   `json:"variant_id,omitempty"`
			Stock     float64 `json:"stock_quantity" binding:"required,gte=0"`
		} `json:"items" binding:"required"`
	}
	var req stockReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(req.Items) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "items required"})
		return
	}

	tx := database.DB.Begin()
	updated := 0

	for _, item := range req.Items {
		// Verify product ownership
		var p products.Product
		if err := tx.Select("id", "business_id").Where("business_id = ?", businessID).
			First(&p, item.ProductID).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusBadRequest, gin.H{"error": "product not found: " + strconv.FormatUint(uint64(item.ProductID), 10)})
			return
		}

		if item.VariantID != nil {
			var v products.ProductVariant
			if err := tx.Where("product_id = ? AND id = ?", p.ID, *item.VariantID).First(&v).Error; err != nil {
				tx.Rollback()
				c.JSON(http.StatusBadRequest, gin.H{"error": "variant not found"})
				return
			}
			v.StockQuantity = item.Stock
			if err := tx.Save(&v).Error; err != nil {
				tx.Rollback()
				utils.InternalError(c, err)
				return
			}
		} else {
			p.StockQuantity = item.Stock
			if err := tx.Save(&p).Error; err != nil {
				tx.Rollback()
				utils.InternalError(c, err)
				return
			}
		}
		updated++
	}

	if err := tx.Commit().Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "stock updated", "updated": updated})
}
