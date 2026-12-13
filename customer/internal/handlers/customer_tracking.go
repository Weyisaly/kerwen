package handlers

import (
	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"gorm.io/gorm"
)

// ==================== REAL-TIME TRACKING ====================

// GetOrderTracking returns real-time tracking info for an order.
// This provides the WebSocket connection details and current state.
func GetOrderTracking(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	// Find order and verify ownership
	var order orders.Order
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).
		Preload("DeliveryAgent").
		Preload("Business").
		First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Check if order has delivery tracking
	if order.DeliveryAgentID == nil {
		c.JSON(http.StatusOK, gin.H{
			"tracking": gin.H{
				"available": false,
				"message":   "no delivery agent assigned yet",
			},
		})
		return
	}

	// Find associated delivery call
	var deliveryCall delivery.DeliveryCall
	err = database.DB.Where("order_id = ?", order.ID).
		Preload("Driver").
		Preload("DeliveryRate").
		Preload("OriginCity").
		Preload("DestCity").
		First(&deliveryCall).Error

	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		utils.InternalError(c, err)
		return
	}

	// Build tracking response
	tracking := OrderTrackingResponse{
		OrderID:        order.ID,
		OrderCode:      order.Code,
		OrderNumber:    order.OrderNumber,
		Status:         string(order.Status),
		OrderType:      string(order.OrderType),
		EstimatedReady: order.EstimatedReadyTime,
		DeliveryAgent:  nil,
		DeliveryCall:   nil,
		WebSocket:      buildWebSocketInfo(c),
	}

	if order.DeliveryAgent != nil {
		tracking.DeliveryAgent = &DeliveryAgentTrackingInfo{
			ID:            order.DeliveryAgent.ID,
			Name:          order.DeliveryAgent.Name,
			Phone:         order.DeliveryAgent.PhoneNumber,
			Avatar:        order.DeliveryAgent.Avatar,
			VehicleType:   order.DeliveryAgent.VehicleType,
			VehicleNumber: order.DeliveryAgent.VehicleNumber,
			VehicleModel:  order.DeliveryAgent.VehicleModel,
			VehicleColor:  order.DeliveryAgent.VehicleColor,
			Latitude:      order.DeliveryAgent.Latitude,
			Longitude:     order.DeliveryAgent.Longitude,
			Status:        order.DeliveryAgent.Status,
			Rating:        order.DeliveryAgent.Rating,
		}
	}

	if deliveryCall.ID != 0 {
		tracking.DeliveryCall = &DeliveryCallTrackingInfo{
			ID:              deliveryCall.ID,
			Code:            deliveryCall.Code,
			Status:          deliveryCall.Status,
			Tier:            string(deliveryCall.Tier),
			PickupAddress:   deliveryCall.Address,
			PickupLat:       deliveryCall.PickupLatitude,
			PickupLng:       deliveryCall.PickupLongitude,
			DeliveryAddress: deliveryCall.DestAddress,
			DeliveryLat:     deliveryCall.DestLatitude,
			DeliveryLng:     deliveryCall.DestLongitude,
			WeightKg:        deliveryCall.WeightKg,
			DistanceKm:      deliveryCall.DistanceKm,
			DeliveryFee:     deliveryCall.DeliveryFee,
			CurrencyCode:    deliveryCall.CurrencyCode,
			AcceptedAt:      deliveryCall.AcceptedAt,
			CompletedAt:     deliveryCall.CompletedAt,
			ProofPhoto:      deliveryCall.ProofPhoto,
			FailReason:      deliveryCall.FailReason,
			FailNote:        deliveryCall.FailNote,
		}

		if deliveryCall.Driver != nil {
			tracking.DeliveryCall.Driver = &DeliveryAgentTrackingInfo{
				ID:            deliveryCall.Driver.ID,
				Name:          deliveryCall.Driver.Name,
				Phone:         deliveryCall.Driver.PhoneNumber,
				Avatar:        deliveryCall.Driver.Avatar,
				VehicleType:   deliveryCall.Driver.VehicleType,
				VehicleNumber: deliveryCall.Driver.VehicleNumber,
				VehicleModel:  deliveryCall.Driver.VehicleModel,
				VehicleColor:  deliveryCall.Driver.VehicleColor,
				Latitude:      deliveryCall.Driver.Latitude,
				Longitude:     deliveryCall.Driver.Longitude,
				Status:        deliveryCall.Driver.Status,
				Rating:        deliveryCall.Driver.Rating,
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": tracking})
}

// GetOrderTrackingHistory returns location history for an order's delivery.
func GetOrderTrackingHistory(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	// Verify order ownership
	var order orders.Order
	if err := database.DB.Select("id").Where("id = ? AND customer_id = ?", id, customerID).First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Get delivery call
	var deliveryCall delivery.DeliveryCall
	if err := database.DB.Where("order_id = ?", order.ID).First(&deliveryCall).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	var points []delivery.DeliveryTrackingPoint
	if err := database.DB.Where("delivery_call_id = ?", deliveryCall.ID).
		Order("recorded_at ASC").Limit(1000).Find(&points).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	locations := make([]TrackingLocationPoint, 0, len(points))
	for _, point := range points {
		locations = append(locations, TrackingLocationPoint{
			Latitude: point.Latitude, Longitude: point.Longitude, Speed: point.Speed,
			Heading: point.Heading, Accuracy: point.Accuracy, Timestamp: point.RecordedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"delivery_call_id": deliveryCall.ID,
			"locations":        locations,
		},
	})
}

// TrackingLocationPoint represents a single location update.
type TrackingLocationPoint struct {
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Speed     float64   `json:"speed"`
	Heading   float64   `json:"heading"`
	Accuracy  float64   `json:"accuracy"`
	Timestamp time.Time `json:"timestamp"`
}

// SubscribeToTracking returns WebSocket subscription info for real-time updates.
func SubscribeToTracking(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	// Get active order IDs for this customer
	activeStatuses := []string{
		string(orders.StatusConfirmed),
		string(orders.StatusPreparing),
		string(orders.StatusReadyForPickup),
		string(orders.StatusOutForDelivery),
	}

	var orderIDs []uint
	database.DB.Model(&orders.Order{}).
		Where("customer_id = ? AND status IN ?", customerID, activeStatuses).
		Pluck("id", &orderIDs)

	// Also get delivery call IDs
	var callIDs []uint
	if len(orderIDs) > 0 {
		database.DB.Model(&delivery.DeliveryCall{}).
			Where("order_id IN ?", orderIDs).
			Pluck("id", &callIDs)
	}

	c.JSON(http.StatusOK, gin.H{
		"websocket_url": buildWebSocketURL(c),
		"subscribe": gin.H{
			"order_ids":    orderIDs,
			"delivery_ids": callIDs,
		},
		"events": []string{
			"ORDER_STATUS_CHANGE",
			"DRIVER_LOCATION_UPDATE",
			"DELIVERY_PROOF",
			"DELIVERY_EVENT",
		},
	})
}

// GetDeliveryProof returns proof of delivery for an order.
func GetDeliveryProof(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	var order orders.Order
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	var deliveryCall delivery.DeliveryCall
	if err := database.DB.Where("order_id = ?", order.ID).First(&deliveryCall).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	// Load proof records through the call already verified to belong to the order.
	proofs := []DeliveryProofInfo{}
	var storedProofs []logistics.DeliveryProof
	if err := database.DB.Where("delivery_call_id = ? AND verified = ?", deliveryCall.ID, true).
		Order("captured_at ASC").Find(&storedProofs).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	for _, proof := range storedProofs {
		proofs = append(proofs, DeliveryProofInfo{
			Type: string(proof.Type), URL: proof.URL, Latitude: proof.Latitude,
			Longitude: proof.Longitude, CapturedAt: &proof.CapturedAt,
			CapturedBy: string(proof.CapturedBy), Verified: proof.Verified,
		})
	}

	if len(proofs) == 0 && deliveryCall.ProofPhoto != "" {
		proofs = append(proofs, DeliveryProofInfo{
			Type:       "DROPOFF_PHOTO",
			URL:        deliveryCall.ProofPhoto,
			Latitude:   deliveryCall.DestLatitude,
			Longitude:  deliveryCall.DestLongitude,
			CapturedAt: deliveryCall.CompletedAt,
			CapturedBy: "DRIVER",
			Verified:   true,
		})
	}
	c.JSON(http.StatusOK, gin.H{"data": proofs})
}

// ==================== RESPONSE TYPES ====================

// OrderTrackingResponse represents tracking info for an order.
type OrderTrackingResponse struct {
	OrderID        uint                       `json:"order_id"`
	OrderCode      string                     `json:"order_code"`
	OrderNumber    string                     `json:"order_number"`
	Status         string                     `json:"status"`
	OrderType      string                     `json:"order_type"`
	EstimatedReady *time.Time                 `json:"estimated_ready_time,omitempty"`
	DeliveryAgent  *DeliveryAgentTrackingInfo `json:"delivery_agent,omitempty"`
	DeliveryCall   *DeliveryCallTrackingInfo  `json:"delivery_call,omitempty"`
	WebSocket      WebSocketInfo              `json:"websocket"`
}

// DeliveryAgentTrackingInfo represents delivery agent info for tracking.
type DeliveryAgentTrackingInfo struct {
	ID            uint    `json:"id"`
	Name          string  `json:"name"`
	Phone         string  `json:"phone"`
	Avatar        string  `json:"avatar,omitempty"`
	VehicleType   string  `json:"vehicle_type,omitempty"`
	VehicleNumber string  `json:"vehicle_number,omitempty"`
	VehicleModel  string  `json:"vehicle_model,omitempty"`
	VehicleColor  string  `json:"vehicle_color,omitempty"`
	Latitude      float64 `json:"latitude"`
	Longitude     float64 `json:"longitude"`
	Status        string  `json:"status"`
	Rating        float64 `json:"rating"`
}

// DeliveryCallTrackingInfo represents delivery call info for tracking.
type DeliveryCallTrackingInfo struct {
	ID              uint                       `json:"id"`
	Code            string                     `json:"code"`
	Status          string                     `json:"status"`
	Tier            string                     `json:"tier"`
	PickupAddress   string                     `json:"pickup_address"`
	PickupLat       float64                    `json:"pickup_lat"`
	PickupLng       float64                    `json:"pickup_lng"`
	DeliveryAddress string                     `json:"delivery_address"`
	DeliveryLat     float64                    `json:"delivery_lat"`
	DeliveryLng     float64                    `json:"delivery_lng"`
	WeightKg        float64                    `json:"weight_kg"`
	DistanceKm      float64                    `json:"distance_km"`
	DeliveryFee     float64                    `json:"delivery_fee"`
	CurrencyCode    string                     `json:"currency_code"`
	AcceptedAt      *time.Time                 `json:"accepted_at,omitempty"`
	CompletedAt     *time.Time                 `json:"completed_at,omitempty"`
	ProofPhoto      string                     `json:"proof_photo,omitempty"`
	FailReason      string                     `json:"fail_reason,omitempty"`
	FailNote        string                     `json:"fail_note,omitempty"`
	Driver          *DeliveryAgentTrackingInfo `json:"driver,omitempty"`
}

// DeliveryProofInfo represents a proof of delivery.
type DeliveryProofInfo struct {
	Type       string         `json:"type"` // PICKUP_PHOTO, DROPOFF_PHOTO, SIGNATURE, OTP, BARCODE
	URL        string         `json:"url"`
	Latitude   float64        `json:"latitude"`
	Longitude  float64        `json:"longitude"`
	CapturedAt *time.Time     `json:"captured_at,omitempty"`
	CapturedBy string         `json:"captured_by"` // DRIVER, CUSTOMER, SYSTEM
	Verified   bool           `json:"verified"`
	Metadata   map[string]any `json:"metadata,omitempty"` // OTP code, barcode value
}

// WebSocketInfo represents WebSocket connection details.
type WebSocketInfo struct {
	URL         string   `json:"url"`
	Protocols   []string `json:"protocols"`
	Heartbeat   int      `json:"heartbeat_seconds"`
	AuthHeader  string   `json:"auth_header"`  // Authorization: Bearer <token>
	SubscribeTo []string `json:"subscribe_to"` // order_ids, delivery_ids
}

// buildWebSocketInfo creates WebSocket connection info.
func buildWebSocketInfo(c *gin.Context) WebSocketInfo {
	scheme := "ws"
	if c.Request.TLS != nil {
		scheme = "wss"
	}
	host := c.Request.Host
	url := scheme + "://" + host + "/api/ws/tracking"

	return WebSocketInfo{
		URL:         url,
		Protocols:   []string{"tracking.v1"},
		Heartbeat:   30,
		AuthHeader:  "Authorization: Bearer <access_token>",
		SubscribeTo: []string{"order_ids", "delivery_ids"},
	}
}

// buildWebSocketURL creates WebSocket URL.
func buildWebSocketURL(c *gin.Context) string {
	scheme := "ws"
	if c.Request.TLS != nil {
		scheme = "wss"
	}
	host := c.Request.Host
	return scheme + "://" + host + "/api/ws/tracking"
}

// ==================== WEBSOCKET HANDLER (Customer Side) ====================

// handleCustomerTrackingWebSocket handles WebSocket connections for customer tracking.
// This is mounted at /api/ws/tracking in the router.
func HandleCustomerTrackingWebSocket(c *gin.Context) {
	// Upgrade connection
	conn, err := auth.Upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	// Extract token from query param or header
	token := c.Query("token")
	if token == "" {
		authHeader := c.GetHeader("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			token = strings.TrimPrefix(authHeader, "Bearer ")
		}
	}

	if token == "" {
		conn.WriteJSON(gin.H{"error": "authentication required"})
		conn.Close()
		return
	}

	// Validate token and get customer ID
	claims, err := auth.ValidateAccessToken(token)
	if err != nil {
		conn.WriteJSON(gin.H{"error": "invalid token"})
		conn.Close()
		return
	}

	if claims.UserRole != "customer" {
		conn.WriteJSON(gin.H{"error": "customer role required"})
		conn.Close()
		return
	}

	customerID := claims.UserID

	// Register connection
	auth.GlobalManager.Register(conn)
	defer auth.GlobalManager.Unregister(conn)

	// Send welcome message
	conn.WriteJSON(gin.H{
		"type":        "WELCOME",
		"customer_id": customerID,
		"timestamp":   time.Now().UTC(),
	})

	// Handle incoming messages (subscriptions, ping/pong)
	for {
		var msg WebSocketMessage
		if err := conn.ReadJSON(&msg); err != nil {
			break
		}

		switch msg.Type {
		case "subscribe":
			handleSubscribe(conn, customerID, msg.Payload)
		case "unsubscribe":
			handleUnsubscribe(conn, customerID, msg.Payload)
		case "ping":
			conn.WriteJSON(gin.H{"type": "pong", "timestamp": time.Now().UTC()})
		}
	}
}

// WebSocketMessage represents a WebSocket message.
type WebSocketMessage struct {
	Type    string                 `json:"type"`
	Payload map[string]interface{} `json:"payload,omitempty"`
}

// handleSubscribe handles subscription to order/delivery updates.
func handleSubscribe(conn *websocket.Conn, customerID uint, payload map[string]interface{}) {
	conn.WriteJSON(gin.H{
		"type":      "error",
		"code":      "tracking_subscription_unavailable",
		"message":   "live tracking subscriptions are not configured",
		"timestamp": time.Now().UTC(),
	})
}

// handleUnsubscribe handles unsubscription.
func handleUnsubscribe(conn *websocket.Conn, customerID uint, payload map[string]interface{}) {
	conn.WriteJSON(gin.H{
		"type":      "error",
		"code":      "tracking_subscription_unavailable",
		"message":   "live tracking subscriptions are not configured",
		"timestamp": time.Now().UTC(),
	})
}
