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

func UpdateProductType(c *gin.Context) {
	var item products.ProductType
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product type not found"})
		return
	}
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
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateProductCategory(c *gin.Context) {
	var item products.ProductCategory
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product category not found"})
		return
	}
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
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateProductAttribute(c *gin.Context) {
	updateModelSimple[products.ProductAttribute](c)
}

func UpdateBrand(c *gin.Context) {
	var item products.Brand
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "brand not found"})
		return
	}
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Logo, "brands/logos", "logo_file", "logo"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid logo image: " + err.Error()})
		return
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateProduct(c *gin.Context) {
	var item products.Product
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}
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
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateProductVariant(c *gin.Context) {
	var item products.ProductVariant
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product variant not found"})
		return
	}
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Image, "products/variants", "image_file", "image"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid variant image: " + err.Error()})
		return
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// ==================== Orders ====================

func UpdateOrder(c *gin.Context) {
	var item orders.Order
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.CourierProofPhoto, "orders/proofs", "courier_proof_photo_file", "courier_proof_photo"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid proof photo: " + err.Error()})
		return
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateOrderItem(c *gin.Context)          { updateModelSimple[orders.OrderItem](c) }
func UpdateOrderStatusHistory(c *gin.Context) { updateModelSimple[orders.OrderStatusHistory](c) }
func UpdateRecentlyViewed(c *gin.Context)     { updateModelSimple[orders.RecentlyViewed](c) }
func UpdateSearchHistory(c *gin.Context)      { updateModelSimple[orders.SearchHistory](c) }
func UpdateProductAlert(c *gin.Context)       { updateModelSimple[orders.ProductAlert](c) }
func UpdateRecurringList(c *gin.Context)      { updateModelSimple[orders.RecurringList](c) }
func UpdateRecurringListItem(c *gin.Context)  { updateModelSimple[orders.RecurringListItem](c) }
func UpdateSavedRoute(c *gin.Context)         { updateModelSimple[orders.SavedRoute](c) }
func UpdateDeliveryStop(c *gin.Context)       { updateModelSimple[orders.DeliveryStop](c) }

func UpdateOrderClaim(c *gin.Context) {
	var item orders.OrderClaim
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order claim not found"})
		return
	}
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.PhotoURL, "claims", "photo_file", "photo_url"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid claim photo: " + err.Error()})
		return
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateCustomerReport(c *gin.Context) { updateModelSimple[orders.CustomerReport](c) }

// ==================== Delivery ====================

func UpdateDeliveryZone(c *gin.Context)         { updateModelSimple[delivery.DeliveryZone](c) }
func UpdateDeliveryAgentZone(c *gin.Context)    { updateModelSimple[delivery.DeliveryAgentZone](c) }
func UpdateBusinessDeliveryZone(c *gin.Context) { updateModelSimple[delivery.BusinessDeliveryZone](c) }
func UpdateDeliveryRate(c *gin.Context)         { updateModelSimple[delivery.DeliveryRate](c) }

func UpdateDeliveryCall(c *gin.Context) {
	var item delivery.DeliveryCall
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery_agent call not found"})
		return
	}
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.ProofPhoto, "drivers/proof", "proof_photo_file", "proof_photo"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid proof photo: " + err.Error()})
		return
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// ==================== Finance ====================

func UpdateB2BCreditAgreement(c *gin.Context) { updateModelSimple[finance.B2BCreditAgreement](c) }
