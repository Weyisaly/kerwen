package handlers

import (
	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// ---------------------------------------------------------------
// Logistics Real-time Tracking (WebSocket)
// ---------------------------------------------------------------

// DeliveryTrackingMessage represents a real-time tracking message.
type DeliveryTrackingMessage struct {
	Type       string    `json:"type"` // LOCATION_UPDATE, STATUS_CHANGE, DELIVERY_EVENT, DRIVER_EVENT
	Timestamp  time.Time `json:"timestamp"`
	BusinessID uint      `json:"-"`
	ZoneIDs    []uint    `json:"-"`

	// For location updates
	DeliveryID *uint   `json:"delivery_id,omitempty"`
	DriverID   *uint   `json:"driver_id,omitempty"`
	Latitude   float64 `json:"latitude,omitempty"`
	Longitude  float64 `json:"longitude,omitempty"`
	Speed      float64 `json:"speed,omitempty"`
	Heading    float64 `json:"heading,omitempty"`
	Accuracy   float64 `json:"accuracy,omitempty"`

	// For status changes
	OldStatus string `json:"old_status,omitempty"`
	NewStatus string `json:"new_status,omitempty"`

	// For delivery events
	EventType string                 `json:"event_type,omitempty"` // PICKUP, DELIVERED, FAILED, CANCELLED, ASSIGNED
	EventData map[string]interface{} `json:"event_data,omitempty"`

	// For driver events
	DriverEvent  string `json:"driver_event,omitempty"` // SHIFT_START, SHIFT_END, ONLINE, OFFLINE
	DriverName   string `json:"driver_name,omitempty"`
	VehiclePlate string `json:"vehicle_plate,omitempty"`
}

// TrackingSubscription represents a client's tracking subscription.
type TrackingSubscription struct {
	Conn         *websocket.Conn
	BusinessID   uint
	DriverIDs    []uint
	DeliveryIDs  []uint
	ZoneIDs      []uint
	SubscribeAll bool
	mu           sync.Mutex
}

// TrackingHub manages WebSocket connections and message broadcasting.
type TrackingHub struct {
	subscriptions map[*TrackingSubscription]bool
	broadcast     chan *DeliveryTrackingMessage
	register      chan *TrackingSubscription
	unregister    chan *TrackingSubscription
	mu            sync.RWMutex
}

// NewTrackingHub creates a new tracking hub.
func NewTrackingHub() *TrackingHub {
	return &TrackingHub{
		subscriptions: make(map[*TrackingSubscription]bool),
		broadcast:     make(chan *DeliveryTrackingMessage, 256),
		register:      make(chan *TrackingSubscription),
		unregister:    make(chan *TrackingSubscription),
	}
}

// Run starts the tracking hub.
func (h *TrackingHub) Run() {
	for {
		select {
		case sub := <-h.register:
			h.mu.Lock()
			h.subscriptions[sub] = true
			h.mu.Unlock()

		case sub := <-h.unregister:
			h.mu.Lock()
			delete(h.subscriptions, sub)
			h.mu.Unlock()
			sub.Conn.Close()

		case msg := <-h.broadcast:
			h.mu.RLock()
			for sub := range h.subscriptions {
				if sub.shouldReceive(msg) {
					sub.send(msg)
				}
			}
			h.mu.RUnlock()
		}
	}
}

func (s *TrackingSubscription) shouldReceive(msg *DeliveryTrackingMessage) bool {
	if msg.BusinessID == 0 || s.BusinessID != msg.BusinessID {
		return false
	}
	if s.SubscribeAll {
		return true
	}

	// Check driver subscription
	if msg.DriverID != nil {
		for _, id := range s.DriverIDs {
			if id == *msg.DriverID {
				return true
			}
		}
	}

	// Check delivery subscription
	if msg.DeliveryID != nil {
		for _, id := range s.DeliveryIDs {
			if id == *msg.DeliveryID {
				return true
			}
		}
	}

	for _, requested := range s.ZoneIDs {
		for _, zoneID := range msg.ZoneIDs {
			if requested == zoneID {
				return true
			}
		}
	}
	return false
}

func deliveryTrackingScope(deliveryID uint) (uint, []uint, bool) {
	var call delivery.DeliveryCall
	if err := database.DB.Select("business_id", "logistics_business_id", "origin_zone_id", "dest_zone_id").First(&call, deliveryID).Error; err != nil {
		return 0, nil, false
	}
	businessID := uint(0)
	if call.LogisticsBusinessID != nil {
		businessID = *call.LogisticsBusinessID
	} else if call.BusinessID != nil {
		businessID = *call.BusinessID
	}
	zones := make([]uint, 0, 2)
	if call.OriginZoneID != nil {
		zones = append(zones, *call.OriginZoneID)
	}
	if call.DestZoneID != nil && (call.OriginZoneID == nil || *call.DestZoneID != *call.OriginZoneID) {
		zones = append(zones, *call.DestZoneID)
	}
	return businessID, zones, businessID != 0
}

func (s *TrackingSubscription) send(msg *DeliveryTrackingMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := json.Marshal(msg)
	if err != nil {
		return
	}

	s.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := s.Conn.WriteMessage(websocket.TextMessage, data); err != nil {
		return
	}
}

// Global tracking hub instance
var GlobalTrackingHub = NewTrackingHub()

// LogisticTrackingWebSocket handles WebSocket connections for real-time tracking.
func LogisticTrackingWebSocket(c *gin.Context) {
	// Authenticate via token in query param
	token := c.Query("token")
	if token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "token required"})
		return
	}

	claims, err := auth.ValidateAccessToken(token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}

	// Verify business_logistic role
	if claims.UserRole != "business_logistic" {
		c.JSON(http.StatusForbidden, gin.H{"error": "business_logistic role required"})
		return
	}

	// Get business ID from token (UserID is the business ID in this context)
	businessID := claims.UserID

	// Upgrade to WebSocket
	conn, err := auth.Upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	// Parse subscription filters from query params
	driverIDs := parseUintList(c.Query("driver_ids"))
	deliveryIDs := parseUintList(c.Query("delivery_ids"))
	zoneIDs := parseUintList(c.Query("zone_ids"))
	subscribeAll := c.Query("all") == "true"

	sub := &TrackingSubscription{
		Conn:         conn,
		BusinessID:   businessID,
		DriverIDs:    driverIDs,
		DeliveryIDs:  deliveryIDs,
		ZoneIDs:      zoneIDs,
		SubscribeAll: subscribeAll,
	}

	GlobalTrackingHub.register <- sub

	// Handle incoming messages (ping/pong, subscription updates)
	go func() {
		defer func() {
			GlobalTrackingHub.unregister <- sub
		}()

		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				break
			}

			var msg map[string]interface{}
			if err := json.Unmarshal(data, &msg); err != nil {
				continue
			}

			// Handle subscription updates
			if msgType, ok := msg["type"].(string); ok && msgType == "subscribe" {
				if ids, ok := msg["driver_ids"].([]interface{}); ok {
					newIDs := make([]uint, len(ids))
					for i, id := range ids {
						if v, ok := id.(float64); ok {
							newIDs[i] = uint(v)
						}
					}
					sub.DriverIDs = newIDs
				}
				if ids, ok := msg["delivery_ids"].([]interface{}); ok {
					newIDs := make([]uint, len(ids))
					for i, id := range ids {
						if v, ok := id.(float64); ok {
							newIDs[i] = uint(v)
						}
					}
					sub.DeliveryIDs = newIDs
				}
				if all, ok := msg["all"].(bool); ok {
					sub.SubscribeAll = all
				}
			}

			// Handle ping
			if msgType, ok := msg["type"].(string); ok && msgType == "ping" {
				conn.WriteJSON(map[string]interface{}{
					"type":      "pong",
					"timestamp": time.Now(),
				})
			}
		}
	}()

	// Keep connection alive
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteJSON(map[string]interface{}{
				"type":      "ping",
				"timestamp": time.Now(),
			}); err != nil {
				return
			}
		}
	}
}

