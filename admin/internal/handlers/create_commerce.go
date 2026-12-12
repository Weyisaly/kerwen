package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/finance"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/utils"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ==================== Products ====================

func CreateProductType(c *gin.Context) {
	var item products.ProductType
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Icon, "product-types/icons", "icon_file", "icon"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid icon image: " + err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Image, "product-types", "image_file", "image"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid image: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateProductCategory(c *gin.Context) {
	var item products.ProductCategory
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Icon, "product-categories/icons", "icon_file", "icon"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid icon image: " + err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Image, "product-categories", "image_file", "image"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid image: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateProductAttribute(c *gin.Context) {
	createModelSimple[products.ProductAttribute](c)
}

func CreateBrand(c *gin.Context) {
	var item products.Brand
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Logo, "brands/logos", "logo_file", "logo"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid logo image: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateProduct(c *gin.Context) {
	var item products.Product
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.MainImage, "products/images", "main_image_file", "main_image"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid main image: " + err.Error()})
		return
	}
	if err := uploadMultiImageField(c, &item.Images, "products/images", "images_files", "images"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid gallery images: " + err.Error()})
		return
	}
	if err := uploadVideoField(c, &item.VideoURL, &item.MainImage, "products/videos", "video_file", "video"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid video upload: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateProductVariant(c *gin.Context) {
	var item products.ProductVariant
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Image, "products/variants", "image_file", "image"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid variant image: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

// ==================== Orders ====================

func CreateOrder(c *gin.Context) {
	var item orders.Order
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.CourierProofPhoto, "orders/proofs", "courier_proof_photo_file", "courier_proof_photo"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid proof photo: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateOrderItem(c *gin.Context)          { createModelSimple[orders.OrderItem](c) }
func CreateOrderStatusHistory(c *gin.Context) { createModelSimple[orders.OrderStatusHistory](c) }
func CreateRecentlyViewed(c *gin.Context)     { createModelSimple[orders.RecentlyViewed](c) }
func CreateSearchHistory(c *gin.Context)      { createModelSimple[orders.SearchHistory](c) }
func CreateProductAlert(c *gin.Context)       { createModelSimple[orders.ProductAlert](c) }
func CreateRecurringList(c *gin.Context)      { createModelSimple[orders.RecurringList](c) }
func CreateRecurringListItem(c *gin.Context)  { createModelSimple[orders.RecurringListItem](c) }
func CreateSavedRoute(c *gin.Context)         { createModelSimple[orders.SavedRoute](c) }
func CreateDeliveryStop(c *gin.Context)       { createModelSimple[orders.DeliveryStop](c) }

func CreateOrderClaim(c *gin.Context) {
	var item orders.OrderClaim
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.PhotoURL, "claims", "photo_file", "photo_url"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid claim photo: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateCustomerReport(c *gin.Context) { createModelSimple[orders.CustomerReport](c) }

// ==================== Delivery ====================

func CreateDeliveryZone(c *gin.Context)         { createModelSimple[delivery.DeliveryZone](c) }
func CreateDeliveryAgentZone(c *gin.Context)    { createModelSimple[delivery.DeliveryAgentZone](c) }
func CreateBusinessDeliveryZone(c *gin.Context) { createModelSimple[delivery.BusinessDeliveryZone](c) }
func CreateDeliveryRate(c *gin.Context)         { createModelSimple[delivery.DeliveryRate](c) }

func CreateDeliveryCall(c *gin.Context) {
	var item delivery.DeliveryCall
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.ProofPhoto, "drivers/proof", "proof_photo_file", "proof_photo"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid proof photo: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

// ==================== Finance ====================

func CreateB2BCreditAgreement(c *gin.Context) { createModelSimple[finance.B2BCreditAgreement](c) }
