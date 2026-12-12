package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// WebhookEventType represents the type of webhook event.
type WebhookEventType string

const (
	WebhookEventOrderCreated       WebhookEventType = "order.created"
	WebhookEventOrderConfirmed     WebhookEventType = "order.confirmed"
	WebhookEventOrderPaid          WebhookEventType = "order.paid"
	WebhookEventOrderShipped       WebhookEventType = "order.shipped"
	WebhookEventOrderDelivered     WebhookEventType = "order.delivered"
	WebhookEventOrderCancelled     WebhookEventType = "order.cancelled"
	WebhookEventOrderRefunded      WebhookEventType = "order.refunded"
	WebhookEventPaymentSucceeded   WebhookEventType = "payment.succeeded"
	WebhookEventPaymentFailed      WebhookEventType = "payment.failed"
	WebhookEventPaymentRefunded    WebhookEventType = "payment.refunded"
	WebhookEventWalletToppedUp     WebhookEventType = "wallet.topped_up"
	WebhookEventLoyaltyPointsEarned WebhookEventType = "loyalty.points_earned"
	WebhookEventLoyaltyTierUpgraded WebhookEventType = "loyalty.tier_upgraded"
	WebhookEventReferralQualified  WebhookEventType = "referral.qualified"
	WebhookEventSubscriptionCreated WebhookEventType = "subscription.created"
	WebhookEventSubscriptionPaused WebhookEventType = "subscription.paused"
	WebhookEventSubscriptionResumed WebhookEventType = "subscription.resumed"
	WebhookEventSubscriptionCancelled WebhookEventType = "subscription.cancelled"
	WebhookEventDeliveryScheduled  WebhookEventType = "delivery.scheduled"
	WebhookEventDeliveryRescheduled WebhookEventType = "delivery.rescheduled"
	WebhookEventDeliveryCompleted  WebhookEventType = "delivery.completed"
	WebhookEventDeliveryFailed     WebhookEventType = "delivery.failed"
	WebhookEventGiftCardPurchased  WebhookEventType = "gift_card.purchased"
	WebhookEventGiftCardRedeemed   WebhookEventType = "gift_card.redeemed"
	WebhookEventGroupOrderCreated  WebhookEventType = "group_order.created"
	WebhookEventGroupOrderSubmitted WebhookEventType = "group_order.submitted"
	WebhookEventGroupOrderCompleted WebhookEventType = "group_order.completed"
)

// WebhookStatus represents the status of a webhook delivery.
type WebhookStatus string

const (
	WebhookStatusPending   WebhookStatus = "pending"
	WebhookStatusDelivered WebhookStatus = "delivered"
	WebhookStatusFailed    WebhookStatus = "failed"
	WebhookStatusCancelled WebhookStatus = "cancelled"
)

