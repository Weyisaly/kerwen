package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/notifications"
	"caravan/shared/pkg/utils"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Notifications
// ---------------------------------------------------------------

// PharmacyNotificationList returns the pharmacy's notifications.
func PharmacyNotificationList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&notifications.Notification{}).
		Where("recipient_type = ? AND recipient_id = ?", notifications.RecipientBusiness, businessID).
		Order("created_at DESC")

	utils.RespondPaginated[notifications.Notification](c, q, "title", "category", "is_read", "created_at")
}

// PharmacyNotificationGet returns a single notification.
func PharmacyNotificationGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var notif notifications.Notification
	if err := database.DB.Where("recipient_type = ? AND recipient_id = ?", notifications.RecipientBusiness, businessID).
		First(&notif, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "notification not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": notif})
}

// PharmacyNotificationPreferenceGet returns the pharmacy's notification preferences.
func PharmacyNotificationPreferenceGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var pref notifications.NotificationPreference
	if err := database.DB.Where("recipient_type = ? AND recipient_id = ?", notifications.RecipientBusiness, businessID).First(&pref).Error; err != nil {
		// Return defaults if not found
		pref = notifications.NotificationPreference{
			RecipientType:     notifications.RecipientBusiness,
			RecipientID:       businessID,
			AllowPush:         true,
			AllowSMS:          true,
			AllowEmail:        true,
			AllowOrderUpdates: true,
			AllowPromos:       true,
			AllowSystemAlerts: true,
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": pref})
}
