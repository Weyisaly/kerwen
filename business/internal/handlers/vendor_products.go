package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------
// Vendor Product Catalog (CRUD scoped to the authenticated business)
// ---------------------------------------------------------------

// VendorProductList returns the authenticated vendor's products with filtering,
// search, and pagination.
func VendorProductList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&products.Product{}).Where("business_id = ?", businessID)

	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR sku ILIKE ? OR barcode ILIKE ? OR code ILIKE ?", like, like, like, like)
	}

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", products.ProductStatus(status))
	}
	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_active = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("is_available")); raw != "" {
		q = q.Where("is_available = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("low_stock")); raw == "true" {
		q = q.Where("min_stock_alert > 0 AND stock_quantity <= min_stock_alert")
	}
	if raw := strings.TrimSpace(c.Query("is_b2b")); raw != "" {
		q = q.Where("is_b2b = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("category_id")); raw != "" {
		q = q.Where("category_id = ?", raw)
	}
	if raw := strings.TrimSpace(c.Query("brand_id")); raw != "" {
		q = q.Where("brand_id = ?", raw)
	}
	q = ApplyCreatedRangeParamsIfSupported(c, q, "created_at")

	// Preloads for rich list responses
	q = q.Preload("Category").Preload("Brand").Preload("Variants")

	utils.RespondPaginated[products.Product](c, q, "name", "base_price", "stock_quantity", "created_at")
}

// VendorProductGet returns a single product owned by the authenticated vendor.
func VendorProductGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var p products.Product
	if err := database.DB.
		Preload("Category").
		Preload("Brand").
		Preload("Variants").
		Where("business_id = ?", businessID).
		First(&p, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": p})
}

// VendorProductCreate creates a new product for the authenticated vendor.
// Supports JSON and multipart/form-data (main image + gallery images).
func VendorProductCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var p products.Product
	if err := utils.BindAny(c, &p); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	p.BusinessID = businessID
	if p.Status == "" {
		p.Status = products.ProductStatusDraft
	}
	if p.CurrencyCode == "" {
		p.CurrencyCode = "TMT"
	}

	// Handle multipart image uploads
	if ct := c.GetHeader("Content-Type"); ct != "" && strings.Contains(ct, "multipart/form-data") {
		if err := uploadImageField(c, &p.MainImage, "products/main", "main_image", "image"); err != nil {
			utils.UploadFailure(c, err)
			return
		}
		if err := uploadMultiImageField(c, &p.Images, "products/gallery", "images", "gallery"); err != nil {
			utils.UploadFailure(c, err)
			return
		}
		if err := uploadVideoField(c, &p.VideoURL, nil, "products/videos", "video"); err != nil {
			utils.UploadFailure(c, err)
			return
		}
	}

	if err := database.DB.Create(&p).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Category").Preload("Brand").Preload("Variants").First(&p, p.ID)
	c.JSON(http.StatusCreated, gin.H{"message": "product created", "data": p})
}

// VendorProductUpdate updates a product owned by the authenticated vendor.
func VendorProductUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var p products.Product
	if err := database.DB.Where("business_id = ?", businessID).First(&p, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	if err := utils.BindAny(c, &p); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	p.BusinessID = businessID // enforce ownership

	// Handle multipart image uploads on update
	if ct := c.GetHeader("Content-Type"); ct != "" && strings.Contains(ct, "multipart/form-data") {
		if err := uploadImageField(c, &p.MainImage, "products/main", "main_image", "image"); err != nil {
			utils.UploadFailure(c, err)
			return
		}
		if err := uploadMultiImageField(c, &p.Images, "products/gallery", "images", "gallery"); err != nil {
			utils.UploadFailure(c, err)
			return
		}
		if err := uploadVideoField(c, &p.VideoURL, nil, "products/videos", "video"); err != nil {
			utils.UploadFailure(c, err)
			return
		}
	}

	if err := database.DB.Save(&p).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Category").Preload("Brand").Preload("Variants").First(&p, p.ID)
	c.JSON(http.StatusOK, gin.H{"message": "product updated", "data": p})
}

