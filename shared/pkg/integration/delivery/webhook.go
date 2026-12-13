package delivery

import (
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ==================== WEBHOOK MODELS ====================

// WebhookEvent represents a delivery event webhook
type WebhookEvent struct {
	EventType  string                 `json:"event_type"` // CALL_CREATED, CALL_ASSIGNED, CALL_PICKUP, CALL_DELIVERED, CALL_FAILED, CALL_CANCELLED, STATUS_CHANGED, DRIVER_ASSIGNED, DRIVER_UNASSIGNED, PROOF_UPLOADED
	Timestamp  time.Time              `json:"timestamp"`
	BusinessID uint                   `json:"business_id"`
	CallID     uint                   `json:"call_id"`
	DriverID   *uint                  `json:"driver_id,omitempty"`
	Data       map[string]interface{} `json:"data"`
}

// WebhookSubscription represents a webhook subscription
type WebhookSubscription struct {
	gorm.Model

	BusinessID      uint                         `json:"business_id" gorm:"index;not null"`
	URL             string                       `json:"url" gorm:"size:500;not null"`
	Secret          string                       `json:"secret" gorm:"size:128"`   // For signature verification
	Events          datatypes.JSONType[[]string] `json:"events" gorm:"type:jsonb"` // Events to subscribe to
	IsActive        bool                         `json:"is_active" gorm:"default:true;index"`
	LastTriggeredAt *time.Time                   `json:"last_triggered_at,omitempty"`
	FailureCount    int                          `json:"failure_count" gorm:"default:0"`
	LastError       string                       `json:"last_error,omitempty" gorm:"size:500"`

	Business *users.BusinessAccount `json:"-" gorm:"foreignKey:BusinessID;references:ID"`
}

// TableName returns the table name
func (WebhookSubscription) TableName() string {
	return "webhook_subscriptions"
}

// ==================== EVENT TYPES ====================

const (
	EventCallCreated         = "CALL_CREATED"
	EventCallAssigned        = "CALL_ASSIGNED"
	EventCallPickup          = "CALL_PICKUP"
	EventCallDelivered       = "CALL_DELIVERED"
	EventCallFailed          = "CALL_FAILED"
	EventCallCancelled       = "CALL_CANCELLED"
	EventStatusChanged       = "STATUS_CHANGED"
	EventDriverAssigned      = "DRIVER_ASSIGNED"
	EventDriverUnassigned    = "DRIVER_UNASSIGNED"
	EventProofUploaded       = "PROOF_UPLOADED"
	EventSettlementGenerated = "SETTLEMENT_GENERATED"
	EventSettlementPaid      = "SETTLEMENT_PAID"
	EventRouteOptimized      = "ROUTE_OPTIMIZED"
	EventZoneCoverageChanged = "ZONE_COVERAGE_CHANGED"
	EventPricingRuleApplied  = "PRICING_RULE_APPLIED"
)

func callBusinessID(call *delivery.DeliveryCall) uint {
	if call == nil || call.BusinessID == nil {
		return 0
	}
	return *call.BusinessID
}

// AllEventTypes returns all supported event types
func AllEventTypes() []string {
	return []string{
		EventCallCreated,
		EventCallAssigned,
		EventCallPickup,
		EventCallDelivered,
		EventCallFailed,
		EventCallCancelled,
		EventStatusChanged,
		EventDriverAssigned,
		EventDriverUnassigned,
		EventProofUploaded,
		EventSettlementGenerated,
		EventSettlementPaid,
		EventRouteOptimized,
		EventZoneCoverageChanged,
		EventPricingRuleApplied,
	}
}

// ==================== EVENT PUBLISHER ====================

// EventPublisher handles publishing delivery events to webhooks
type EventPublisher struct {
	DB *gorm.DB
}

// NewEventPublisher creates a new event publisher
func NewEventPublisher(db *gorm.DB) *EventPublisher {
	return &EventPublisher{DB: db}
}

// PublishEvent publishes an event to all subscribed webhooks
func (p *EventPublisher) PublishEvent(event WebhookEvent) error {
	// Get active subscriptions for this business and event type
	var subscriptions []WebhookSubscription
	if err := p.DB.Where("business_id = ? AND is_active = ?", event.BusinessID, true).Find(&subscriptions).Error; err != nil {
		return err
	}

	// Filter subscriptions that listen to this event type
	eventSubscriptions := make([]WebhookSubscription, 0)
	for _, sub := range subscriptions {
		events := sub.Events.Data()
		if len(events) == 0 {
			eventSubscriptions = append(eventSubscriptions, sub)
			continue
		}
		for _, e := range events {
			if e == event.EventType || e == "*" {
				eventSubscriptions = append(eventSubscriptions, sub)
				break
			}
		}
	}

	if len(eventSubscriptions) == 0 {
		return nil // No subscribers for this event
	}

	// Prepare payload
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}

	// Deliver to each subscription (async in production)
	for _, sub := range eventSubscriptions {
		go p.deliverWebhook(sub, payload, event)
	}

	return nil
}