// BroadcastDeliveryLocation broadcasts a driver location update for a delivery.
func BroadcastDeliveryLocation(deliveryID, driverID uint, lat, lng float64, speed, heading, accuracy float64) {
	businessID, zones, ok := deliveryTrackingScope(deliveryID)
	if !ok {
		return
	}
	msg := &DeliveryTrackingMessage{
		Type:       "LOCATION_UPDATE",
		Timestamp:  time.Now().UTC(),
		BusinessID: businessID, ZoneIDs: zones,
		DeliveryID: &deliveryID,
		DriverID:   &driverID,
		Latitude:   lat,
		Longitude:  lng,
		Speed:      speed,
		Heading:    heading,
		Accuracy:   accuracy,
	}
	GlobalTrackingHub.broadcast <- msg
}

// BroadcastDeliveryStatusChange broadcasts a delivery status change.
func BroadcastDeliveryStatusChange(deliveryID uint, oldStatus, newStatus string) {
	businessID, zones, ok := deliveryTrackingScope(deliveryID)
	if !ok {
		return
	}
	msg := &DeliveryTrackingMessage{
		Type:       "STATUS_CHANGE",
		Timestamp:  time.Now().UTC(),
		BusinessID: businessID, ZoneIDs: zones,
		DeliveryID: &deliveryID,
		OldStatus:  oldStatus,
		NewStatus:  newStatus,
	}
	GlobalTrackingHub.broadcast <- msg
}