// Webhook represents a registered webhook endpoint.
type Webhook struct {
	gorm.Model

	CustomerID uint              `json:"customer_id" form:"customer_id" gorm:"index;not null"`
	URL        string            `json:"url" form:"url" gorm:"size:512;not null"` // Target URL
	Secret     string            `json:"secret" form:"secret" gorm:"size:128"`    // HMAC secret for verification
	Events     []string          `json:"events" gorm:"type:jsonb;not null"`       // Event types to subscribe to
	IsActive   bool              `json:"is_active" form:"is_active" gorm:"default:true;index"`
	Description string           `json:"description,omitempty" form:"description" gorm:"size:500"`

	// Retry configuration
	MaxRetries      int `json:"max_retries" form:"max_retries" gorm:"default:5"`
	RetryIntervalMs int `json:"retry_interval_ms" form:"retry_interval_ms" gorm:"default:1000"` // Base interval in ms
	MaxRetryDelayMs int `json:"max_retry_delay_ms" form:"max_retry_delay_ms" gorm:"default:300000"` // 5 minutes max

	// Statistics
	TotalDeliveries   int64 `json:"total_deliveries" gorm:"default:0"`
	SuccessfulDeliveries int64 `json:"successful_deliveries" gorm:"default:0"`
	FailedDeliveries  int64 `json:"failed_deliveries" gorm:"default:0"`
	LastDeliveryAt    *time.Time `json:"last_delivery_at,omitempty" gorm:"index"`
	LastSuccessAt     *time.Time `json:"last_success_at,omitempty" gorm:"index"`
	LastFailureAt     *time.Time `json:"last_failure_at,omitempty" gorm:"index"`
	LastFailureReason string    `json:"last_failure_reason,omitempty" gorm:"size:500"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relations
	Deliveries []WebhookDelivery `json:"-" gorm:"foreignKey:WebhookID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

func (w *Webhook) BeforeCreate(tx *gorm.DB) error {
	if w.Secret == "" {
		w.Secret = uuid.New().String()
	}
	if w.MaxRetries == 0 {
		w.MaxRetries = 5
	}
	if w.RetryIntervalMs == 0 {
		w.RetryIntervalMs = 1000
	}
	if w.MaxRetryDelayMs == 0 {
		w.MaxRetryDelayMs = 300000 // 5 minutes
	}
	return nil
}

// ShouldDeliverEvent checks if this webhook should receive the given event type.
func (w *Webhook) ShouldDeliverEvent(eventType string) bool {
	if !w.IsActive {
		return false
	}
	for _, e := range w.Events {
		if e == eventType || e == "*" {
			return true
		}
	}
	return false
}

// WebhookDelivery represents a single webhook delivery attempt.
type WebhookDelivery struct {
	gorm.Model

	WebhookID uint            `json:"webhook_id" form:"webhook_id" gorm:"index;not null"`
	Webhook   *Webhook        `json:"webhook,omitempty" gorm:"foreignKey:WebhookID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	EventType     WebhookEventType `json:"event_type" form:"event_type" gorm:"size:64;index;not null"`
	Payload       string           `json:"payload" gorm:"type:text;not null"` // JSON payload
	EventID       string           `json:"event_id" form:"event_id" gorm:"size:64;index"` // Unique event identifier

	Attempt       int              `json:"attempt" gorm:"default:1"` // Current attempt number (1-based)
	Status        WebhookStatus    `json:"status" form:"status" gorm:"size:32;default:'pending';index"`

	// Request/Response details
	RequestHeaders  string `json:"request_headers,omitempty" gorm:"type:text"`  // Headers sent
	RequestBody     string `json:"request_body,omitempty" gorm:"type:text"`     // Body sent
	ResponseStatus  int    `json:"response_status,omitempty"`                   // HTTP response status
	ResponseHeaders string `json:"response_headers,omitempty" gorm:"type:text"` // Response headers
	ResponseBody    string `json:"response_body,omitempty" gorm:"type:text"`    // Response body

	// Error info
	ErrorMessage string `json:"error_message,omitempty" gorm:"size:500"`

	// Timing
	StartedAt   time.Time  `json:"started_at" gorm:"index"`
	CompletedAt *time.Time `json:"completed_at,omitempty" gorm:"index"`
	DurationMs  int64      `json:"duration_ms"` // Duration in milliseconds

	// Next retry
	NextRetryAt *time.Time `json:"next_retry_at,omitempty" gorm:"index"`
}

// WebhookPayload represents the standard webhook payload structure.
type WebhookPayload struct {
	EventID   string                 `json:"event_id"`
	EventType WebhookEventType       `json:"event_type"`
	Timestamp time.Time              `json:"timestamp"`
	Data      map[string]any         `json:"data"`
	Metadata  map[string]any         `json:"metadata,omitempty"`
}

// WebhookService manages webhook registrations and deliveries.
type WebhookService struct {
	db *gorm.DB
	httpClient *http.Client
}

func NewWebhookService(db *gorm.DB) *WebhookService {
	return &WebhookService{
		db: db,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// RegisterWebhook registers a new webhook for a customer.
func (s *WebhookService) RegisterWebhook(customerID uint, req RegisterWebhookRequest) (*Webhook, error) {
	maxRetries := 5
	if req.MaxRetries != nil {
		maxRetries = *req.MaxRetries
	}
	retryIntervalMs := 1000
	if req.RetryIntervalMs != nil {
		retryIntervalMs = *req.RetryIntervalMs
	}
	maxRetryDelayMs := 300000
	if req.MaxRetryDelayMs != nil {
		maxRetryDelayMs = *req.MaxRetryDelayMs
	}

	webhook := &Webhook{
		CustomerID:      customerID,
		URL:             req.URL,
		Events:          req.Events,
		IsActive:        true,
		Description:     req.Description,
		MaxRetries:      maxRetries,
		RetryIntervalMs: retryIntervalMs,
		MaxRetryDelayMs: maxRetryDelayMs,
	}

	if err := s.db.Create(webhook).Error; err != nil {
		return nil, err
	}
	return webhook, nil
}

// GetWebhook retrieves a webhook by ID.
func (s *WebhookService) GetWebhook(webhookID, customerID uint) (*Webhook, error) {
	var webhook Webhook
	err := s.db.Where("id = ? AND customer_id = ?", webhookID, customerID).First(&webhook).Error
	return &webhook, err
}

// ListWebhooks lists webhooks for a customer.
func (s *WebhookService) ListWebhooks(customerID uint, page, limit int) ([]Webhook, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	var webhooks []Webhook
	var total int64

	q := s.db.Where("customer_id = ?", customerID).Order("created_at DESC")
	q.Model(&Webhook{}).Count(&total)

	err := q.Limit(limit).Offset(offset).Find(&webhooks).Error
	return webhooks, total, err
}

// UpdateWebhook updates a webhook.
func (s *WebhookService) UpdateWebhook(webhookID, customerID uint, req UpdateWebhookRequest) (*Webhook, error) {
	var webhook Webhook
	if err := s.db.Where("id = ? AND customer_id = ?", webhookID, customerID).First(&webhook).Error; err != nil {
		return nil, err
	}

	updates := map[string]any{}
	if req.URL != nil {
		updates["url"] = *req.URL
	}
	if req.Events != nil {
		updates["events"] = req.Events
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.MaxRetries != nil {
		updates["max_retries"] = *req.MaxRetries
	}
	if req.RetryIntervalMs != nil {
		updates["retry_interval_ms"] = *req.RetryIntervalMs
	}
	if req.MaxRetryDelayMs != nil {
		updates["max_retry_delay_ms"] = *req.MaxRetryDelayMs
	}

	if len(updates) > 0 {
		if err := s.db.Model(&webhook).Updates(updates).Error; err != nil {
			return nil, err
		}
		if err := s.db.First(&webhook, webhookID).Error; err != nil {
			return nil, err
		}
	}
	return &webhook, nil
}

// DeleteWebhook deletes a webhook.
func (s *WebhookService) DeleteWebhook(webhookID, customerID uint) error {
	return s.db.Where("id = ? AND customer_id = ?", webhookID, customerID).Delete(&Webhook{}).Error
}

// RegisterWebhookRequest represents the request to register a webhook.
type RegisterWebhookRequest struct {
	URL                string   `json:"url" binding:"required,url"`
	Events             []string `json:"events" binding:"required,min=1"`
	Description        string   `json:"description"`
	MaxRetries         *int     `json:"max_retries"`
	RetryIntervalMs    *int     `json:"retry_interval_ms"`
	MaxRetryDelayMs    *int     `json:"max_retry_delay_ms"`
}

// UpdateWebhookRequest represents the request to update a webhook.
type UpdateWebhookRequest struct {
	URL                *string  `json:"url"`
	Events             []string `json:"events"`
	IsActive           *bool    `json:"is_active"`
	Description        *string  `json:"description"`
	MaxRetries         *int     `json:"max_retries"`
	RetryIntervalMs    *int     `json:"retry_interval_ms"`
	MaxRetryDelayMs    *int     `json:"max_retry_delay_ms"`
}

// PublishEvent publishes an event to all registered webhooks.
func (s *WebhookService) PublishEvent(ctx context.Context, eventType WebhookEventType, eventID string, payload map[string]any, metadata map[string]any) error {
	// Create the webhook payload
	webhookPayload := WebhookPayload{
		EventID:   eventID,
		EventType: eventType,
		Timestamp: time.Now().UTC(),
		Data:      payload,
		Metadata:  metadata,
	}

	payloadBytes, err := json.Marshal(webhookPayload)
	if err != nil {
		return fmt.Errorf("failed to marshal webhook payload: %w", err)
	}

	// Find all active webhooks subscribed to this event type
	var webhooks []Webhook
	if err := s.db.Where("is_active = ?", true).Find(&webhooks).Error; err != nil {
		return err
	}

	// Queue deliveries for matching webhooks
	for _, webhook := range webhooks {
		if webhook.ShouldDeliverEvent(string(eventType)) {
			delivery := &WebhookDelivery{
				WebhookID:  webhook.ID,
				EventType:  eventType,
				Payload:    string(payloadBytes),
				EventID:    eventID,
				Status:     WebhookStatusPending,
				Attempt:    1,
				StartedAt:  time.Now().UTC(),
				NextRetryAt: ptrTime(time.Now().UTC()),
			}

			if err := s.db.Create(delivery).Error; err != nil {
				// Log error but continue with other webhooks
				continue
			}

			// Deliver asynchronously
			go s.deliverWithRetry(ctx, delivery.ID)
		}
	}

	return nil
}

// deliverWithRetry handles webhook delivery with exponential backoff retry logic.
func (s *WebhookService) deliverWithRetry(ctx context.Context, deliveryID uint) {
	var delivery WebhookDelivery
	if err := s.db.First(&delivery, deliveryID).Error; err != nil {
		return
	}

	webhook, err := s.getWebhook(delivery.WebhookID)
	if err != nil {
		s.markDeliveryFailed(deliveryID, "webhook not found")
		return
	}

	for attempt := 1; attempt <= webhook.MaxRetries; attempt++ {
		delivery.Attempt = attempt
		delivery.StartedAt = time.Now().UTC()
		s.db.Save(&delivery)

		success, err := s.deliver(webhook, &delivery)
		if err != nil {
			delivery.ErrorMessage = err.Error()
		}

		if success {
			s.markDeliverySuccess(delivery.ID)
			return
		}

		// Calculate next retry delay with exponential backoff
		if attempt < webhook.MaxRetries {
			delay := time.Duration(webhook.RetryIntervalMs) * time.Millisecond
			// Exponential backoff: interval * 2^(attempt-1)
			for i := 1; i < attempt; i++ {
				delay *= 2
			}
			// Cap at max delay
			maxDelay := time.Duration(webhook.MaxRetryDelayMs) * time.Millisecond
			if delay > maxDelay {
				delay = maxDelay
			}

			nextRetry := time.Now().UTC().Add(delay)
			delivery.NextRetryAt = &nextRetry
			s.db.Save(&delivery)

			// Wait for next retry or context cancellation
			select {
			case <-ctx.Done():
				s.markDeliveryFailed(delivery.ID, "context cancelled")
				return
			case <-time.After(delay):
				// Continue to next attempt
			}
		}
	}

	// All retries exhausted
	s.markDeliveryFailed(delivery.ID, fmt.Sprintf("max retries (%d) exceeded", webhook.MaxRetries))
}

// deliver performs the actual HTTP delivery.
func (s *WebhookService) deliver(webhook *Webhook, delivery *WebhookDelivery) (bool, error) {
	// Parse payload
	var payload WebhookPayload
	if err := json.Unmarshal([]byte(delivery.Payload), &payload); err != nil {
		return false, fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	// Create HMAC signature
	signature := s.generateSignature(webhook.Secret, delivery.Payload)

	// Prepare request
	req, err := http.NewRequest("POST", webhook.URL, bytes.NewBufferString(delivery.Payload))
	if err != nil {
		return false, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Webhook-Signature", signature)
	req.Header.Set("X-Webhook-Event-Type", string(payload.EventType))
	req.Header.Set("X-Webhook-Event-ID", payload.EventID)
	req.Header.Set("X-Webhook-Delivery", fmt.Sprintf("%d", delivery.ID))
	req.Header.Set("X-Webhook-Attempt", fmt.Sprintf("%d", delivery.Attempt))
	req.Header.Set("User-Agent", "Caravan-Webhook/1.0")

	// Store request for logging
	delivery.RequestHeaders = s.headersToString(req.Header)
	delivery.RequestBody = delivery.Payload

	// Send request
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	// Read response
	var responseBody bytes.Buffer
	_, err = responseBody.ReadFrom(resp.Body)
	if err != nil {
		return false, fmt.Errorf("failed to read response: %w", err)
	}

	// Store response for logging
	delivery.ResponseStatus = resp.StatusCode
	delivery.ResponseHeaders = s.headersToString(resp.Header)
	delivery.ResponseBody = responseBody.String()

	// Check if delivery was successful (2xx status)
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return true, nil
	}

	return false, fmt.Errorf("webhook returned status %d: %s", resp.StatusCode, responseBody.String())
}

// getWebhook retrieves a webhook by ID.
func (s *WebhookService) getWebhook(webhookID uint) (*Webhook, error) {
	var webhook Webhook
	if err := s.db.First(&webhook, webhookID).Error; err != nil {
		return nil, err
	}
	return &webhook, nil
}

// markDeliverySuccess marks a delivery as successful.
func (s *WebhookService) markDeliverySuccess(deliveryID uint) {
	now := time.Now().UTC()
	s.db.Model(&WebhookDelivery{}).Where("id = ?", deliveryID).Updates(map[string]any{
		"status":         WebhookStatusDelivered,
		"completed_at":   now,
		"duration_ms":    time.Since(time.Now().UTC()).Milliseconds(), // Will be fixed below
		"next_retry_at":  nil,
	})

	// Update webhook stats
	s.db.Model(&Webhook{}).Where("id = (SELECT webhook_id FROM webhook_deliveries WHERE id = ?)", deliveryID).Updates(map[string]any{
		"successful_deliveries": gorm.Expr("successful_deliveries + 1"),
		"total_deliveries":      gorm.Expr("total_deliveries + 1"),
		"last_delivery_at":      now,
		"last_success_at":       now,
	})
}

// markDeliveryFailed marks a delivery as failed.
func (s *WebhookService) markDeliveryFailed(deliveryID uint, reason string) {
	now := time.Now().UTC()
	s.db.Model(&WebhookDelivery{}).Where("id = ?", deliveryID).Updates(map[string]any{
		"status":           WebhookStatusFailed,
		"completed_at":     now,
		"error_message":    reason,
		"next_retry_at":    nil,
	})

	// Update webhook stats
	s.db.Model(&Webhook{}).Where("id = (SELECT webhook_id FROM webhook_deliveries WHERE id = ?)", deliveryID).Updates(map[string]any{
		"failed_deliveries":    gorm.Expr("failed_deliveries + 1"),
		"total_deliveries":     gorm.Expr("total_deliveries + 1"),
		"last_delivery_at":     now,
		"last_failure_at":      now,
		"last_failure_reason":  reason,
	})
}

// generateSignature generates HMAC-SHA256 signature for webhook payload.
func (s *WebhookService) generateSignature(secret, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// headersToString converts HTTP headers to string for logging.
func (s *WebhookService) headersToString(headers http.Header) string {
	var buf bytes.Buffer
	for k, v := range headers {
		buf.WriteString(k)
		buf.WriteString(": ")
		buf.WriteString(strings.Join(v, ", "))
		buf.WriteString("\n")
	}
	return buf.String()
}

// ptrTime returns a pointer to the given time.
func ptrTime(t time.Time) *time.Time {
	return &t
}

// VerifyWebhookSignature verifies the HMAC signature of an incoming webhook.
func VerifyWebhookSignature(secret, payload, signature string) bool {
	expected := generateSignature(secret, payload)
	return hmac.Equal([]byte(signature), []byte(expected))
}

// generateSignature is a standalone function for signature generation.
func generateSignature(secret, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// GetDeliveryHistory retrieves delivery history for a webhook.
func (s *WebhookService) GetDeliveryHistory(webhookID uint, page, limit int, status *WebhookStatus) ([]WebhookDelivery, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	offset := (page - 1) * limit

	q := s.db.Where("webhook_id = ?", webhookID).Order("created_at DESC")

	if status != nil {
		q = q.Where("status = ?", *status)
	}

	var total int64
	q.Model(&WebhookDelivery{}).Count(&total)

	var deliveries []WebhookDelivery
	err := q.Limit(limit).Offset(offset).Find(&deliveries).Error
	return deliveries, total, err
}

// RetryFailedDelivery manually retries a failed delivery.
func (s *WebhookService) RetryFailedDelivery(deliveryID uint) error {
	var delivery WebhookDelivery
	if err := s.db.First(&delivery, deliveryID).Error; err != nil {
		return err
	}

	if delivery.Status != WebhookStatusFailed {
		return errors.New("delivery is not in failed status")
	}

	// Reset delivery for retry
	delivery.Status = WebhookStatusPending
	delivery.Attempt = 1
	delivery.ErrorMessage = ""
	delivery.NextRetryAt = ptrTime(time.Now().UTC())
	delivery.StartedAt = time.Time{}
	delivery.CompletedAt = nil
	delivery.ResponseStatus = 0
	delivery.ResponseHeaders = ""
	delivery.ResponseBody = ""

	if err := s.db.Save(&delivery).Error; err != nil {
		return err
	}

	// Trigger retry
	go s.deliverWithRetry(context.Background(), delivery.ID)
	return nil
}