// deliverWebhook delivers a webhook to a subscription endpoint
func (p *EventPublisher) deliverWebhook(sub WebhookSubscription, payload []byte, event WebhookEvent) {
	// In production, this would use a message queue (RabbitMQ, Kafka, etc.)
	// For now, we'll do a simple HTTP POST with retries

	client := &http.Client{Timeout: 10 * time.Second}

	maxRetries := 3
	for attempt := 1; attempt <= maxRetries; attempt++ {
		req, err := http.NewRequest("POST", sub.URL, strings.NewReader(string(payload)))
		if err != nil {
			p.recordFailure(sub.ID, err.Error())
			return
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Webhook-Event", event.EventType)
		req.Header.Set("X-Webhook-Timestamp", event.Timestamp.Format(time.RFC3339))
		req.Header.Set("X-Webhook-Signature", webhookSignature(payload, sub.Secret))

		resp, err := client.Do(req)
		if err != nil {
			if attempt == maxRetries {
				p.recordFailure(sub.ID, fmt.Sprintf("After %d retries: %v", maxRetries, err))
			}
			time.Sleep(time.Duration(attempt) * 2 * time.Second) // Exponential backoff
			continue
		}
		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			// Success
			now := time.Now()
			p.DB.Model(&WebhookSubscription{}).Where("id = ?", sub.ID).Updates(map[string]interface{}{
				"last_triggered_at": &now,
				"failure_count":     0,
				"last_error":        "",
			})
			return
		}

		if attempt == maxRetries {
			p.recordFailure(sub.ID, fmt.Sprintf("HTTP %d after %d retries", resp.StatusCode, maxRetries))
		}
	}
}

func webhookSignature(payload []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// recordFailure records a webhook delivery failure
func (p *EventPublisher) recordFailure(subID uint, errorMsg string) {
	p.DB.Model(&WebhookSubscription{}).Where("id = ?", subID).Updates(map[string]interface{}{
		"failure_count": gorm.Expr("failure_count + 1"),
		"last_error":    errorMsg,
	})

	// Disable if too many failures
	if errorMsg != "" {
		var sub WebhookSubscription
		if p.DB.First(&sub, subID).Error == nil && sub.FailureCount >= 10 {
			p.DB.Model(&WebhookSubscription{}).Where("id = ?", subID).Update("is_active", false)
		}
	}
}

// ==================== WEBHOOK HANDLERS ====================

// WebhookHandler handles incoming webhook requests
type WebhookHandler struct {
	Publisher *EventPublisher
}

// WebhookCreateRequest represents a webhook creation request
type WebhookCreateRequest struct {
	URL    string   `json:"url" binding:"required,url"`
	Events []string `json:"events" binding:"required,min=1"`
	Secret string   `json:"secret,omitempty"`
}

// CreateWebhook creates a new webhook subscription
func (h *WebhookHandler) CreateWebhook(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)
	if businessID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "business not authenticated"})
		return
	}

	var req WebhookCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate events
	for _, e := range req.Events {
		valid := false
		for _, validEvent := range AllEventTypes() {
			if e == validEvent {
				valid = true
				break
			}
		}
		if !valid {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid event type: %s", e)})
			return
		}
	}

	subscription := WebhookSubscription{
		BusinessID: businessID,
		URL:        req.URL,
		Events:     datatypes.NewJSONType(req.Events),
		Secret:     req.Secret,
		IsActive:   true,
	}

	if err := h.Publisher.DB.Create(&subscription).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "webhook created", "data": subscription})
}

