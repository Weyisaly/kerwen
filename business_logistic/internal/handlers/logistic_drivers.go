package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Logistics Driver Management
// ---------------------------------------------------------------

// LogisticDriverList returns the logistics business's drivers with filtering and pagination.
func LogisticDriverList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&users.DeliveryAgent{}).Where("business_id = ?", businessID)

	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_available = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("status")); raw != "" {
		q = q.Where("status = ?", raw)
	}
	if raw := strings.TrimSpace(c.Query("vehicle_type")); raw != "" {
		q = q.Where("vehicle_type = ?", raw)
	}
	if raw := strings.TrimSpace(c.Query("subscription_type")); raw != "" {
		q = q.Where("subscription_type = ?", raw)
	}

	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR phone_number ILIKE ? OR email ILIKE ?", like, like, like)
	}

	utils.RespondPaginated[users.DeliveryAgent](c, q, "name", "status", "vehicle_type", "created_at")
}

// LogisticDriverCreate creates a new driver for the logistics business.
func LogisticDriverCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		FirstName        string `json:"first_name" form:"first_name" binding:"required"`
		LastName         string `json:"last_name" form:"last_name" binding:"required"`
		Phone            string `json:"phone" form:"phone" binding:"required"`
		Email            string `json:"email,omitempty" form:"email"`
		VehicleType      string `json:"vehicle_type,omitempty" form:"vehicle_type"`
		VehiclePlate     string `json:"vehicle_plate,omitempty" form:"vehicle_plate"`
		LicenseNumber    string `json:"license_number,omitempty" form:"license_number"`
		LicenseExpiry    string `json:"license_expiry,omitempty" form:"license_expiry"`       // YYYY-MM-DD
		SubscriptionType string `json:"subscription_type,omitempty" form:"subscription_type"` // COMMISSION, MONTHLY, SALARY
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Check if phone already exists
	var existing users.DeliveryAgent
	if err := database.DB.Where("phone_number = ?", req.Phone).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "driver with this phone already exists"})
		return
	}

	// Create driver
	agent := users.DeliveryAgent{
		BusinessID:       &businessID,
		Login:            req.Phone,
		Password:         "changeme", // Default password, should be changed on first login
		Name:             req.FirstName + " " + req.LastName,
		PhoneNumber:      req.Phone,
		Email:            req.Email,
		VehicleType:      req.VehicleType,
		VehicleNumber:    req.VehiclePlate,
		Status:           "available",
		IsAvailable:      true,
		SubscriptionType: req.SubscriptionType,
	}

	if req.LicenseNumber != "" {
		// Could store in metadata or extend model
	}

	if req.LicenseExpiry != "" {
		if _, err := time.Parse("2006-01-02", req.LicenseExpiry); err == nil {
			// Store in metadata
		}
	}

	if err := database.DB.Create(&agent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "driver created", "data": agent})
}

// LogisticDriverGet returns a single driver.
func LogisticDriverGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.
		Preload("ActiveSubscription").
		Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": agent})
}