// BroadcastDeliveryEvent broadcasts a delivery event (pickup, delivered, etc.).
func BroadcastDeliveryEvent(deliveryID uint, eventType string, eventData map[string]interface{}) {
	businessID, zones, ok := deliveryTrackingScope(deliveryID)
	if !ok {
		return
	}
	msg := &DeliveryTrackingMessage{
		Type:       "DELIVERY_EVENT",
		Timestamp:  time.Now().UTC(),
		BusinessID: businessID, ZoneIDs: zones,
		DeliveryID: &deliveryID,
		EventType:  eventType,
		EventData:  eventData,
	}
	GlobalTrackingHub.broadcast <- msg
}

// BroadcastDriverEvent broadcasts a driver event (shift start/end, online/offline).
func BroadcastDriverEvent(driverID uint, driverName, vehiclePlate, eventType string) {
	var agent users.DeliveryAgent
	if err := database.DB.Select("business_id").First(&agent, driverID).Error; err != nil || agent.BusinessID == nil {
		return
	}
	msg := &DeliveryTrackingMessage{
		Type:         "DRIVER_EVENT",
		Timestamp:    time.Now().UTC(),
		BusinessID:   *agent.BusinessID,
		DriverID:     &driverID,
		DriverEvent:  eventType,
		DriverName:   driverName,
		VehiclePlate: vehiclePlate,
	}
	GlobalTrackingHub.broadcast <- msg
}

// LogisticTrackingSubscribe allows clients to manage subscriptions via REST.
func LogisticTrackingSubscribe(c *gin.Context) {
	// This endpoint returns the WebSocket URL and connection info
	_ = middleware.GetBusinessID(c)

	wsURL := "/api/ws/tracking"
	if c.Request.TLS != nil {
		wsURL = "wss://" + c.Request.Host + wsURL
	} else {
		wsURL = "ws://" + c.Request.Host + wsURL
	}

	c.JSON(http.StatusOK, gin.H{
		"websocket_url":     wsURL,
		"token_query_param": "token",
		"subscription_filters": gin.H{
			"driver_ids":   "comma-separated driver IDs",
			"delivery_ids": "comma-separated delivery IDs",
			"zone_ids":     "comma-separated zone IDs",
			"all":          "true/false - subscribe to all events",
		},
		"message_types": []string{
			"LOCATION_UPDATE",
			"STATUS_CHANGE",
			"DELIVERY_EVENT",
			"DRIVER_EVENT",
		},
	})
}