// VendorProductDelete soft-deletes a product owned by the authenticated vendor.
// Vendors cannot hard-delete; use Archive/Unarchive instead.
func VendorProductDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var p products.Product
	if err := database.DB.Where("business_id = ?", businessID).First(&p, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	if err := database.DB.Delete(&p).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "product deleted"})
}

// VendorProductArchive archives (hides) a product without deleting it.
func VendorProductArchive(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var p products.Product
	if err := database.DB.Where("business_id = ?", businessID).First(&p, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	if err := p.Archive(database.DB); err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "product archived", "status": p.Status})
}

// VendorProductUnarchive restores an archived product to draft.
func VendorProductUnarchive(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var p products.Product
	if err := database.DB.Where("business_id = ?", businessID).First(&p, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	if err := p.Unarchive(database.DB); err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "product restored", "status": p.Status})
}

// ---------------------------------------------------------------
// Product Variants (vendor-scoped)
// ---------------------------------------------------------------

// VendorVariantList lists variants for one of the vendor's products.
func VendorVariantList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Verify product ownership first
	var p products.Product
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&p, c.Param("product_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	q := database.DB.Model(&products.ProductVariant{}).Where("product_id = ?", p.ID)
	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_active = ?", raw == "true" || raw == "1")
	}
	utils.RespondPaginated[products.ProductVariant](c, q, "sku", "stock_quantity", "created_at")
}

// VendorVariantCreate adds a variant to one of the vendor's products.
func VendorVariantCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var p products.Product
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&p, c.Param("product_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	var v products.ProductVariant
	if err := utils.BindAny(c, &v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	v.ProductID = p.ID

	if ct := c.GetHeader("Content-Type"); ct != "" && strings.Contains(ct, "multipart/form-data") {
		if err := uploadImageField(c, &v.Image, "variants/images", "image", "variant_image"); err != nil {
			utils.UploadFailure(c, err)
			return
		}
	}

	if err := database.DB.Create(&v).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "variant created", "data": v})
}

// VendorVariantUpdate updates a variant belonging to one of the vendor's products.
func VendorVariantUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Verify product ownership
	var p products.Product
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&p, c.Param("product_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	var v products.ProductVariant
	if err := database.DB.Where("product_id = ? AND id = ?", p.ID, c.Param("id")).First(&v).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "variant not found"})
		return
	}

	if err := utils.BindAny(c, &v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	v.ProductID = p.ID

	if ct := c.GetHeader("Content-Type"); ct != "" && strings.Contains(ct, "multipart/form-data") {
		if err := uploadImageField(c, &v.Image, "variants/images", "image", "variant_image"); err != nil {
			utils.UploadFailure(c, err)
			return
		}
	}

	if err := database.DB.Save(&v).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "variant updated", "data": v})
}

// VendorVariantDelete removes a variant belonging to one of the vendor's products.
func VendorVariantDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var p products.Product
	if err := database.DB.Select("id", "business_id").Where("business_id = ?", businessID).
		First(&p, c.Param("product_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	var v products.ProductVariant
	if err := database.DB.Where("product_id = ? AND id = ?", p.ID, c.Param("id")).First(&v).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "variant not found"})
		return
	}

	if err := database.DB.Delete(&v).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "variant deleted"})
}

// ---------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------

// ApplyCreatedRangeParamsIfSupported applies created_from / created_to filters when
// the underlying model exposes created_at. It is a thin wrapper so vendor handlers
// stay concise; list_helpers.go's applyCreatedRangeParams is reused via a type-safe
// indirection to avoid import cycles.
func ApplyCreatedRangeParamsIfSupported(c *gin.Context, q *gorm.DB, col string) *gorm.DB {
	fromStr := strings.TrimSpace(c.Query("created_from"))
	if fromStr != "" {
		if t, err := parseFlexibleTime(fromStr, false); err == nil {
			q = q.Where(col+" >= ?", t)
		}
	}
	toStr := strings.TrimSpace(c.Query("created_to"))
	if toStr != "" {
		if t, err := parseFlexibleTime(toStr, true); err == nil {
			q = q.Where(col+" <= ?", t)
		}
	}
	return q
}
