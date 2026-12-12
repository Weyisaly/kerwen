package handlers

import (
	"caravan/pkg/database"
	"caravan/pkg/middleware"
	"caravan/pkg/models/notifications"
	"caravan/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== PUSH NOTIFICATIONS ====================

// RegisterPushDevice registers a device for push notifications.
func RegisterPushDevice(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		Token      string `json:"token" binding:"required"`
		Provider   string `json:"provider" binding:"required"` // firebase, apns, webpush
		Platform   string `json:"platform"`                    // ios, android, web
		AppVersion string `json:"app_version"`
		DeviceModel string `json:"device_model"`
		OSVersion  string `json:"os_version"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	provider := notifications.PushProvider(strings.ToUpper(req.Provider))
	validProviders := map[string]bool{
		"FIREBASE": true,
		"APNS":     true,
		"WEBPUSH":  true,
		"EXPO":     true,
	}
	if !validProviders[string(provider)] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid provider"})
		return
	}

	device, err := notifications.RegisterDevice(database.DB, customerID, req.Token, provider, req.Platform, req.AppVersion, req.DeviceModel, req.OSVersion)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": deviceToResponse(device)})
}

// UnregisterPushDevice unregisters a push device.
func UnregisterPushDevice(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		Token string `json:"token" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := notifications.UnregisterDevice(database.DB, customerID, req.Token); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "device unregistered"})
}

// GetPushDevices returns all registered push devices for the customer.
func GetPushDevices(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	devices, err := notifications.GetActiveDevices(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(devices))
	for _, d := range devices {
		items = append(items, deviceToResponse(&d))
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

// GetNotificationTemplates returns available notification templates.
func GetNotificationTemplates(c *gin.Context) {
	category := c.Query("category")

	templates := notifications.DefaultNotificationTemplates()
	if category != "" {
		filtered := make([]notifications.NotificationTemplate, 0)
		for _, t := range templates {
			if t.Category == category {
				filtered = append(filtered, t)
			}
		}
		templates = filtered
	}

	items := make([]gin.H, 0, len(templates))
	for _, t := range templates {
		items = append(items, templateToResponse(t))
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

// SendTestNotification sends a test notification to the customer's devices.
func SendTestNotification(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		Title   string `json:"title" binding:"required"`
		Body    string `json:"body" binding:"required"`
		Template string `json:"template"` // Template name to use
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// If template specified, use it
	if req.Template != "" {
		template, err := notifications.GetTemplate(database.DB, req.Template)
		if err == nil {
			// Render with test variables
			variables := map[string]string{
				"customer_name": "Тестовый пользователь",
				"order_number":  "TEST-123",
				"estimated_time": "30 мин",
			}
			req.Title, req.Body = template.Render(variables)
		}
	}

	// Create notification
	notification, err := notifications.CreateNotificationForCustomer(database.DB, customerID, req.Title, req.Body, map[string]any{
		"test": true,
	}, notifications.WithPriority(notifications.PushPriorityHigh))
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	// TODO: Actually send via FCM/APNs
	// For now, just mark as sent
	notifications.MarkNotificationSent(database.DB, notification.ID, []string{"mock_msg_id"}, map[string]any{})

	c.JSON(http.StatusOK, gin.H{"message": "test notification sent", "notification_id": notification.ID})
}

// ==================== NOTIFICATION HISTORY ====================

// GetNotificationHistory returns the customer's notification history.
func GetNotificationHistory(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	statusStr := c.Query("status")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	var status *notifications.PushNotificationStatus
	if statusStr != "" {
		s := notifications.PushNotificationStatus(statusStr)
		status = &s
	}

	notifs, total, err := notifications.GetNotificationHistory(database.DB, customerID, page, limit, status)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(notifs))
	for _, n := range notifs {
		items = append(items, notificationToResponse(n))
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// MarkNotificationAsRead marks a notification as read (delivered).
func MarkNotificationAsRead(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid notification id"})
		return
	}

	// Verify ownership
	var notif notifications.PushNotification
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&notif).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "notification not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	notifications.MarkNotificationDelivered(database.DB, uint(id))

	c.JSON(http.StatusOK, gin.H{"message": "notification marked as read"})
}

// ==================== RESPONSE HELPERS ====================

func deviceToResponse(d *notifications.PushDevice) gin.H {
	return gin.H{
		"id":            d.ID,
		"token":         d.Token[:8] + "****", // Mask token
		"provider":      string(d.Provider),
		"platform":      d.Platform,
		"app_version":   d.AppVersion,
		"device_model":  d.DeviceModel,
		"os_version":    d.OSVersion,
		"is_active":     d.IsActive,
		"last_used_at":  d.LastUsedAt,
		"topics":        d.Topics.Data(),
		"created_at":    d.CreatedAt,
	}
}

func templateToResponse(t notifications.NotificationTemplate) gin.H {
	return gin.H{
		"name":         t.Name,
		"description":  t.Description,
		"title":        t.Title,
		"body":         t.Body,
		"image_url":    t.ImageURL,
		"icon_url":     t.IconURL,
		"sound":        t.Sound,
		"click_action": t.ClickAction,
		"variables":    t.Variables,
		"is_active":    t.IsActive,
		"category":     t.Category,
	}
}

func notificationToResponse(n notifications.PushNotification) gin.H {
	return gin.H{
		"id":                   n.ID,
		"title":                n.Title,
		"body":                 n.Body,
		"image_url":            n.ImageURL,
		"icon_url":             n.IconURL,
		"click_action":         n.ClickAction,
		"data":                 n.Data.Data(),
		"priority":             string(n.Priority),
		"status":               string(n.Status),
		"sent_at":              n.SentAt,
		"delivered_at":         n.DeliveredAt,
		"failed_at":            n.FailedAt,
		"failed_reason":        n.FailedReason,
		"campaign_id":          n.CampaignID,
		"template_id":          n.TemplateID,
		"created_at":           n.CreatedAt,
	}
}