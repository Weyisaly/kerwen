package handlers

import (
	"caravan/shared/pkg/database"
	deliveryint "caravan/shared/pkg/integration/delivery"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Delivery Agent - Location Tracking
// ---------------------------------------------------------------

// DeliveryAgentLocationUpdate updates the agent's location (batch for battery efficiency)
func DeliveryAgentLocationUpdate(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	var req struct {
		Locations []struct {
			Latitude  float64 `json:"latitude" binding:"required"`
			Longitude float64 `json:"longitude" binding:"required"`
			Speed     float64 `json:"speed,omitempty"`
			Heading   float64 `json:"heading,omitempty"`
			Accuracy  float64 `json:"accuracy,omitempty"`
			Timestamp int64   `json:"timestamp" binding:"required"` // Unix timestamp in seconds
		} `json:"locations" binding:"required,min=1"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify agent
	var agent users.DeliveryAgent
	if err := database.DB.First(&agent, agentID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	// Update agent's current location with the latest point
	if len(req.Locations) > 0 {
		last := req.Locations[len(req.Locations)-1]
		agent.Latitude = last.Latitude
		agent.Longitude = last.Longitude
		agent.UpdatedAt = time.Now().UTC()
		database.DB.Save(&agent)
	}

	// If agent has active delivery, update delivery tracking too
	var activeCall delivery.DeliveryCall
	if err := database.DB.Where("driver_id = ? AND status IN ?", agentID,
		[]string{delivery.DeliveryCallStatusActive, delivery.DeliveryCallStatusInTransit}).
		First(&activeCall).Error; err == nil {
		// Update delivery with current location
		if len(req.Locations) > 0 {
			last := req.Locations[len(req.Locations)-1]
			activeCall.DestLatitude = last.Latitude
			activeCall.DestLongitude = last.Longitude
			if err := database.DB.Save(&activeCall).Error; err != nil {
				utils.InternalError(c, err)
				return
			}
			points := make([]delivery.DeliveryTrackingPoint, 0, len(req.Locations))
			for _, location := range req.Locations {
				at := time.Unix(location.Timestamp, 0).UTC()
				if location.Latitude < -90 || location.Latitude > 90 || location.Longitude < -180 || location.Longitude > 180 || at.After(time.Now().UTC().Add(5*time.Minute)) {
					continue
				}
				points = append(points, delivery.DeliveryTrackingPoint{DeliveryCallID: activeCall.ID, DriverID: agentID, Latitude: location.Latitude, Longitude: location.Longitude, Speed: location.Speed, Heading: location.Heading, Accuracy: location.Accuracy, RecordedAt: at})
			}
			if len(points) > 0 {
				if err := database.DB.Create(&points).Error; err != nil {
					utils.InternalError(c, err)
					return
				}
			}

			// Broadcast location update
			deliveryint.BroadcastDeliveryLocation(activeCall.ID, agentID,
				last.Latitude, last.Longitude, last.Speed, last.Heading, last.Accuracy)
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "location updated", "count": len(req.Locations)})
}

// DeliveryAgentGetTracking returns real-time tracking for a delivery
func DeliveryAgentGetTracking(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	var call delivery.DeliveryCall
	if err := database.DB.
		Preload("Driver").
		Where("driver_id = ?", agentID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	// Get latest location from driver
	var location gin.H
	if call.DriverID != nil {
		var driver users.DeliveryAgent
		if err := database.DB.Select("latitude, longitude, updated_at").First(&driver, *call.DriverID).Error; err == nil {
			location = gin.H{
				"latitude":   driver.Latitude,
				"longitude":  driver.Longitude,
				"updated_at": driver.UpdatedAt,
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"delivery_id":      call.ID,
		"code":             call.Code,
		"status":           call.Status,
		"driver_id":        call.DriverID,
		"driver_name":      call.Driver.Name,
		"pickup":           gin.H{"lat": call.PickupLatitude, "lng": call.PickupLongitude, "address": call.Address},
		"destination":      gin.H{"lat": call.DestLatitude, "lng": call.DestLongitude, "address": call.DestAddress},
		"current_location": location,
		"distance_km":      call.DistanceKm,
		"weight_kg":        call.WeightKg,
		"updated_at":       call.UpdatedAt,
	})
}

// DeliveryAgentNavigation returns navigation directions to pickup/delivery
func DeliveryAgentNavigation(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	var call delivery.DeliveryCall
	if err := database.DB.Where("driver_id = ?", agentID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	// Get agent's current location
	var agent users.DeliveryAgent
	if err := database.DB.Select("latitude, longitude").First(&agent, agentID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent location not found"})
		return
	}

	// Determine target based on delivery status
	var targetLat, targetLng float64
	var targetType string
	if call.Status == delivery.DeliveryCallStatusActive {
		targetLat = call.PickupLatitude
		targetLng = call.PickupLongitude
		targetType = "pickup"
	} else {
		targetLat = call.DestLatitude
		targetLng = call.DestLongitude
		targetType = "delivery"
	}

	// Calculate distance and bearing
	distance := utils.CalculateDistance(agent.Latitude, agent.Longitude, targetLat, targetLng)
	bearing := utils.CalculateBearing(agent.Latitude, agent.Longitude, targetLat, targetLng)

	// In production, integrate with OSRM, GraphHopper, or Google Maps for turn-by-turn
	// For now, return basic straight-line navigation
	c.JSON(http.StatusOK, gin.H{
		"delivery_id":        call.ID,
		"target_type":        targetType,
		"target":             gin.H{"lat": targetLat, "lng": targetLng},
		"current":            gin.H{"lat": agent.Latitude, "lng": agent.Longitude},
		"distance_km":        distance,
		"bearing_deg":        bearing,
		"estimated_time_min": int(distance / 30.0 * 60), // Assume 30 km/h average
		"navigation_url":     fmt.Sprintf("https://www.google.com/maps/dir/?api=1&destination=%f,%f", targetLat, targetLng),
	})
}

// DeliveryAgentGeofenceAlert handles geofence entry/exit events
func DeliveryAgentGeofenceAlert(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	var req struct {
		DeliveryID uint    `json:"delivery_id" binding:"required"`
		EventType  string  `json:"event_type" binding:"required"` // ENTER_PICKUP, EXIT_PICKUP, ENTER_DELIVERY, EXIT_DELIVERY
		Latitude   float64 `json:"latitude" binding:"required"`
		Longitude  float64 `json:"longitude" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var call delivery.DeliveryCall
	if err := database.DB.Where("driver_id = ?", agentID).
		First(&call, req.DeliveryID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	// Broadcast geofence event
	deliveryint.BroadcastDeliveryEvent(call.ID, "GEOFENCE_"+req.EventType, map[string]interface{}{
		"latitude":  req.Latitude,
		"longitude": req.Longitude,
		"timestamp": time.Now().UTC(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "geofence event recorded"})
}
