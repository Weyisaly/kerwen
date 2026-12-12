package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"gorm.io/datatypes"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Logistics Zone Coverage Management
// ---------------------------------------------------------------

// LogisticZoneCoverageList returns zone coverage assignments for the business.
func LogisticZoneCoverageList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&logistics.DeliveryZoneCoverage{}).Where("business_id = ?", businessID)

	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", logistics.ZoneCoverageStatus(status))
	}
	if role := strings.TrimSpace(c.Query("role")); role != "" {
		q = q.Where("role = ?", logistics.ZoneCoverageRole(role))
	}
	if driverID := strings.TrimSpace(c.Query("driver_id")); driverID != "" {
		q = q.Where("driver_id = ?", driverID)
	}
	if zoneID := strings.TrimSpace(c.Query("zone_id")); zoneID != "" {
		q = q.Where("zone_id = ?", zoneID)
	}
	if available := strings.TrimSpace(c.Query("available_now")); available == "true" {
		// This would filter by current availability - simplified for now
		q = q.Where("status = ? AND current_deliveries < max_concurrent_deliveries",
			logistics.ZoneCoverageStatusActive)
	}

	q = q.Preload("Driver").Preload("Zone").Order("priority DESC, created_at DESC")

	utils.RespondPaginated[logistics.DeliveryZoneCoverage](c, q, "role", "status", "priority", "created_at")
}

// LogisticZoneCoverageCreate creates a new zone coverage assignment.
func LogisticZoneCoverageCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		DriverID                uint                   `json:"driver_id" form:"driver_id" binding:"required"`
		ZoneID                  uint                   `json:"zone_id" form:"zone_id" binding:"required"`
		Role                    string                 `json:"role" form:"role"` // PRIMARY, BACKUP, ON_DEMAND, EXCLUSIVE
		MaxConcurrentDeliveries int                    `json:"max_concurrent_deliveries" form:"max_concurrent_deliveries"`
		Priority                int                    `json:"priority" form:"priority"`
		ValidFrom               string                 `json:"valid_from,omitempty" form:"valid_from"` // YYYY-MM-DD
		ValidTo                 string                 `json:"valid_to,omitempty" form:"valid_to"`     // YYYY-MM-DD
		AvailabilitySchedule    map[string]interface{} `json:"availability_schedule,omitempty" form:"availability_schedule"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify driver
	var driver users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, req.DriverID).First(&driver).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	// Verify zone
	var zone delivery.DeliveryZone
	if err := database.DB.Where("id = ? AND is_active = ?", req.ZoneID, true).First(&zone).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "zone not found or inactive"})
		return
	}

	// Check for existing coverage
	var existing logistics.DeliveryZoneCoverage
	if err := database.DB.Where("business_id = ? AND driver_id = ? AND zone_id = ?",
		businessID, req.DriverID, req.ZoneID).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "coverage already exists for this driver and zone"})
		return
	}

	role := logistics.ZoneCoverageRoleOnDemand
	if req.Role != "" {
		role = logistics.ZoneCoverageRole(req.Role)
	}

	maxConcurrent := 5
	if req.MaxConcurrentDeliveries > 0 {
		maxConcurrent = req.MaxConcurrentDeliveries
	}

	coverage := logistics.DeliveryZoneCoverage{
		BusinessID:              businessID,
		DriverID:                req.DriverID,
		ZoneID:                  req.ZoneID,
		Role:                    role,
		Status:                  logistics.ZoneCoverageStatusPending,
		MaxConcurrentDeliveries: maxConcurrent,
		Priority:                req.Priority,
	}

	if req.ValidFrom != "" {
		if t, err := time.Parse("2006-01-02", req.ValidFrom); err == nil {
			coverage.ValidFrom = &t
		}
	}
	if req.ValidTo != "" {
		if t, err := time.Parse("2006-01-02", req.ValidTo); err == nil {
			coverage.ValidTo = &t
		}
	}

	if req.AvailabilitySchedule != nil {
		// Convert map to WeeklySchedule
		schedule := logistics.WeeklySchedule{}
		for day, dayData := range req.AvailabilitySchedule {
			if dayMap, ok := dayData.(map[string]interface{}); ok {
				ds := logistics.DaySchedule{}
				if enabled, ok := dayMap["enabled"].(bool); ok {
					ds.Enabled = enabled
				}
				if start, ok := dayMap["start_time"].(string); ok {
					ds.StartTime = start
				}
				if end, ok := dayMap["end_time"].(string); ok {
					ds.EndTime = end
				}
				if maxDel, ok := dayMap["max_deliveries"].(float64); ok {
					ds.MaxDeliveries = int(maxDel)
				}
				if breaks, ok := dayMap["breaks"].([]interface{}); ok {
					for _, b := range breaks {
						if breakMap, ok := b.(map[string]interface{}); ok {
							br := logistics.BreakPeriod{}
							if start, ok := breakMap["start_time"].(string); ok {
								br.StartTime = start
							}
							if end, ok := breakMap["end_time"].(string); ok {
								br.EndTime = end
							}
							if reason, ok := breakMap["reason"].(string); ok {
								br.Reason = reason
							}
							ds.Breaks = append(ds.Breaks, br)
						}
					}
				}
				schedule[day] = ds
			}
		}
		coverage.AvailabilitySchedule = datatypes.NewJSONType(schedule)
	}

	if err := database.DB.Create(&coverage).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Driver").Preload("Zone").First(&coverage, coverage.ID)
	c.JSON(http.StatusCreated, gin.H{"message": "zone coverage created", "data": coverage})
}

// LogisticZoneCoverageGet returns a single zone coverage assignment.
func LogisticZoneCoverageGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var coverage logistics.DeliveryZoneCoverage
	if err := database.DB.
		Preload("Driver").
		Preload("Zone").
		Where("business_id = ?", businessID).
		First(&coverage, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "zone coverage not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": coverage})
}

// LogisticZoneCoverageUpdate updates a zone coverage assignment.
func LogisticZoneCoverageUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var coverage logistics.DeliveryZoneCoverage
	if err := database.DB.Where("business_id = ?", businessID).
		First(&coverage, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "zone coverage not found"})
		return
	}

	var req struct {
		Role                    *string                 `json:"role,omitempty" form:"role"`
		Status                  *string                 `json:"status,omitempty" form:"status"`
		MaxConcurrentDeliveries *int                    `json:"max_concurrent_deliveries,omitempty" form:"max_concurrent_deliveries"`
		Priority                *int                    `json:"priority,omitempty" form:"priority"`
		ValidFrom               *string                 `json:"valid_from,omitempty" form:"valid_from"`
		ValidTo                 *string                 `json:"valid_to,omitempty" form:"valid_to"`
		AvailabilitySchedule    *map[string]interface{} `json:"availability_schedule,omitempty" form:"availability_schedule"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.Role != nil {
		updates["role"] = logistics.ZoneCoverageRole(*req.Role)
	}
	if req.Status != nil {
		updates["status"] = logistics.ZoneCoverageStatus(*req.Status)
	}
	if req.MaxConcurrentDeliveries != nil {
		updates["max_concurrent_deliveries"] = *req.MaxConcurrentDeliveries
	}
	if req.Priority != nil {
		updates["priority"] = *req.Priority
	}
	if req.ValidFrom != nil {
		if t, err := time.Parse("2006-01-02", *req.ValidFrom); err == nil {
			updates["valid_from"] = t
		}
	}
	if req.ValidTo != nil {
		if t, err := time.Parse("2006-01-02", *req.ValidTo); err == nil {
			updates["valid_to"] = t
		}
	}
	if req.AvailabilitySchedule != nil {
		updates["availability_schedule"] = *req.AvailabilitySchedule
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&coverage).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.Preload("Driver").Preload("Zone").First(&coverage, coverage.ID)
	c.JSON(http.StatusOK, gin.H{"message": "zone coverage updated", "data": coverage})
}

