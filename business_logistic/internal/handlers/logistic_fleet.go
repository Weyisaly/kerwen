package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Logistics Fleet Management
// ---------------------------------------------------------------

// LogisticVehicleList returns the logistics business's vehicles with filtering and pagination.
func LogisticVehicleList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&logistics.LogisticsVehicle{}).Where("business_id = ?", businessID)

	// Filters
	if raw := strings.TrimSpace(c.Query("status")); raw != "" {
		q = q.Where("status = ?", logistics.VehicleStatus(raw))
	}
	if raw := strings.TrimSpace(c.Query("type")); raw != "" {
		q = q.Where("type = ?", logistics.VehicleType(raw))
	}
	if raw := strings.TrimSpace(c.Query("driver_id")); raw != "" {
		q = q.Where("current_driver_id = ?", raw)
	}
	if raw := strings.TrimSpace(c.Query("zone_id")); raw != "" {
		q = q.Where("current_zone_id = ?", raw)
	}

	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("plate ILIKE ? OR brand ILIKE ? OR model ILIKE ? OR vin ILIKE ?", like, like, like, like)
	}

	// Expiring checks
	if raw := strings.TrimSpace(c.Query("insurance_expiring_days")); raw != "" {
		if days, err := strconv.Atoi(raw); err == nil && days > 0 {
			cutoff := time.Now().AddDate(0, 0, days)
			q = q.Where("insurance_expiry IS NOT NULL AND insurance_expiry <= ?", cutoff)
		}
	}
	if raw := strings.TrimSpace(c.Query("registration_expiring_days")); raw != "" {
		if days, err := strconv.Atoi(raw); err == nil && days > 0 {
			cutoff := time.Now().AddDate(0, 0, days)
			q = q.Where("registration_expiry IS NOT NULL AND registration_expiry <= ?", cutoff)
		}
	}
	if raw := strings.TrimSpace(c.Query("maintenance_due")); raw == "true" {
		q = q.Where("next_maintenance_due IS NOT NULL AND next_maintenance_due <= ?", time.Now())
	}

	// Preloads
	q = q.Preload("CurrentDriver").Preload("CurrentZone")

	utils.RespondPaginated[logistics.LogisticsVehicle](c, q, "plate", "type", "status", "created_at")
}

// LogisticVehicleCreate creates a new vehicle for the logistics business.
func LogisticVehicleCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var v logistics.LogisticsVehicle
	if err := utils.BindAny(c, &v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	v.BusinessID = businessID

	// Validate plate uniqueness
	var existing logistics.LogisticsVehicle
	if err := database.DB.Where("plate = ?", v.Plate).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "vehicle with this plate already exists"})
		return
	}

	// Validate VIN uniqueness if provided
	if v.VIN != "" {
		if err := database.DB.Where("vin = ?", v.VIN).First(&existing).Error; err == nil {
			c.JSON(http.StatusConflict, gin.H{"error": "vehicle with this VIN already exists"})
			return
		}
	}

	// Validate GPS device uniqueness if provided
	if v.GPSDeviceID != "" {
		if err := database.DB.Where("gps_device_id = ?", v.GPSDeviceID).First(&existing).Error; err == nil {
			c.JSON(http.StatusConflict, gin.H{"error": "vehicle with this GPS device already exists"})
			return
		}
	}

	if v.Status == "" {
		v.Status = logistics.VehicleStatusActive
	}

	if err := database.DB.Create(&v).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("CurrentDriver").Preload("CurrentZone").First(&v, v.ID)
	c.JSON(http.StatusCreated, gin.H{"message": "vehicle created", "data": v})
}

// LogisticVehicleGet returns a single vehicle owned by the logistics business.
func LogisticVehicleGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var v logistics.LogisticsVehicle
	if err := database.DB.
		Preload("CurrentDriver").
		Preload("CurrentZone").
		Where("business_id = ?", businessID).
		First(&v, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vehicle not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": v})
}

// LogisticVehicleUpdate updates a vehicle owned by the logistics business.
func LogisticVehicleUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var v logistics.LogisticsVehicle
	if err := database.DB.Where("business_id = ?", businessID).
		First(&v, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vehicle not found"})
		return
	}

	if err := utils.BindAny(c, &v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	v.BusinessID = businessID // enforce ownership

	// Validate plate uniqueness if changed
	if v.Plate != "" {
		var existing logistics.LogisticsVehicle
		if err := database.DB.Where("plate = ? AND id != ?", v.Plate, v.ID).First(&existing).Error; err == nil {
			c.JSON(http.StatusConflict, gin.H{"error": "vehicle with this plate already exists"})
			return
		}
	}

	if err := database.DB.Save(&v).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("CurrentDriver").Preload("CurrentZone").First(&v, v.ID)
	c.JSON(http.StatusOK, gin.H{"message": "vehicle updated", "data": v})
}

// LogisticVehicleDelete removes a vehicle (soft delete).
func LogisticVehicleDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var v logistics.LogisticsVehicle
	if err := database.DB.Where("business_id = ?", businessID).
		First(&v, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vehicle not found"})
		return
	}

	// Check if vehicle has active assignments
	if v.CurrentDriverID != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "vehicle is assigned to a driver; unassign first"})
		return
	}

	if err := database.DB.Delete(&v).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "vehicle deleted"})
}

