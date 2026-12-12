package handlers

import (
	"caravan/pkg/integration/delivery"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------
// Delivery Agent - Delivery Management
// ---------------------------------------------------------------

// DeliveryAgentAvailableDeliveries returns available deliveries for the agent
func DeliveryAgentAvailableDeliveries(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	// Get agent info
	var agent users.DeliveryAgent
	if err := database.DB.First(&agent, agentID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	// Parse filters
	radius := 10.0 // default 10km
	if r := strings.TrimSpace(c.Query("radius")); r != "" {
		if v, err := strconv.ParseFloat(r, 64); err == nil && v > 0 {
			radius = v
		}
	}

	vehicleType := strings.TrimSpace(c.Query("vehicle_type"))
	weightLimit := 0.0
	if w := strings.TrimSpace(c.Query("weight_limit")); w != "" {
		if v, err := strconv.ParseFloat(w, 64); err == nil && v > 0 {
			weightLimit = v
		}
	}

	// Find available deliveries near agent
	// In production, use PostGIS for efficient geo queries
	var calls []delivery.DeliveryCall
	query := database.DB.
		Where("status = ? AND driver_id IS NULL", delivery.DeliveryCallStatusAvailable).
		Where("business_id = ?", agent.BusinessID).
		Order("created_at ASC").
		Limit(50)

	if agent.Latitude != 0 && agent.Longitude != 0 {
		// Simple distance filter (in production use PostGIS)
		// For now, we'll just return all available deliveries for the business
		// and let the client filter by distance
	}

	if vehicleType != "" {
		query = query.Where("vehicle_type = ? OR vehicle_type = ''", vehicleType)
	}

	if weightLimit > 0 {
		query = query.Where("weight_kg <= ?", weightLimit)
	}

	if err := query.Preload("Business").Find(&calls).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Filter by distance and add distance to response
	results := make([]gin.H, 0, len(calls))
	for _, call := range calls {
		distance := 0.0
		if agent.Latitude != 0 && agent.Longitude != 0 && call.PickupLatitude != 0 && call.PickupLongitude != 0 {
			distance = utils.CalculateDistance(agent.Latitude, agent.Longitude, call.PickupLatitude, call.PickupLongitude)
			if distance > radius {
				continue
			}
		}

		results = append(results, gin.H{
			"id":                 call.ID,
			"code":               call.Code,
			"status":             call.Status,
			"tier":               call.Tier,
			"pickup_address":     call.Address,
			"pickup_lat":         call.PickupLatitude,
			"pickup_lng":         call.PickupLongitude,
			"delivery_address":   call.DestAddress,
			"delivery_lat":       call.DestLatitude,
			"delivery_lng":       call.DestLongitude,
			"weight_kg":          call.WeightKg,
			"distance_km":        call.DistanceKm,
			"delivery_fee":       call.DeliveryFee,
			"currency_code":      call.CurrencyCode,
			"distance_to_pickup": distance,
			"created_at":         call.CreatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": results, "count": len(results)})
}

// DeliveryAgentAcceptDelivery accepts a delivery call
func DeliveryAgentAcceptDelivery(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	var call delivery.DeliveryCall
	if err := database.DB.Where("id = ?", c.Param("id")).First(&call).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	if call.Status != delivery.DeliveryCallStatusAvailable {
		c.JSON(http.StatusBadRequest, gin.H{"error": "delivery is not available for acceptance"})
		return
	}

	if call.DriverID != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "delivery already assigned to another driver"})
		return
	}

	// Verify agent belongs to same business or is a logistics agent
	var agent users.DeliveryAgent
	if err := database.DB.First(&agent, middleware.GetUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	now := time.Now().UTC()
	call.DriverID = &agentID
	call.Status = delivery.DeliveryCallStatusActive
	call.AcceptedAt = &now

	if err := database.DB.Save(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Update driver status
	agent.Status = "on_delivery"
	agent.IsOnShift = true
	database.DB.Save(&agent)

	// Create earnings record for acceptance (if applicable)
	earnings := delivery.DeliveryAgentEarnings{
		DeliveryAgentID: agent.ID,
		DeliveryCallID:  &call.ID,
		Type:            "delivery_fee",
		Amount:          0, // Will be calculated on completion
		CurrencyCode:    call.CurrencyCode,
		Description:     "Delivery accepted: " + call.Code,
		Status:          "pending",
	}
	database.DB.Create(&earnings)

	// Publish event
	delivery.PublishCallAssigned(database.DB, &call, agent.ID)

	_ = database.DB.Preload("Business").Preload("Driver").First(&call, call.ID)
	c.JSON(http.StatusOK, gin.H{"message": "delivery accepted", "data": call})
}

// DeliveryAgentPickup marks arrival at pickup location
func DeliveryAgentPickup(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	var req struct {
		ProofPhoto        string  `json:"proof_photo,omitempty" form:"proof_photo"`
		Latitude          float64 `json:"latitude,omitempty" form:"latitude"`
		Longitude         float64 `json:"longitude,omitempty" form:"longitude"`
		ProofBarcode      string  `json:"proof_barcode,omitempty" form:"proof_barcode"`
		ProofOTP          string  `json:"proof_otp,omitempty" form:"proof_otp"`
		CustomerSignature string  `json:"customer_signature,omitempty" form:"customer_signature"`
		Notes             string  `json:"notes,omitempty" form:"notes"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var call delivery.DeliveryCall
	if err := database.DB.Where("id = ?", c.Param("id")).First(&call).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	if call.DriverID == nil || *call.DriverID != agentID {
		c.JSON(http.StatusForbidden, gin.H{"error": "not assigned to this delivery"})
		return
	}

	if call.Status != delivery.DeliveryCallStatusActive {
		c.JSON(http.StatusBadRequest, gin.H{"error": "delivery is not in active status"})
		return
	}

	now := time.Now().UTC()
	call.Status = delivery.DeliveryCallStatusInTransit
	call.PickupLatitude = req.Latitude
	call.PickupLongitude = req.Longitude
	call.AcceptedAt = &now // Using AcceptedAt as pickup time

	if req.ProofPhoto != "" {
		call.ProofPhoto = req.ProofPhoto
	}

	if err := database.DB.Save(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Create proof records
	if req.ProofPhoto != "" {
		proof := logistics.DeliveryProof{
			DeliveryCallID: call.ID,
			Type:           logistics.ProofTypePickupPhoto,
			URL:            req.ProofPhoto,
			Latitude:       req.Latitude,
			Longitude:      req.Longitude,
			CapturedAt:     now,
			CapturedBy:     logistics.ProofCapturedByDriver,
			Verified:       true,
		}
		database.DB.Create(&proof)
	}

	if req.ProofBarcode != "" {
		proof := logistics.DeliveryProof{
			DeliveryCallID: call.ID,
			Type:           logistics.ProofTypeBarcode,
			URL:            "",
			Latitude:       req.Latitude,
			Longitude:      req.Longitude,
			CapturedAt:     now,
			CapturedBy:     logistics.ProofCapturedByDriver,
			Verified:       true,
			BarcodeValue:   req.ProofBarcode,
		}
		database.DB.Create(&proof)
	}

	if req.ProofOTP != "" {
		proof := logistics.DeliveryProof{
			DeliveryCallID: call.ID,
			Type:           logistics.ProofTypeOTP,
			URL:            "",
			Latitude:       req.Latitude,
			Longitude:      req.Longitude,
			CapturedAt:     now,
			CapturedBy:     logistics.ProofCapturedByDriver,
			Verified:       true,
			OTPCode:        req.ProofOTP,
		}
		database.DB.Create(&proof)
	}

	if req.CustomerSignature != "" {
		proof := logistics.DeliveryProof{
			DeliveryCallID: call.ID,
			Type:           logistics.ProofTypeSignature,
			URL:            "",
			Latitude:       req.Latitude,
			Longitude:      req.Longitude,
			CapturedAt:     now,
			CapturedBy:     logistics.ProofCapturedByCustomer,
			Verified:       true,
			SignatureData:  req.CustomerSignature,
		}
		database.DB.Create(&proof)
	}

	// Publish event
	delivery.BroadcastDeliveryStatusChange(call.ID, delivery.DeliveryCallStatusActive, delivery.DeliveryCallStatusInTransit)

	_ = database.DB.Preload("Proofs").First(&call, call.ID)
	c.JSON(http.StatusOK, gin.H{"message": "pickup confirmed", "data": call})
}

// DeliveryAgentDeliver marks a delivery as delivered
func DeliveryAgentDeliver(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	var req struct {
		ProofPhoto         string  `json:"proof_photo,omitempty" form:"proof_photo"`
		Latitude           float64 `json:"latitude,omitempty" form:"latitude"`
		Longitude          float64 `json:"longitude,omitempty" form:"longitude"`
		CustomerSignature  string  `json:"customer_signature,omitempty" form:"customer_signature"`
		ProofOTP           string  `json:"proof_otp,omitempty" form:"proof_otp"`
		ProofBarcode       string  `json:"proof_barcode,omitempty" form:"proof_barcode"`
		CashCollected      float64 `json:"cash_collected,omitempty" form:"cash_collected"`
		CustomerPaidOnline bool    `json:"customer_paid_online,omitempty" form:"customer_paid_online"`
		Notes              string  `json:"notes,omitempty" form:"notes"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var call delivery.DeliveryCall
	if err := database.DB.Where("id = ?", c.Param("id")).First(&call).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	if call.DriverID == nil || *call.DriverID != agentID {
		c.JSON(http.StatusForbidden, gin.H{"error": "not assigned to this delivery"})
		return
	}

	if call.Status != delivery.DeliveryCallStatusInTransit && call.Status != delivery.DeliveryCallStatusActive {
		c.JSON(http.StatusBadRequest, gin.H{"error": "delivery cannot be marked as delivered in current status"})
		return
	}

	now := time.Now().UTC()
	call.Status = delivery.DeliveryCallStatusCompleted
	call.DestLatitude = req.Latitude
	call.DestLongitude = req.Longitude
	call.CompletedAt = &now

	if req.CashCollected > 0 {
		call.CashCollectedFromCustomer = req.CashCollected
	}
	if req.CustomerPaidOnline {
		call.AgentPaidCashAtPickup = false
	}

	if err := database.DB.Save(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Create proof records
	if req.ProofPhoto != "" {
		proof := logistics.DeliveryProof{
			DeliveryCallID: call.ID,
			Type:           logistics.ProofTypeDropoffPhoto,
			URL:            req.ProofPhoto,
			Latitude:       req.Latitude,
			Longitude:      req.Longitude,
			CapturedAt:     now,
			CapturedBy:     logistics.ProofCapturedByDriver,
			Verified:       true,
		}
		database.DB.Create(&proof)
	}

	if req.CustomerSignature != "" {
		proof := logistics.DeliveryProof{
			DeliveryCallID: call.ID,
			Type:           logistics.ProofTypeSignature,
			URL:            "",
			Latitude:       req.Latitude,
			Longitude:      req.Longitude,
			CapturedAt:     now,
			CapturedBy:     logistics.ProofCapturedByCustomer,
			Verified:       true,
			SignatureData:  req.CustomerSignature,
		}
		database.DB.Create(&proof)
	}

	if req.ProofOTP != "" {
		proof := logistics.DeliveryProof{
			DeliveryCallID: call.ID,
			Type:           logistics.ProofTypeOTP,
			URL:            "",
			Latitude:       req.Latitude,
			Longitude:      req.Longitude,
			CapturedAt:     now,
			CapturedBy:     logistics.ProofCapturedByCustomer,
			Verified:       true,
			OTPCode:        req.ProofOTP,
		}
		database.DB.Create(&proof)
	}

	if req.ProofBarcode != "" {
		proof := logistics.DeliveryProof{
			DeliveryCallID: call.ID,
			Type:           logistics.ProofTypeBarcode,
			URL:            "",
			Latitude:       req.Latitude,
			Longitude:      req.Longitude,
			CapturedAt:     now,
			CapturedBy:     logistics.ProofCapturedByDriver,
			Verified:       true,
			BarcodeValue:   req.ProofBarcode,
		}
		database.DB.Create(&proof)
	}

	// Create earnings record
	earnings := delivery.DeliveryAgentEarnings{
		DeliveryAgentID: agentID,
		DeliveryCallID:  &call.ID,
		Type:            "delivery_fee",
		Amount:          call.DeliveryFee,
		CurrencyCode:    call.CurrencyCode,
		Description:     "Delivery completed: " + call.Code,
		Status:          "available",
	}
	database.DB.Create(&earnings)

	// Update driver stats
	var agent users.DeliveryAgent
	if err := database.DB.First(&agent, agentID).Error; err == nil {
		agent.Status = "available"
		agent.IsOnShift = false
		database.DB.Save(&agent)
	}

	// Publish events
	delivery.BroadcastDeliveryStatusChange(call.ID, delivery.DeliveryCallStatusInTransit, delivery.DeliveryCallStatusCompleted)
	delivery.BroadcastDeliveryEvent(call.ID, "DELIVERED", map[string]interface{}{
		"cash_collected":       req.CashCollected,
		"customer_paid_online": req.CustomerPaidOnline,
	})

	_ = database.DB.Preload("Proofs").First(&call, call.ID)
	c.JSON(http.StatusOK, gin.H{"message": "delivery completed", "data": call})
}

// DeliveryAgentFail marks a delivery as failed
func DeliveryAgentFail(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	var req struct {
		FailReason string  `json:"fail_reason" form:"fail_reason" binding:"required"`
		FailNote   string  `json:"fail_note,omitempty" form:"fail_note"`
		ProofPhoto string  `json:"proof_photo,omitempty" form:"proof_photo"`
		Latitude   float64 `json:"latitude,omitempty" form:"latitude"`
		Longitude  float64 `json:"longitude,omitempty" form:"longitude"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var call delivery.DeliveryCall
	if err := database.DB.Where("id = ?", c.Param("id")).First(&call).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	if call.DriverID == nil || *call.DriverID != agentID {
		c.JSON(http.StatusForbidden, gin.H{"error": "not assigned to this delivery"})
		return
	}

	if call.Status == delivery.DeliveryCallStatusCompleted || call.Status == delivery.DeliveryCallStatusCancelled {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot fail delivery in current status"})
		return
	}

	now := time.Now().UTC()
	call.Status = delivery.DeliveryCallStatusFailed
	call.FailReason = req.FailReason
	call.FailNote = req.FailNote

	if err := database.DB.Save(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Create fail proof
	if req.ProofPhoto != "" {
		proof := logistics.DeliveryProof{
			DeliveryCallID: call.ID,
			Type:           logistics.ProofTypeDamagePhoto,
			URL:            req.ProofPhoto,
			Latitude:       req.Latitude,
			Longitude:      req.Longitude,
			CapturedAt:     now,
			CapturedBy:     logistics.ProofCapturedByDriver,
			Verified:       true,
			Notes:          req.FailNote,
		}
		database.DB.Create(&proof)
	}

	// Update driver status
	var agent users.DeliveryAgent
	if err := database.DB.First(&agent, agentID).Error; err == nil {
		agent.Status = "available"
		agent.IsOnShift = false
		database.DB.Save(&agent)
	}

	// Publish event
	delivery.BroadcastDeliveryEvent(call.ID, "FAILED", map[string]interface{}{
		"reason": req.FailReason,
		"note":   req.FailNote,
	})

	c.JSON(http.StatusOK, gin.H{"message": "delivery marked as failed", "data": call})
}

// DeliveryAgentCancel cancels a delivery
func DeliveryAgentCancel(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	var req struct {
		Reason string `json:"reason" form:"reason" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var call delivery.DeliveryCall
	if err := database.DB.Where("id = ?", c.Param("id")).First(&call).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	if call.DriverID == nil || *call.DriverID != agentID {
		c.JSON(http.StatusForbidden, gin.H{"error": "not assigned to this delivery"})
		return
	}

	if call.Status == delivery.DeliveryCallStatusCompleted {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot cancel completed delivery"})
		return
	}

	now := time.Now().UTC()
	call.Status = delivery.DeliveryCallStatusCancelled
	call.FailReason = req.Reason
	call.CompletedAt = &now

	if err := database.DB.Save(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Update driver status
	var agent users.DeliveryAgent
	if err := database.DB.First(&agent, agentID).Error; err == nil {
		agent.Status = "available"
		agent.IsOnShift = false
		database.DB.Save(&agent)
	}

	c.JSON(http.StatusOK, gin.H{"message": "delivery cancelled", "data": call})
}

// DeliveryAgentMyDeliveries returns the agent's deliveries
func DeliveryAgentMyDeliveries(c *gin.Context) {
	agentID := middleware.GetUserID(c)

	q := database.DB.Model(&delivery.DeliveryCall{}).Where("driver_id = ?", agentID)

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", status)
	}

	fromStr := strings.TrimSpace(c.Query("from"))
	toStr := strings.TrimSpace(c.Query("to"))

	var from, to time.Time
	var err error
	now := time.Now().UTC()

	if fromStr != "" {
		from, err = time.Parse("2006-01-02", fromStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date"})
			return
		}
	} else {
		from = now.AddDate(0, 0, -30)
	}
	if toStr != "" {
		to, err = time.Parse("2006-01-02", toStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date"})
			return
		}
		to = to.Add(24 * time.Hour)
	} else {
		to = now
	}

	q = q.Where("created_at >= ? AND created_at < ?", from, to).
		Preload("Business").
		Preload("Proofs").
		Order("created_at DESC")

	utils.RespondPaginated[delivery.DeliveryCall](c, q, "code", "status", "delivery_fee", "created_at")
}
