package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Logistics Route Optimization
// ---------------------------------------------------------------

// LogisticRouteOptimize performs route optimization for a set of deliveries.
func LogisticRouteOptimize(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req logistics.RouteOptimizationRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(req.DeliveryIDs) < 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least 2 deliveries required for optimization"})
		return
	}

	// Verify all deliveries belong to this business and are assignable
	var calls []delivery.DeliveryCall
	if err := database.DB.Where("business_id = ? AND id IN ? AND status = ?",
		businessID, req.DeliveryIDs, delivery.DeliveryCallStatusAvailable).Find(&calls).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	if len(calls) != len(req.DeliveryIDs) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "some deliveries not found or not available for optimization"})
		return
	}

	// Verify driver if provided
	if req.DriverID != nil {
		var d users.DeliveryAgent
		if err := database.DB.Where("business_id = ? AND id = ? AND is_available = ?", businessID, *req.DriverID, true).First(&d).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "driver not found or not available"})
			return
		}
	}

	// Verify vehicle if provided
	if req.VehicleID != nil {
		var v logistics.LogisticsVehicle
		if err := database.DB.Where("business_id = ? AND id = ? AND status = ?", businessID, *req.VehicleID, logistics.VehicleStatusActive).First(&v).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "vehicle not found or not active"})
			return
		}
	}

	// Create optimization job
	job := logistics.RouteOptimizationJob{
		BusinessID:        businessID,
		DriverID:          req.DriverID,
		VehicleID:         req.VehicleID,
		Name:              "Auto-optimization " + time.Now().Format("2006-01-02 15:04:05"),
		Algorithm:         req.Algorithm,
		DeliveryIDs:       req.DeliveryIDs,
		DepotLat:          req.DepotLat,
		DepotLng:          req.DepotLng,
		DepotAddress:      req.DepotAddress,
		MaxDistanceKm:     req.MaxDistanceKm,
		MaxDurationMin:    req.MaxDurationMin,
		TimeWindows:       req.TimeWindows,
		VehicleCapacityKg: req.VehicleCapacityKg,
		VehicleCapacityM3: req.VehicleCapacityM3,
		OptimizeFor:       req.OptimizeFor,
		TimeLimitSeconds:  req.TimeLimitSeconds,
		Status:            logistics.OptimizationStatusPending,
	}

	if job.Algorithm == "" {
		job.Algorithm = logistics.OptimizationAlgorithmNearestNeighbor
	}
	if job.OptimizeFor == "" {
		job.OptimizeFor = "DISTANCE"
	}
	if job.TimeLimitSeconds == 0 {
		job.TimeLimitSeconds = 30
	}

	if err := database.DB.Create(&job).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// For now, run optimization synchronously (in production, use background worker)
	go func(jobID uint) {
		optimizeRoute(jobID)
	}(job.ID)

	c.JSON(http.StatusAccepted, gin.H{
		"message": "optimization started",
		"job_id":  job.ID,
		"status":  job.Status,
	})
}

// optimizeRoute runs the route optimization algorithm (background worker).
func optimizeRoute(jobID uint) {
	// This would be implemented with actual optimization algorithms
	// For now, we'll use a simple nearest neighbor approach
	// In production, integrate with OR-Tools, GraphHopper, or custom algorithms

	database.DB.Model(&logistics.RouteOptimizationJob{}).
		Where("id = ?", jobID).
		Updates(map[string]any{
			"status":     logistics.OptimizationStatusRunning,
			"started_at": time.Now(),
		})

	// TODO: Implement actual optimization logic
	// 1. Load deliveries
	// 2. Build distance matrix (using OSRM, GraphHopper, or Google Maps)
	// 3. Run optimization algorithm
	// 4. Save optimized route
	// 5. Update job status

	time.Sleep(2 * time.Second) // Simulate processing

	now := time.Now()
	database.DB.Model(&logistics.RouteOptimizationJob{}).
		Where("id = ?", jobID).
		Updates(map[string]any{
			"status":             logistics.OptimizationStatusCompleted,
			"completed_at":       &now,
			"total_distance_km":  0,
			"total_duration_min": 0,
			"deliveries_count":   0,
		})
}

// LogisticRouteOptimizationStatus returns the status of an optimization job.
func LogisticRouteOptimizationStatus(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var job logistics.RouteOptimizationJob
	if err := database.DB.Where("business_id = ?", businessID).
		First(&job, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "optimization job not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": job})
}

// LogisticRouteOptimizationList returns optimization jobs for the business.
func LogisticRouteOptimizationList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&logistics.RouteOptimizationJob{}).Where("business_id = ?", businessID)

	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", logistics.OptimizationStatus(status))
	}

	if fromStr := strings.TrimSpace(c.Query("from")); fromStr != "" {
		if t, err := time.Parse("2006-01-02", fromStr); err == nil {
			q = q.Where("created_at >= ?", t)
		}
	}
	if toStr := strings.TrimSpace(c.Query("to")); toStr != "" {
		if t, err := time.Parse("2006-01-02", toStr); err == nil {
			q = q.Where("created_at <= ?", t.Add(24*time.Hour))
		}
	}

	q = q.Order("created_at DESC")

	utils.RespondPaginated[logistics.RouteOptimizationJob](c, q, "name", "status", "deliveries_count", "created_at")
}

// LogisticRouteOptimizationGet returns a single optimization job with results.
func LogisticRouteOptimizationGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var job logistics.RouteOptimizationJob
	if err := database.DB.Where("business_id = ?", businessID).
		First(&job, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "optimization job not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": job})
}

// LogisticRouteApply applies an optimized route to deliveries.
func LogisticRouteApply(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var job logistics.RouteOptimizationJob
	if err := database.DB.Where("business_id = ?", businessID).
		First(&job, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "optimization job not found"})
		return
	}

	if job.Status != logistics.OptimizationStatusCompleted {
		c.JSON(http.StatusBadRequest, gin.H{"error": "optimization job not completed"})
		return
	}

	if job.OptimizedRoute == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no optimized route available"})
		return
	}

	route := job.OptimizedRoute.Data()
	if route.Stops == nil || len(route.Stops) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no optimized route data"})
		return
	}

	// Apply the optimized route to deliveries
	tx := database.DB.Begin()
	assigned := 0

	for _, stop := range route.Stops {
		// Update delivery with sequence and driver assignment
		updates := map[string]any{
			"sequence": stop.Sequence,
			"eta":      stop.ETA,
		}
		if job.DriverID != nil {
			updates["driver_id"] = *job.DriverID
		}
		if job.VehicleID != nil {
			updates["vehicle_id"] = *job.VehicleID
		}

		if err := tx.Model(&delivery.DeliveryCall{}).
			Where("business_id = ? AND id = ?", job.BusinessID, stop.DeliveryID).
			Updates(updates).Error; err != nil {
			tx.Rollback()
			utils.InternalError(c, err)
			return
		}
		assigned++
	}

	if err := tx.Commit().Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":             "optimized route applied",
		"assigned_deliveries": assigned,
	})
}