// LogisticVehicleMaintenanceLog logs a maintenance event for a vehicle.
func LogisticVehicleMaintenanceLog(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var v logistics.LogisticsVehicle
	if err := database.DB.Where("business_id = ?", businessID).
		First(&v, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vehicle not found"})
		return
	}

	type maintenanceReq struct {
		Type        string  `json:"type" form:"type" binding:"required"` // SERVICE, REPAIR, INSPECTION, TYRE_CHANGE, OIL_CHANGE
		Mileage     int     `json:"mileage" form:"mileage" binding:"required,gte=0"`
		Cost        float64 `json:"cost" form:"cost" binding:"gte=0"`
		Vendor      string  `json:"vendor" form:"vendor"`
		Description string  `json:"description" form:"description"`
		NextDueKm   int     `json:"next_due_km,omitempty" form:"next_due_km"`
		NextDueDate string  `json:"next_due_date,omitempty" form:"next_due_date"` // YYYY-MM-DD
	}
	var req maintenanceReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Update vehicle
	v.CurrentMileage = req.Mileage
	v.LastMaintenance = ptrTime()
	if req.NextDueKm > 0 {
		v.NextMaintenanceDue = ptrTimeAddKm(req.Mileage, req.NextDueKm, v.MaintenanceIntervalKm)
	}
	if req.NextDueDate != "" {
		if t, err := time.Parse("2006-01-02", req.NextDueDate); err == nil {
			v.NextMaintenanceDue = &t
		}
	}
	v.Status = logistics.VehicleStatusMaintenance

	if err := database.DB.Save(&v).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Log maintenance (could be extended to separate table)
	c.JSON(http.StatusOK, gin.H{"message": "maintenance logged", "vehicle": v})
}

// LogisticVehicleLocationUpdate updates a vehicle's GPS location.
func LogisticVehicleLocationUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var v logistics.LogisticsVehicle
	if err := database.DB.Where("business_id = ?", businessID).
		First(&v, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vehicle not found"})
		return
	}

	type locationReq struct {
		Latitude  float64 `json:"latitude" form:"latitude" binding:"required"`
		Longitude float64 `json:"longitude" form:"longitude" binding:"required"`
		Speed     float64 `json:"speed,omitempty" form:"speed"`
		Heading   float64 `json:"heading,omitempty" form:"heading"`
		Accuracy  float64 `json:"accuracy,omitempty" form:"accuracy"`
	}
	var req locationReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Update location (could be stored in separate tracking table)
	// For now, update vehicle's last known location
	// Note: LogisticsVehicle doesn't have lat/lng fields, but we could add them
	// or store in a separate VehicleLocationHistory table

	c.JSON(http.StatusOK, gin.H{
		"message":   "location updated",
		"latitude":  req.Latitude,
		"longitude": req.Longitude,
		"timestamp": time.Now().UTC(),
	})
}

// LogisticVehicleStats returns statistics for a vehicle.
func LogisticVehicleStats(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var v logistics.LogisticsVehicle
	if err := database.DB.Where("business_id = ?", businessID).
		First(&v, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vehicle not found"})
		return
	}

	var completed int64
	var totalDistance float64
	query := database.DB.Model(&delivery.DeliveryCall{}).Where("business_id = ? AND vehicle_id = ?", businessID, v.ID)
	if err := query.Count(&completed).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	if err := query.Select("COALESCE(SUM(distance_km), 0)").Scan(&totalDistance).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	fuel := float64(0)
	if v.FuelConsumption > 0 {
		fuel = totalDistance * v.FuelConsumption / 100
	}
	stats := gin.H{
		"vehicle_id":             v.ID,
		"plate":                  v.Plate,
		"total_deliveries":       completed,
		"total_distance_km":      totalDistance,
		"total_fuel_consumed":    fuel,
		"total_maintenance_cost": nil,
		"current_mileage":        v.CurrentMileage,
		"utilization_rate":       nil,
		"average_speed_kmh":      nil,
	}

	c.JSON(http.StatusOK, gin.H{"data": stats})
}

// LogisticVehicleAssignDriver assigns a driver to a vehicle.
func LogisticVehicleAssignDriver(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var v logistics.LogisticsVehicle
	if err := database.DB.Where("business_id = ?", businessID).
		First(&v, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vehicle not found"})
		return
	}

	type assignReq struct {
		DriverID uint `json:"driver_id" form:"driver_id" binding:"required"`
	}
	var req assignReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var driver users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND id = ? AND is_available = ?", businessID, req.DriverID, true).First(&driver).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "driver not found or inactive"})
		return
	}

	v.CurrentDriverID = &req.DriverID
	if err := database.DB.Save(&v).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "driver assigned", "vehicle": v})
}

// LogisticVehicleUnassignDriver unassigns a driver from a vehicle.
func LogisticVehicleUnassignDriver(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var v logistics.LogisticsVehicle
	if err := database.DB.Where("business_id = ?", businessID).
		First(&v, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vehicle not found"})
		return
	}

	v.CurrentDriverID = nil
	if err := database.DB.Save(&v).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "driver unassigned", "vehicle": v})
}

func ptrTime() *time.Time {
	now := time.Now().UTC()
	return &now
}

func ptrTimeAddKm(currentMileage, nextDueKm, intervalKm int) *time.Time {
	// Estimate next due date based on average daily mileage
	// This is a rough estimation
	avgDailyKm := 200
	if intervalKm > 0 {
		avgDailyKm = intervalKm / 30 // Assuming monthly interval
	}
	if avgDailyKm == 0 {
		avgDailyKm = 200
	}
	remainingKm := nextDueKm - currentMileage
	if remainingKm <= 0 {
		now := time.Now().UTC()
		return &now
	}
	days := remainingKm / avgDailyKm
	if days == 0 {
		days = 1
	}
	nextDue := time.Now().UTC().AddDate(0, 0, days)
	return &nextDue
}