// LogisticDriverUpdate updates a driver.
func LogisticDriverUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	var req struct {
		FirstName        *string `json:"first_name,omitempty" form:"first_name"`
		LastName         *string `json:"last_name,omitempty" form:"last_name"`
		Phone            *string `json:"phone,omitempty" form:"phone"`
		Email            *string `json:"email,omitempty" form:"email"`
		VehicleType      *string `json:"vehicle_type,omitempty" form:"vehicle_type"`
		VehiclePlate     *string `json:"vehicle_plate,omitempty" form:"vehicle_plate"`
		Status           *string `json:"status,omitempty" form:"status"`
		IsActive         *bool   `json:"is_active,omitempty" form:"is_active"`
		SubscriptionType *string `json:"subscription_type,omitempty" form:"subscription_type"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.FirstName != nil || req.LastName != nil {
		name := agent.Name
		if req.FirstName != nil {
			name = *req.FirstName + " " + name
		}
		if req.LastName != nil {
			name = name + " " + *req.LastName
		}
		updates["name"] = strings.TrimSpace(name)
	}
	if req.Phone != nil {
		updates["phone_number"] = *req.Phone
	}
	if req.Email != nil {
		updates["email"] = *req.Email
	}
	if req.VehicleType != nil {
		updates["vehicle_type"] = *req.VehicleType
	}
	if req.VehiclePlate != nil {
		updates["vehicle_number"] = *req.VehiclePlate
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if req.SubscriptionType != nil {
		updates["subscription_type"] = *req.SubscriptionType
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&agent).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.First(&agent, agent.ID)
	c.JSON(http.StatusOK, gin.H{"message": "driver updated", "data": agent})
}

// LogisticDriverDelete removes a driver.
func LogisticDriverDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	if err := database.DB.Delete(&agent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "driver deleted"})
}

// LogisticDriverStatusUpdate updates a driver's status.
func LogisticDriverStatusUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		Status      string   `json:"status" form:"status" binding:"required"`
		LocationLat *float64 `json:"location_lat,omitempty" form:"location_lat"`
		LocationLng *float64 `json:"location_lng,omitempty" form:"location_lng"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	agent.Status = req.Status
	if req.LocationLat != nil {
		agent.Latitude = *req.LocationLat
	}
	if req.LocationLng != nil {
		agent.Longitude = *req.LocationLng
	}

	if err := database.DB.Save(&agent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "driver status updated", "data": agent})
}

// LogisticDriverShiftStart starts a shift for a driver.
func LogisticDriverShiftStart(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	var req struct {
		VehicleID *uint   `json:"vehicle_id,omitempty" form:"vehicle_id"`
		ZoneID    *uint   `json:"zone_id,omitempty" form:"zone_id"`
		StartLat  float64 `json:"start_lat,omitempty" form:"start_lat"`
		StartLng  float64 `json:"start_lng,omitempty" form:"start_lng"`
		StartAddr string  `json:"start_address,omitempty" form:"start_address"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Check if driver already has an active shift
	var activeShift logistics.DriverShift
	if err := database.DB.Where("driver_id = ? AND status = ?", agent.ID, logistics.ShiftStatusActive).
		First(&activeShift).Error; err == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "driver already has an active shift"})
		return
	}

	now := time.Now().UTC()
	shift := logistics.DriverShift{
		BusinessID:     businessID,
		DriverID:       agent.ID,
		VehicleID:      req.VehicleID,
		ZoneID:         req.ZoneID,
		StartTime:      now,
		EndTime:        now.Add(8 * time.Hour), // Default 8-hour shift
		BreakMinutes:   60,
		Status:         logistics.ShiftStatusActive,
		StartLatitude:  req.StartLat,
		StartLongitude: req.StartLng,
		StartAddress:   req.StartAddr,
	}

	if err := database.DB.Create(&shift).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Update driver status
	agent.Status = "on_shift"
	database.DB.Save(&agent)

	_ = database.DB.Preload("Vehicle").Preload("Zone").First(&shift, shift.ID)
	c.JSON(http.StatusCreated, gin.H{"message": "shift started", "data": shift})
}

// LogisticDriverShiftEnd ends a shift for a driver.
func LogisticDriverShiftEnd(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	var req struct {
		EndLat  float64 `json:"end_lat,omitempty" form:"end_lat"`
		EndLng  float64 `json:"end_lng,omitempty" form:"end_lng"`
		EndAddr string  `json:"end_address,omitempty" form:"end_address"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Find active shift
	var shift logistics.DriverShift
	if err := database.DB.Where("driver_id = ? AND status = ?", agent.ID, logistics.ShiftStatusActive).
		First(&shift).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no active shift found"})
		return
	}

	now := time.Now().UTC()
	shift.EndTime = now
	shift.Status = logistics.ShiftStatusCompleted
	shift.EndLatitude = req.EndLat
	shift.EndLongitude = req.EndLng
	shift.EndAddress = req.EndAddr

	if err := database.DB.Save(&shift).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Update driver status
	agent.Status = "available"
	database.DB.Save(&agent)

	// Calculate shift stats
	_ = database.DB.Preload("Vehicle").Preload("Zone").First(&shift, shift.ID)
	c.JSON(http.StatusOK, gin.H{"message": "shift ended", "data": shift})
}