// LogisticTrackingActiveConnections returns active WebSocket connections count.
func LogisticTrackingActiveConnections(c *gin.Context) {
	GlobalTrackingHub.mu.RLock()
	count := len(GlobalTrackingHub.subscriptions)
	GlobalTrackingHub.mu.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"active_connections": count,
		"timestamp":          time.Now().UTC(),
	})
}

func parseUintList(s string) []uint {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	result := make([]uint, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		v, err := strconv.ParseUint(p, 10, 64)
		if err == nil {
			result = append(result, uint(v))
		}
	}
	return result
}

// LogisticDriverLocationUpdate handles driver location updates from mobile app.
func LogisticDriverLocationUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		DriverID   uint    `json:"driver_id" form:"driver_id" binding:"required"`
		Latitude   float64 `json:"latitude" form:"latitude" binding:"required"`
		Longitude  float64 `json:"longitude" form:"longitude" binding:"required"`
		Speed      float64 `json:"speed,omitempty" form:"speed"`
		Heading    float64 `json:"heading,omitempty" form:"heading"`
		Accuracy   float64 `json:"accuracy,omitempty" form:"accuracy"`
		DeliveryID *uint   `json:"delivery_id,omitempty" form:"delivery_id"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify driver belongs to this business
	var driver users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, req.DriverID).First(&driver).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	// Update driver location
	driver.Latitude = req.Latitude
	driver.Longitude = req.Longitude
	driver.UpdatedAt = time.Now().UTC()
	database.DB.Save(&driver)

	// If associated with a delivery, update delivery tracking too
	if req.DeliveryID != nil {
		var call delivery.DeliveryCall
		if err := database.DB.Where("business_id = ? AND id = ? AND driver_id = ?", businessID, *req.DeliveryID, req.DriverID).First(&call).Error; err == nil {
			// Update delivery with current location
			call.DestLatitude = req.Latitude
			call.DestLongitude = req.Longitude
			database.DB.Save(&call)

			// Broadcast location update
			BroadcastDeliveryLocation(*req.DeliveryID, req.DriverID, req.Latitude, req.Longitude, req.Speed, req.Heading, req.Accuracy)
		}
	}

	// Broadcast driver location
	BroadcastDeliveryLocation(0, req.DriverID, req.Latitude, req.Longitude, req.Speed, req.Heading, req.Accuracy)

	c.JSON(http.StatusOK, gin.H{
		"message":   "location updated",
		"driver_id": req.DriverID,
		"timestamp": time.Now().UTC(),
	})
}

// LogisticDeliveryLocationHistory returns location history for a delivery.
func LogisticDeliveryLocationHistory(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	deliveryID := strings.TrimSpace(c.Query("delivery_id"))
	if deliveryID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "delivery_id required"})
		return
	}

	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).First(&call, deliveryID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	// In a real implementation, this would query a separate location_history table
	// For now, return current location and key milestones
	history := []gin.H{
		{
			"timestamp": call.CreatedAt,
			"event":     "CREATED",
			"latitude":  call.PickupLatitude,
			"longitude": call.PickupLongitude,
		},
	}

	if call.AcceptedAt != nil {
		history = append(history, gin.H{
			"timestamp": *call.AcceptedAt,
			"event":     "ASSIGNED",
			"latitude":  call.PickupLatitude,
			"longitude": call.PickupLongitude,
		})
	}

	if call.CompletedAt != nil {
		history = append(history, gin.H{
			"timestamp": *call.CompletedAt,
			"event":     "DELIVERED",
			"latitude":  call.DestLatitude,
			"longitude": call.DestLongitude,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": history})
}
