package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/utils"
	"caravan/shared/pkg/webhook"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ============================================
// WEBHOOK MANAGEMENT
// ============================================

// RegisterWebhook registers a new webhook for the customer.
func RegisterWebhook(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req webhook.RegisterWebhookRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	webhookService := webhook.NewWebhookService(database.DB)
	w, err := webhookService.RegisterWebhook(customerID, req)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": webhookToResponse(w)})
}

// GetWebhook returns a specific webhook.
func GetWebhook(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid webhook id"})
		return
	}

	webhookService := webhook.NewWebhookService(database.DB)
	w, err := webhookService.GetWebhook(uint(id), customerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "webhook not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": webhookToResponse(w)})
}

// ListWebhooks lists all webhooks for the customer.
func ListWebhooks(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	webhookService := webhook.NewWebhookService(database.DB)
	webhooks, total, err := webhookService.ListWebhooks(customerID, page, limit)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(webhooks))
	for _, w := range webhooks {
		items = append(items, webhookToResponse(&w))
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

// UpdateWebhook updates a webhook.
func UpdateWebhook(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid webhook id"})
		return
	}

	var req webhook.UpdateWebhookRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	webhookService := webhook.NewWebhookService(database.DB)
	w, err := webhookService.UpdateWebhook(uint(id), customerID, req)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "webhook not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": webhookToResponse(w)})
}

// DeleteWebhook deletes a webhook.
func DeleteWebhook(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid webhook id"})
		return
	}

	webhookService := webhook.NewWebhookService(database.DB)
	if err := webhookService.DeleteWebhook(uint(id), customerID); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "webhook deleted"})
}

// GetWebhookDeliveries returns delivery history for a webhook.
func GetWebhookDeliveries(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid webhook id"})
		return
	}

	// Verify ownership
	var w webhook.Webhook
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&w).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "webhook not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	statusStr := c.Query("status")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}

	var status *webhook.WebhookStatus
	if statusStr != "" {
		s := webhook.WebhookStatus(statusStr)
		status = &s
	}

	webhookService := webhook.NewWebhookService(database.DB)
	deliveries, total, err := webhookService.GetDeliveryHistory(uint(id), page, limit, status)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(deliveries))
	for _, d := range deliveries {
		items = append(items, deliveryToResponse(d))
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

// RetryWebhookDelivery retries a failed webhook delivery.
func RetryWebhookDelivery(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid delivery id"})
		return
	}

	// Verify ownership through webhook
	var delivery webhook.WebhookDelivery
	if err := database.DB.Where("id = ?", id).
		Joins("JOIN webhooks ON webhooks.id = webhook_deliveries.webhook_id").
		Where("webhooks.customer_id = ?", customerID).
		First(&delivery).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	webhookService := webhook.NewWebhookService(database.DB)
	if err := webhookService.RetryFailedDelivery(uint(id)); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "delivery retry initiated"})
}

// TestWebhook sends a test event to the webhook.
func TestWebhook(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid webhook id"})
		return
	}

	// Verify ownership
	var w webhook.Webhook
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&w).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "webhook not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	webhookService := webhook.NewWebhookService(database.DB)

	// Create a test event
	testPayload := map[string]any{
		"test":       true,
		"message":    "This is a test webhook event",
		"timestamp":  time.Now().UTC(),
		"webhook_id": w.ID,
	}

	// Publish test event
	eventID := "test_" + uuid.New().String()
	if err := webhookService.PublishEvent(c.Request.Context(), "test.event", eventID, testPayload, map[string]any{"test": true}); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "test event sent", "event_id": eventID})
}