// LogisticZoneCoverageDelete removes a zone coverage assignment.
func LogisticZoneCoverageDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var coverage logistics.DeliveryZoneCoverage
	if err := database.DB.Where("business_id = ?", businessID).
		First(&coverage, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "zone coverage not found"})
		return
	}

	// Check if driver has active deliveries in this zone
	var activeCount int64
	database.DB.Model(&delivery.DeliveryCall{}).
		Where("driver_id = ? AND dest_zone_id = ? AND status IN ?",
			coverage.DriverID, coverage.ZoneID,
			[]string{delivery.DeliveryCallStatusActive, delivery.DeliveryCallStatusInTransit}).
		Count(&activeCount)

	if activeCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "driver has active deliveries in this zone; complete or reassign first"})
		return
	}

	if err := database.DB.Delete(&coverage).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "zone coverage deleted"})
}

// LogisticZoneCoverageActivate activates a pending zone coverage.
func LogisticZoneCoverageActivate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var coverage logistics.DeliveryZoneCoverage
	if err := database.DB.Where("business_id = ?", businessID).
		First(&coverage, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "zone coverage not found"})
		return
	}

	if coverage.Status != logistics.ZoneCoverageStatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": "only pending coverage can be activated"})
		return
	}

	coverage.Status = logistics.ZoneCoverageStatusActive
	if err := database.DB.Save(&coverage).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "zone coverage activated", "data": coverage})
}

