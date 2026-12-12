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

func UpdateSubscriptionPlan(c *gin.Context) {
	var item subscriptions.SubscriptionPlan
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription plan not found"})
		return
	}
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Icon, "subscriptions/icons", "icon_file", "icon"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid icon image: " + err.Error()})
		return
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateBusinessSubscription(c *gin.Context) {
	updateModelSimple[subscriptions.BusinessSubscription](c)
}

func UpdateSubscriptionInvoice(c *gin.Context) {
	updateModelSimple[subscriptions.SubscriptionInvoice](c)
}

func UpdateDeliveryAgentSubscriptionPlan(c *gin.Context) {
	updateModelSimple[subscriptions.DeliveryAgentSubscriptionPlan](c)
}

func UpdateDeliveryAgentSubscription(c *gin.Context) {
	updateModelSimple[subscriptions.DeliveryAgentSubscription](c)
}

func UpdateDeliveryAgentSubscriptionInvoice(c *gin.Context) {
	updateModelSimple[subscriptions.DeliveryAgentSubscriptionInvoice](c)
}

// ==================== Advertisements ====================

func UpdateAdPlacement(c *gin.Context) {
	updateModelSimple[ads.AdPlacement](c)
}

func UpdateAdvertisement(c *gin.Context) {
	var item ads.Advertisement
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "advertisement not found"})
		return
	}
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := utils.StoreAdvertisementFiles(c, &item, false); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid advertisement media: " + err.Error()})
		return
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateAdInteraction(c *gin.Context) {
	updateModelSimple[ads.AdInteraction](c)
}

// ==================== Feedback ====================

func UpdateReview(c *gin.Context) {
	var item feedback.Review
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "review not found"})
		return
	}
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
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdatePlatformFeedback(c *gin.Context) {
	var item feedback.PlatformFeedback
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "platform feedback not found"})
		return
	}
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadMultiImageField(c, &item.Attachments, "feedback", "attachments_files", "attachments"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid feedback attachments: " + err.Error()})
		return
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// ==================== Location & Currencies ====================

func UpdateCurrency(c *gin.Context)     { updateModelSimple[location.Currency](c) }
func UpdateCurrencyRate(c *gin.Context) { updateModelSimple[location.CurrencyRate](c) }
func UpdateCountry(c *gin.Context)      { updateModelSimple[location.Country](c) }
func UpdateState(c *gin.Context)        { updateModelSimple[location.State](c) }

// UpdateCity updates a city, accepting form field `name` with a deprecated `name_tm` fallback.
func UpdateCity(c *gin.Context) {
	var item location.City
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "record not found"})
		return
	}
	prevName := item.Name
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(c.PostForm("name")) == "" {
		// Deprecated: name_tm fallback during transition period.
		if legacy := strings.TrimSpace(c.PostForm("name_tm")); legacy != "" {
			item.Name = legacy
		} else if item.Name == "" {
			item.Name = prevName
		}
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}
func UpdateDistrict(c *gin.Context) { updateModelSimple[location.District](c) }
func UpdateVillage(c *gin.Context)  { updateModelSimple[location.Village](c) }
func UpdateStreet(c *gin.Context)   { updateModelSimple[location.Street](c) }
func UpdateLocation(c *gin.Context) { updateModelSimple[location.Location](c) }

// ==================== Notifications ====================

func UpdateNotification(c *gin.Context) {
	var item notifications.Notification
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "notification not found"})
		return
	}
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
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateNotificationPreference(c *gin.Context) {
	updateModelSimple[notifications.NotificationPreference](c)
}

// ==================== System ====================

func UpdateActiveOTP(c *gin.Context) {
	updateModelSimple[system.ActiveOTP](c)
}
