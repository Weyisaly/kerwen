package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/ads"
	"caravan/shared/pkg/models/feedback"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/notifications"
	"caravan/shared/pkg/models/subscriptions"
	"caravan/shared/pkg/models/system"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ==================== Subscriptions ====================

func CreateSubscriptionPlan(c *gin.Context) {
	var item subscriptions.SubscriptionPlan
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Icon, "subscriptions/icons", "icon_file", "icon"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid icon image: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateBusinessSubscription(c *gin.Context) {
	createModelSimple[subscriptions.BusinessSubscription](c)
}

func CreateSubscriptionInvoice(c *gin.Context) {
	createModelSimple[subscriptions.SubscriptionInvoice](c)
}

func CreateDeliveryAgentSubscriptionPlan(c *gin.Context) {
	createModelSimple[subscriptions.DeliveryAgentSubscriptionPlan](c)
}

func CreateDeliveryAgentSubscription(c *gin.Context) {
	createModelSimple[subscriptions.DeliveryAgentSubscription](c)
}

func CreateDeliveryAgentSubscriptionInvoice(c *gin.Context) {
	createModelSimple[subscriptions.DeliveryAgentSubscriptionInvoice](c)
}

// ==================== Advertisements ====================

func CreateAdPlacement(c *gin.Context) {
	createModelSimple[ads.AdPlacement](c)
}

func CreateAdvertisement(c *gin.Context) {
	var item ads.Advertisement
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := utils.StoreAdvertisementFiles(c, &item, false); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid advertisement media: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateAdInteraction(c *gin.Context) {
	createModelSimple[ads.AdInteraction](c)
}

// ==================== Feedback ====================

func CreateReview(c *gin.Context) {
	var item feedback.Review
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadMultiImageField(c, &item.Images, "reviews/images", "images_files", "images"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid review images: " + err.Error()})
		return
	}
	if err := uploadVideoField(c, &item.VideoURL, nil, "reviews/videos", "video_file", "video"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid review video: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreatePlatformFeedback(c *gin.Context) {
	var item feedback.PlatformFeedback
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadMultiImageField(c, &item.Attachments, "feedback", "attachments_files", "attachments"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid feedback attachments: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

// ==================== Location & Currencies ====================

func CreateCurrency(c *gin.Context)     { createModelSimple[location.Currency](c) }
func CreateCurrencyRate(c *gin.Context) { createModelSimple[location.CurrencyRate](c) }
func CreateCountry(c *gin.Context)      { createModelSimple[location.Country](c) }
func CreateState(c *gin.Context)        { createModelSimple[location.State](c) }

// CreateCity creates a city, accepting form field `name` with a deprecated `name_tm` fallback.
func CreateCity(c *gin.Context) {
	var item location.City
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(item.Name) == "" {
		// Deprecated: name_tm fallback during transition period.
		if legacy := strings.TrimSpace(c.PostForm("name_tm")); legacy != "" {
			item.Name = legacy
		}
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}
func CreateDistrict(c *gin.Context) { createModelSimple[location.District](c) }
func CreateVillage(c *gin.Context)  { createModelSimple[location.Village](c) }
func CreateStreet(c *gin.Context)   { createModelSimple[location.Street](c) }
func CreateLocation(c *gin.Context) { createModelSimple[location.Location](c) }

// ==================== Notifications ====================

func CreateNotification(c *gin.Context) {
	var item notifications.Notification
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.ImageURL, "notifications/images", "image_file", "image"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid notification image: " + err.Error()})
		return
	}
	if item.ImageURL != "" && item.Image == "" {
		item.Image = item.ImageURL
	}
	if err := uploadImageField(c, &item.IconURL, "notifications/icons", "icon_file", "icon"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid notification icon: " + err.Error()})
		return
	}
	if item.IconURL != "" && item.Icon == "" {
		item.Icon = item.IconURL
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateNotificationPreference(c *gin.Context) {
	createModelSimple[notifications.NotificationPreference](c)
}

// ==================== System ====================

func CreateActiveOTP(c *gin.Context) {
	createModelSimple[system.ActiveOTP](c)
}