// ListAvailableEvents returns all available webhook event types.
func ListAvailableEvents(c *gin.Context) {
	events := []gin.H{
		{"event": "order.created", "description": "New order created"},
		{"event": "order.confirmed", "description": "Order confirmed by business"},
		{"event": "order.paid", "description": "Order payment received"},
		{"event": "order.shipped", "description": "Order shipped/handed to courier"},
		{"event": "order.delivered", "description": "Order delivered to customer"},
		{"event": "order.cancelled", "description": "Order cancelled"},
		{"event": "order.refunded", "description": "Order refunded"},
		{"event": "payment.succeeded", "description": "Payment completed successfully"},
		{"event": "payment.failed", "description": "Payment failed"},
		{"event": "payment.refunded", "description": "Payment refunded"},
		{"event": "wallet.topped_up", "description": "Wallet topped up"},
		{"event": "loyalty.points_earned", "description": "Loyalty points earned"},
		{"event": "loyalty.tier_upgraded", "description": "Loyalty tier upgraded"},
		{"event": "referral.qualified", "description": "Referral qualified for rewards"},
		{"event": "subscription.created", "description": "Subscription order created"},
		{"event": "subscription.paused", "description": "Subscription paused"},
		{"event": "subscription.resumed", "description": "Subscription resumed"},
		{"event": "subscription.cancelled", "description": "Subscription cancelled"},
		{"event": "delivery.scheduled", "description": "Delivery scheduled"},
		{"event": "delivery.rescheduled", "description": "Delivery rescheduled"},
		{"event": "delivery.completed", "description": "Delivery completed"},
		{"event": "delivery.failed", "description": "Delivery failed"},
		{"event": "gift_card.purchased", "description": "Gift card purchased"},
		{"event": "gift_card.redeemed", "description": "Gift card redeemed"},
		{"event": "group_order.created", "description": "Group order created"},
		{"event": "group_order.submitted", "description": "Group order submitted"},
		{"event": "group_order.completed", "description": "Group order completed"},
	}

	c.JSON(http.StatusOK, gin.H{"data": events})
}

// ============================================
// WEBHOOK EVENT RECEIVER (for external services)
// ============================================

// ReceiveWebhook receives webhook events from external services (e.g., payment gateways).
func ReceiveWebhook(c *gin.Context) {
	// Read raw body for signature verification
	body, err := c.GetRawData()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read body"})
		return
	}

	// Get signature from header
	signature := c.GetHeader("X-Webhook-Signature")
	if signature == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing signature"})
		return
	}

	// Get event type and ID from headers
	eventType := c.GetHeader("X-Webhook-Event-Type")
	eventID := c.GetHeader("X-Webhook-Event-ID")

	if eventType == "" || eventID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing event headers"})
		return
	}

	// TODO: Verify signature based on webhook secret
	// For now, we'll just parse and process the event

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON payload"})
		return
	}

	// Process the webhook event based on type
	_ = webhook.WebhookEventType(eventType)

	// TODO: Implement actual event processing
	// This would typically involve:
	// 1. Finding the relevant webhook subscriptions
	// 2. Validating the event data
	// 3. Updating internal state (order status, payment status, etc.)
	// 4. Triggering downstream notifications

	// For now, just log and acknowledge
	c.JSON(http.StatusOK, gin.H{
		"message":    "webhook received",
		"event_id":   eventID,
		"event_type": eventType,
	})
}

// ============================================
// RESPONSE HELPERS
// ============================================

func webhookToResponse(w *webhook.Webhook) gin.H {
	return gin.H{
		"id":                    w.ID,
		"url":                   w.URL,
		"events":                w.Events,
		"is_active":             w.IsActive,
		"description":           w.Description,
		"max_retries":           w.MaxRetries,
		"retry_interval_ms":     w.RetryIntervalMs,
		"max_retry_delay_ms":    w.MaxRetryDelayMs,
		"total_deliveries":      w.TotalDeliveries,
		"successful_deliveries": w.SuccessfulDeliveries,
		"failed_deliveries":     w.FailedDeliveries,
		"last_delivery_at":      w.LastDeliveryAt,
		"last_success_at":       w.LastSuccessAt,
		"last_failure_at":       w.LastFailureAt,
		"last_failure_reason":   w.LastFailureReason,
		"created_at":            w.CreatedAt,
		"updated_at":            w.UpdatedAt,
	}
}

func deliveryToResponse(d webhook.WebhookDelivery) gin.H {
	return gin.H{
		"id":               d.ID,
		"webhook_id":       d.WebhookID,
		"event_type":       string(d.EventType),
		"event_id":         d.EventID,
		"attempt":          d.Attempt,
		"status":           string(d.Status),
		"request_headers":  d.RequestHeaders,
		"request_body":     d.RequestBody,
		"response_status":  d.ResponseStatus,
		"response_headers": d.ResponseHeaders,
		"response_body":    d.ResponseBody,
		"error_message":    d.ErrorMessage,
		"started_at":       d.StartedAt,
		"completed_at":     d.CompletedAt,
		"duration_ms":      d.DurationMs,
		"next_retry_at":    d.NextRetryAt,
		"created_at":       d.CreatedAt,
	}
}