// LogisticZoneCoverageDeactivate deactivates an active zone coverage.
func LogisticZoneCoverageDeactivate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var coverage logistics.DeliveryZoneCoverage
	if err := database.DB.Where("business_id = ?", businessID).
		First(&coverage, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "zone coverage not found"})
		return
	}

	if coverage.Status != logistics.ZoneCoverageStatusActive {
		c.JSON(http.StatusBadRequest, gin.H{"error": "only active coverage can be deactivated"})
		return
	}

	// Check active deliveries
	var activeCount int64
	database.DB.Model(&delivery.DeliveryCall{}).
		Where("driver_id = ? AND dest_zone_id = ? AND status IN ?",
			coverage.DriverID, coverage.ZoneID,
			[]string{delivery.DeliveryCallStatusActive, delivery.DeliveryCallStatusInTransit}).
		Count(&activeCount)

	if activeCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "driver has active deliveries in this zone"})
		return
	}

	coverage.Status = logistics.ZoneCoverageStatusInactive
	if err := database.DB.Save(&coverage).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "zone coverage deactivated", "data": coverage})
}

// LogisticZoneCoverageAvailableDrivers returns available drivers for a zone.
func LogisticZoneCoverageAvailableDrivers(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	zoneID := strings.TrimSpace(c.Query("zone_id"))
	if zoneID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "zone_id required"})
		return
	}

	var zone delivery.DeliveryZone
	if err := database.DB.Where("id = ? AND is_active = ?", zoneID, true).First(&zone).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "zone not found"})
		return
	}

	// Find active coverages for this zone
	var coverages []logistics.DeliveryZoneCoverage
	database.DB.Where("business_id = ? AND zone_id = ? AND status = ? AND current_deliveries < max_concurrent_deliveries",
		businessID, zoneID, logistics.ZoneCoverageStatusActive).
		Preload("Driver").
		Order("priority DESC").
		Find(&coverages)

	drivers := make([]gin.H, 0, len(coverages))
	for _, c := range coverages {
		if c.Driver != nil && c.IsAvailableNow("") {
			if d, ok := (*c.Driver).(*users.DeliveryAgent); ok {
				drivers = append(drivers, gin.H{
					"driver_id":     d.ID,
					"driver_name":   d.Name,
					"driver_phone":  d.PhoneNumber,
					"vehicle_type":  d.VehicleType,
					"vehicle_plate": d.VehicleNumber,
					"current_load":  c.CurrentDeliveries,
					"max_capacity":  c.MaxConcurrentDeliveries,
					"priority":      c.Priority,
					"role":          c.Role,
					"rating":        c.AvgRating,
					"response_time": c.AvgResponseTimeMinutes,
				})
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": drivers, "count": len(drivers)})
}

// LogisticZoneCoverageStats returns coverage statistics for the business.
func LogisticZoneCoverageStats(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var stats struct {
		TotalCoverages  int64          `json:"total_coverages"`
		ActiveCoverages int64          `json:"active_coverages"`
		TotalDrivers    int            `json:"total_drivers"`
		TotalZones      int            `json:"total_zones"`
		ByRole          map[string]int `json:"by_role"`
		ByStatus        map[string]int `json:"by_status"`
	}

	database.DB.Model(&logistics.DeliveryZoneCoverage{}).
		Where("business_id = ?", businessID).
		Count(&stats.TotalCoverages)

	database.DB.Model(&logistics.DeliveryZoneCoverage{}).
		Where("business_id = ? AND status = ?", businessID, logistics.ZoneCoverageStatusActive).
		Count(&stats.ActiveCoverages)

	// Unique drivers with coverage
	var driverIDs []uint
	database.DB.Model(&logistics.DeliveryZoneCoverage{}).
		Where("business_id = ?", businessID).
		Distinct("driver_id").
		Pluck("driver_id", &driverIDs)
	stats.TotalDrivers = len(driverIDs)

	// Unique zones covered
	var zoneIDs []uint
	database.DB.Model(&logistics.DeliveryZoneCoverage{}).
		Where("business_id = ?", businessID).
		Distinct("zone_id").
		Pluck("zone_id", &zoneIDs)
	stats.TotalZones = len(zoneIDs)

	// By role
	var roleStats []struct {
		Role  logistics.ZoneCoverageRole `json:"role"`
		Count int                        `json:"count"`
	}
	database.DB.Model(&logistics.DeliveryZoneCoverage{}).
		Select("role, COUNT(*) as count").
		Where("business_id = ?", businessID).
		Group("role").
		Scan(&roleStats)
	stats.ByRole = make(map[string]int)
	for _, rs := range roleStats {
		stats.ByRole[string(rs.Role)] = rs.Count
	}

	// By status
	var statusStats []struct {
		Status logistics.ZoneCoverageStatus `json:"status"`
		Count  int                          `json:"count"`
	}
	database.DB.Model(&logistics.DeliveryZoneCoverage{}).
		Select("status, COUNT(*) as count").
		Where("business_id = ?", businessID).
		Group("status").
		Scan(&statusStats)
	stats.ByStatus = make(map[string]int)
	for _, ss := range statusStats {
		stats.ByStatus[string(ss.Status)] = ss.Count
	}

	c.JSON(http.StatusOK, gin.H{"data": stats})
}