// GetWebhooks returns all webhooks for a business
func (h *WebhookHandler) GetWebhooks(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var subscriptions []WebhookSubscription
	if err := h.Publisher.DB.Where("business_id = ?", businessID).Order("created_at DESC").Find(&subscriptions).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Mask secrets
	for i := range subscriptions {
		if subscriptions[i].Secret != "" {
			subscriptions[i].Secret = "****"
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": subscriptions})
}

// UpdateWebhook updates a webhook subscription
func (h *WebhookHandler) UpdateWebhook(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var sub WebhookSubscription
	if err := h.Publisher.DB.Where("business_id = ? AND id = ?", businessID, c.Param("id")).First(&sub).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "webhook not found"})
		return
	}

	var req struct {
		URL      *string   `json:"url,omitempty"`
		Events   *[]string `json:"events,omitempty"`
		Secret   *string   `json:"secret,omitempty"`
		IsActive *bool     `json:"is_active,omitempty"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]interface{}{}
	if req.URL != nil {
		updates["url"] = *req.URL
	}
	if req.Events != nil {
		updates["events"] = datatypes.NewJSONType(*req.Events)
	}
	if req.Secret != nil {
		updates["secret"] = *req.Secret
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}

	if len(updates) > 0 {
		if err := h.Publisher.DB.Model(&sub).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "webhook updated", "data": sub})
}

// DeleteWebhook deletes a webhook subscription
func (h *WebhookHandler) DeleteWebhook(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var sub WebhookSubscription
	if err := h.Publisher.DB.Where("business_id = ? AND id = ?", businessID, c.Param("id")).First(&sub).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "webhook not found"})
		return
	}

	if err := h.Publisher.DB.Delete(&sub).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "webhook deleted"})
}

// TestWebhook sends a test event to a webhook
func (h *WebhookHandler) TestWebhook(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var sub WebhookSubscription
	if err := h.Publisher.DB.Where("business_id = ? AND id = ?", businessID, c.Param("id")).First(&sub).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "webhook not found"})
		return
	}

	testEvent := WebhookEvent{
		EventType:  "TEST_EVENT",
		Timestamp:  time.Now().UTC(),
		BusinessID: businessID,
		Data:       map[string]interface{}{"message": "This is a test webhook event"},
	}

	go h.Publisher.deliverWebhook(sub, mustMarshal(testEvent), testEvent)

	c.JSON(http.StatusOK, gin.H{"message": "test webhook sent"})
}

func mustMarshal(v interface{}) []byte {
	b, _ := json.Marshal(v)
	return b
}

// ==================== INTERNAL EVENT HELPERS ====================

// PublishCallCreated publishes a CALL_CREATED event
func PublishCallCreated(db *gorm.DB, call *delivery.DeliveryCall) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventCallCreated,
		Timestamp:  time.Now().UTC(),
		BusinessID: callBusinessID(call),
		CallID:     call.ID,
		Data: map[string]interface{}{
			"code":             call.Code,
			"status":           call.Status,
			"tier":             call.Tier,
			"pickup_address":   call.Address,
			"delivery_address": call.DestAddress,
			"weight_kg":        call.WeightKg,
			"delivery_fee":     call.DeliveryFee,
			"currency":         call.CurrencyCode,
		},
	}
	publisher.PublishEvent(event)
}

// PublishCallAssigned publishes a CALL_ASSIGNED event
func PublishCallAssigned(db *gorm.DB, call *delivery.DeliveryCall, driverID uint) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventCallAssigned,
		Timestamp:  time.Now().UTC(),
		BusinessID: callBusinessID(call),
		CallID:     call.ID,
		DriverID:   &driverID,
		Data: map[string]interface{}{
			"code":        call.Code,
			"driver_id":   driverID,
			"assigned_at": time.Now().UTC(),
		},
	}
	publisher.PublishEvent(event)
}

// PublishCallPickup publishes a CALL_PICKUP event
func PublishCallPickup(db *gorm.DB, call *delivery.DeliveryCall) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventCallPickup,
		Timestamp:  time.Now().UTC(),
		BusinessID: callBusinessID(call),
		CallID:     call.ID,
		DriverID:   call.DriverID,
		Data: map[string]interface{}{
			"code":             call.Code,
			"pickup_latitude":  call.PickupLatitude,
			"pickup_longitude": call.PickupLongitude,
			"picked_up_at":     time.Now().UTC(),
		},
	}
	publisher.PublishEvent(event)
}

// PublishCallDelivered publishes a CALL_DELIVERED event
func PublishCallDelivered(db *gorm.DB, call *delivery.DeliveryCall) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventCallDelivered,
		Timestamp:  time.Now().UTC(),
		BusinessID: callBusinessID(call),
		CallID:     call.ID,
		DriverID:   call.DriverID,
		Data: map[string]interface{}{
			"code":                 call.Code,
			"delivered_at":         time.Now().UTC(),
			"dest_latitude":        call.DestLatitude,
			"dest_longitude":       call.DestLongitude,
			"cash_collected":       call.CashCollectedFromCustomer,
			"customer_paid_online": !call.AgentPaidCashAtPickup,
		},
	}
	publisher.PublishEvent(event)
}

// PublishCallFailed publishes a CALL_FAILED event
func PublishCallFailed(db *gorm.DB, call *delivery.DeliveryCall, reason string) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventCallFailed,
		Timestamp:  time.Now().UTC(),
		BusinessID: callBusinessID(call),
		CallID:     call.ID,
		DriverID:   call.DriverID,
		Data: map[string]interface{}{
			"code":        call.Code,
			"fail_reason": reason,
			"failed_at":   time.Now().UTC(),
		},
	}
	publisher.PublishEvent(event)
}

// PublishCallCancelled publishes a CALL_CANCELLED event
func PublishCallCancelled(db *gorm.DB, call *delivery.DeliveryCall, reason string) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventCallCancelled,
		Timestamp:  time.Now().UTC(),
		BusinessID: callBusinessID(call),
		CallID:     call.ID,
		DriverID:   call.DriverID,
		Data: map[string]interface{}{
			"code":          call.Code,
			"cancel_reason": reason,
			"cancelled_at":  time.Now().UTC(),
		},
	}
	publisher.PublishEvent(event)
}

// PublishStatusChanged publishes a STATUS_CHANGED event
func PublishStatusChanged(db *gorm.DB, call *delivery.DeliveryCall, oldStatus, newStatus string) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventStatusChanged,
		Timestamp:  time.Now().UTC(),
		BusinessID: callBusinessID(call),
		CallID:     call.ID,
		DriverID:   call.DriverID,
		Data: map[string]interface{}{
			"code":       call.Code,
			"old_status": oldStatus,
			"new_status": newStatus,
			"changed_at": time.Now().UTC(),
		},
	}
	publisher.PublishEvent(event)
}

// PublishDriverAssigned publishes a DRIVER_ASSIGNED event
func PublishDriverAssigned(db *gorm.DB, businessID, driverID, callID uint) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventDriverAssigned,
		Timestamp:  time.Now().UTC(),
		BusinessID: businessID,
		CallID:     callID,
		DriverID:   &driverID,
		Data: map[string]interface{}{
			"driver_id": driverID,
			"call_id":   callID,
		},
	}
	publisher.PublishEvent(event)
}

// PublishProofUploaded publishes a PROOF_UPLOADED event
func PublishProofUploaded(db *gorm.DB, proof *logistics.DeliveryProof) {
	// Get the call to get business ID
	var call delivery.DeliveryCall
	if err := db.First(&call, proof.DeliveryCallID).Error; err != nil {
		return
	}

	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventProofUploaded,
		Timestamp:  time.Now().UTC(),
		BusinessID: callBusinessID(&call),
		CallID:     call.ID,
		DriverID:   call.DriverID,
		Data: map[string]interface{}{
			"proof_id":    proof.ID,
			"proof_type":  proof.Type,
			"proof_url":   proof.URL,
			"captured_at": proof.CapturedAt,
			"captured_by": proof.CapturedBy,
		},
	}
	publisher.PublishEvent(event)
}

// PublishSettlementGenerated publishes a SETTLEMENT_GENERATED event
func PublishSettlementGenerated(db *gorm.DB, settlement *logistics.LogisticsSettlement) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventSettlementGenerated,
		Timestamp:  time.Now().UTC(),
		BusinessID: settlement.BusinessID,
		Data: map[string]interface{}{
			"settlement_id":    settlement.ID,
			"driver_id":        settlement.DriverID,
			"period_start":     settlement.PeriodStart,
			"period_end":       settlement.PeriodEnd,
			"total_deliveries": settlement.TotalDeliveries,
			"net_payout":       settlement.NetPayout,
		},
	}
	publisher.PublishEvent(event)
}

// PublishSettlementPaid publishes a SETTLEMENT_PAID event
func PublishSettlementPaid(db *gorm.DB, settlement *logistics.LogisticsSettlement) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventSettlementPaid,
		Timestamp:  time.Now().UTC(),
		BusinessID: settlement.BusinessID,
		Data: map[string]interface{}{
			"settlement_id": settlement.ID,
			"driver_id":     settlement.DriverID,
			"net_payout":    settlement.NetPayout,
			"paid_at":       settlement.PaidAt,
			"method":        settlement.PayoutMethod,
		},
	}
	publisher.PublishEvent(event)
}

// PublishRouteOptimized publishes a ROUTE_OPTIMIZED event
func PublishRouteOptimized(db *gorm.DB, job *logistics.RouteOptimizationJob) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventRouteOptimized,
		Timestamp:  time.Now().UTC(),
		BusinessID: job.BusinessID,
		Data: map[string]interface{}{
			"job_id":             job.ID,
			"driver_id":          job.DriverID,
			"vehicle_id":         job.VehicleID,
			"deliveries_count":   job.DeliveriesCount,
			"total_distance_km":  job.TotalDistanceKm,
			"total_duration_min": job.TotalDurationMin,
		},
	}
	publisher.PublishEvent(event)
}

// PublishZoneCoverageChanged publishes a ZONE_COVERAGE_CHANGED event
func PublishZoneCoverageChanged(db *gorm.DB, coverage *logistics.DeliveryZoneCoverage, action string) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventZoneCoverageChanged,
		Timestamp:  time.Now().UTC(),
		BusinessID: coverage.BusinessID,
		DriverID:   &coverage.DriverID,
		Data: map[string]interface{}{
			"coverage_id": coverage.ID,
			"zone_id":     coverage.ZoneID,
			"driver_id":   coverage.DriverID,
			"action":      action, // CREATED, UPDATED, ACTIVATED, DEACTIVATED, DELETED
			"role":        coverage.Role,
			"status":      coverage.Status,
		},
	}
	publisher.PublishEvent(event)
}

// PublishPricingRuleApplied publishes a PRICING_RULE_APPLIED event
func PublishPricingRuleApplied(db *gorm.DB, rule *logistics.LogisticsPricingRule, basePrice, finalPrice float64) {
	publisher := NewEventPublisher(db)
	event := WebhookEvent{
		EventType:  EventPricingRuleApplied,
		Timestamp:  time.Now().UTC(),
		BusinessID: rule.BusinessID,
		Data: map[string]interface{}{
			"rule_id":      rule.ID,
			"rule_name":    rule.Name,
			"rule_type":    rule.Type,
			"base_price":   basePrice,
			"final_price":  finalPrice,
			"multiplier":   rule.Multiplier,
			"fixed_amount": rule.FixedAmount,
		},
	}
	publisher.PublishEvent(event)
}
