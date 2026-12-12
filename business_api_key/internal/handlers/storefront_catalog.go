package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// scopedSellableProducts is the common storefront query. The tenant ID always
// comes from the validated business API key, never from a request parameter.
func scopedSellableProducts(businessID uint) *gorm.DB {
	now := time.Now().UTC()
	return database.DB.Model(&products.Product{}).
		Where("products.business_id = ?", businessID).
		Where(products.SellableSQLPredicate("products"), now).
		Preload("Category").
		Preload("AdditionalCategories").
		Preload("Brand").
		Preload("ProductType").
		Preload("Variants", "deleted_at IS NULL AND is_active = TRUE")
}

func applyStorefrontProductFilters(c *gin.Context, q *gorm.DB, categoryID string) (*gorm.DB, bool) {
	if categoryID == "" {
		categoryID = strings.TrimSpace(c.Query("category_id"))
	}
	if categoryID != "" {
		id, err := strconv.ParseUint(categoryID, 10, 64)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "category_id must be a positive integer"})
			return q, false
		}
		q = q.Where(`(products.category_id = ? OR EXISTS (
			SELECT 1 FROM product_additional_categories pac
			WHERE pac.product_id = products.id AND pac.product_category_id = ?
		))`, id, id)
	}

	if brandID := strings.TrimSpace(c.Query("brand_id")); brandID != "" {
		id, err := strconv.ParseUint(brandID, 10, 64)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "brand_id must be a positive integer"})
			return q, false
		}
		q = q.Where("products.brand_id = ?", id)
	}
	if featured := strings.TrimSpace(c.Query("is_featured")); featured != "" {
		q = q.Where("products.is_featured = ?", featured == "true" || featured == "1")
	}
	if b2b := strings.TrimSpace(c.Query("is_b2b")); b2b != "" {
		q = q.Where("products.is_b2b = ?", b2b == "true" || b2b == "1")
	}
	if query := strings.TrimSpace(c.Query("q")); query != "" {
		pattern := "%" + query + "%"
		q = q.Where("(products.name ILIKE ? OR products.short_description ILIKE ? OR products.description ILIKE ? OR products.sku ILIKE ? OR products.barcode ILIKE ?)", pattern, pattern, pattern, pattern, pattern)
	}
	if query := strings.TrimSpace(c.Query("search")); query != "" {
		pattern := "%" + query + "%"
		q = q.Where("(products.name ILIKE ? OR products.short_description ILIKE ? OR products.description ILIKE ? OR products.sku ILIKE ? OR products.barcode ILIKE ?)", pattern, pattern, pattern, pattern, pattern)
	}
	for _, bound := range []struct {
		name string
		op   string
	}{{"min_price", ">="}, {"max_price", "<="}} {
		if raw := strings.TrimSpace(c.Query(bound.name)); raw != "" {
			value, err := strconv.ParseFloat(raw, 64)
			if err != nil || value < 0 {
				c.JSON(http.StatusBadRequest, gin.H{"error": bound.name + " must be a non-negative number"})
				return q, false
			}
			q = q.Where("products.base_price "+bound.op+" ?", value)
		}
	}
	return q, true
}

// ListStorefrontProducts lists only sellable products owned by the API key's business.
func ListStorefrontProducts(c *gin.Context) {
	q, ok := applyStorefrontProductFilters(c, scopedSellableProducts(middleware.GetAPIKeyBusinessID(c)), "")
	if !ok {
		return
	}
	utils.RespondPaginated[products.Product](c, q, "id", "name", "base_price", "rating", "sale_count", "created_at")
}

// ListStorefrontCategoryProducts lists sellable products in a primary or additional category.
func ListStorefrontCategoryProducts(c *gin.Context) {
	q, ok := applyStorefrontProductFilters(c, scopedSellableProducts(middleware.GetAPIKeyBusinessID(c)), c.Param("id"))
	if !ok {
		return
	}
	utils.RespondPaginated[products.Product](c, q, "id", "name", "base_price", "rating", "sale_count", "created_at")
}

// SearchStorefrontProducts searches the current business catalog only.
func SearchStorefrontProducts(c *gin.Context) {
	if strings.TrimSpace(c.Query("q")) == "" && strings.TrimSpace(c.Query("search")) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "q is required"})
		return
	}
	ListStorefrontProducts(c)
}

// SuggestStorefrontProducts returns autocomplete names from this business catalog.
func SuggestStorefrontProducts(c *gin.Context) {
	query := strings.TrimSpace(c.Query("q"))
	if len([]rune(query)) < 2 {
		c.JSON(http.StatusOK, gin.H{"data": []string{}})
		return
	}
	pattern := "%" + query + "%"
	var names []string
	err := scopedSellableProducts(middleware.GetAPIKeyBusinessID(c)).
		Where("products.name ILIKE ?", pattern).
		Distinct("products.name").
		Order("products.name ASC").
		Limit(10).
		Pluck("products.name", &names).Error
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": names})
}

// ListStorefrontFeaturedProducts returns featured, sellable products from this business only.
func ListStorefrontFeaturedProducts(c *gin.Context) {
	q := scopedSellableProducts(middleware.GetAPIKeyBusinessID(c)).
		Where("products.is_featured = TRUE").
		Order("products.rating DESC").
		Order("products.sale_count DESC")
	utils.RespondPaginated[products.Product](c, q, "id", "name", "base_price", "rating", "sale_count", "created_at")
}

// ListStorefrontTrendingProducts returns this business's best-selling sellable products.
func ListStorefrontTrendingProducts(c *gin.Context) {
	q := scopedSellableProducts(middleware.GetAPIKeyBusinessID(c)).
		Order("products.sale_count DESC").
		Order("products.rating DESC")
	utils.RespondPaginated[products.Product](c, q, "id", "name", "base_price", "rating", "sale_count", "created_at")
}

// GetStorefrontProduct returns a sellable product only when it belongs to this business.
func GetStorefrontProduct(c *gin.Context) {
	var product products.Product
	err := scopedSellableProducts(middleware.GetAPIKeyBusinessID(c)).
		Where("products.id = ?", c.Param("id")).
		First(&product).Error
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": product})
}