// LogisticDriverShifts returns shift history for a driver.
func LogisticDriverShifts(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	q := database.DB.Model(&logistics.DriverShift{}).Where("driver_id = ?", agent.ID)

	if raw := strings.TrimSpace(c.Query("status")); raw != "" {
		q = q.Where("status = ?", logistics.ShiftStatus(raw))
	}

	// Date range
	if fromStr := strings.TrimSpace(c.Query("from")); fromStr != "" {
		if t, err := time.Parse("2006-01-02", fromStr); err == nil {
			q = q.Where("start_time >= ?", t)
		}
	}
	if toStr := strings.TrimSpace(c.Query("to")); toStr != "" {
		if t, err := time.Parse("2006-01-02", toStr); err == nil {
			q = q.Where("start_time <= ?", t.Add(24*time.Hour))
		}
	}

	q = q.Preload("Vehicle").Preload("Zone").Order("start_time DESC")

	utils.RespondPaginated[logistics.DriverShift](c, q, "start_time", "status", "created_at")
}

// LogisticDriverStats returns statistics for a driver.
func LogisticDriverStats(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	var stats vendors.VendorDeliveryAgentStats

	// Total deliveries assigned
	if err := database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? AND driver_id = ?", businessID, agent.ID).
		Count(&stats.TotalDeliveries).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Completed deliveries
	if err := database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? AND driver_id = ? AND status = ?", businessID, agent.ID, delivery.DeliveryCallStatusCompleted).
		Count(&stats.CompletedDeliveries).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Cancelled deliveries
	if err := database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? AND driver_id = ? AND status = ?", businessID, agent.ID, delivery.DeliveryCallStatusCancelled).
		Count(&stats.CancelledDeliveries).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Total earnings
	if err := database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? AND driver_id = ? AND status = ?", businessID, agent.ID, delivery.DeliveryCallStatusCompleted).
		Select("COALESCE(SUM(agent_net_earnings), 0)").Scan(&stats.TotalEarnings).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Use only completed deliveries with both timestamps; missing timestamps are excluded.
	if err := database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? AND driver_id = ? AND status = ? AND accepted_at IS NOT NULL AND completed_at IS NOT NULL", businessID, agent.ID, delivery.DeliveryCallStatusCompleted).
		Select("COALESCE(AVG(EXTRACT(EPOCH FROM (completed_at - accepted_at)) / 60), 0)").Scan(&stats.AvgDeliveryTime).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	stats.Rating = agent.Rating

	c.JSON(http.StatusOK, gin.H{"data": stats})
}

// LogisticDriverEarnings returns earnings breakdown for a driver.
func LogisticDriverEarnings(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	// Date range
	fromStr := strings.TrimSpace(c.Query("from"))
	toStr := strings.TrimSpace(c.Query("to"))

	var from, to time.Time
	var err error
	if fromStr != "" {
		from, err = time.Parse("2006-01-02", fromStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date"})
			return
		}
	} else {
		from = time.Now().AddDate(0, -1, 0)
	}
	if toStr != "" {
		to, err = time.Parse("2006-01-02", toStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date"})
			return
		}
		to = to.Add(24 * time.Hour)
	} else {
		to = time.Now()
	}

	// Get delivery calls in range
	var calls []delivery.DeliveryCall
	database.DB.Where("business_id = ? AND driver_id = ? AND status = ? AND created_at >= ? AND created_at <= ?",
		businessID, agent.ID, delivery.DeliveryCallStatusCompleted, from, to).
		Find(&calls)

	var totalEarnings, totalDistance, totalCashCollected float64
	for _, call := range calls {
		totalEarnings += call.AgentNetEarnings
		totalDistance += call.DistanceKm
		totalCashCollected += call.CashCollectedFromCustomer
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"driver_id":            agent.ID,
			"driver_name":          agent.Name,
			"period_from":          from.Format("2006-01-02"),
			"period_to":            to.Format("2006-01-02"),
			"total_deliveries":     len(calls),
			"total_earnings":       totalEarnings,
			"total_distance_km":    totalDistance,
			"total_cash_collected": totalCashCollected,
			"avg_earnings_per_delivery": func() float64 {
				if len(calls) == 0 {
					return 0
				}
				return totalEarnings / float64(len(calls))
			}(),
		},
	})
}
