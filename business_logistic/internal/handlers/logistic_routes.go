package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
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
	if math.IsNaN(req.DepotLat) || math.IsInf(req.DepotLat, 0) || req.DepotLat < -90 || req.DepotLat > 90 ||
		math.IsNaN(req.DepotLng) || math.IsInf(req.DepotLng, 0) || req.DepotLng < -180 || req.DepotLng > 180 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "depot coordinates are invalid"})
		return
	}

	if len(req.DeliveryIDs) < 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least 2 deliveries required for optimization"})
		return
	}
	if len(req.DeliveryIDs) > 500 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at most 500 deliveries can be optimized in one job"})
		return
	}
	if req.TimeWindows || req.VehicleCapacityM3 != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "time windows and volume capacity are not supported by the current optimizer"})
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
	if job.Algorithm != logistics.OptimizationAlgorithmNearestNeighbor {
		c.JSON(http.StatusBadRequest, gin.H{"error": "only NEAREST_NEIGHBOR is currently supported"})
		return
	}
	if job.OptimizeFor == "" {
		job.OptimizeFor = "DISTANCE"
	}
	if !strings.EqualFold(job.OptimizeFor, "DISTANCE") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "the supported nearest-neighbor optimizer currently supports DISTANCE only"})
		return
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
	db := database.DB
	started := time.Now().UTC()
	fail := func(err error) {
		finished := time.Now().UTC()
		_ = db.Model(&logistics.RouteOptimizationJob{}).Where("id = ?", jobID).Updates(map[string]any{
			"status": logistics.OptimizationStatusFailed, "error_message": err.Error(), "completed_at": finished,
		}).Error
	}
	if err := db.Model(&logistics.RouteOptimizationJob{}).Where("id = ?", jobID).Updates(map[string]any{
		"status": logistics.OptimizationStatusRunning, "started_at": started,
	}).Error; err != nil {
		return
	}
	var job logistics.RouteOptimizationJob
	if err := db.First(&job, jobID).Error; err != nil {
		fail(err)
		return
	}
	var calls []delivery.DeliveryCall
	if err := db.Where("business_id = ? AND id IN ? AND status = ?", job.BusinessID, job.DeliveryIDs, delivery.DeliveryCallStatusAvailable).Find(&calls).Error; err != nil {
		fail(err)
		return
	}
	if len(calls) != len(job.DeliveryIDs) {
		fail(fmt.Errorf("one or more deliveries are no longer available"))
		return
	}
	remaining := append([]delivery.DeliveryCall(nil), calls...)
	stops := make([]logistics.OptimizedStop, 0, len(calls))
	lat, lon := job.DepotLat, job.DepotLng
	currentTime := started
	totalDistance, totalWeight := 0.0, 0.0
	const estimatedSpeedKmh = 30.0 // Explicit straight-line planning estimate; no road routing provider is configured.
	for len(remaining) > 0 {
		best, bestDistance := 0, utils.CalculateDistance(lat, lon, remaining[0].DestLatitude, remaining[0].DestLongitude)
		for i := 1; i < len(remaining); i++ {
			distance := utils.CalculateDistance(lat, lon, remaining[i].DestLatitude, remaining[i].DestLongitude)
			if distance < bestDistance {
				best, bestDistance = i, distance
			}
		}
		call := remaining[best]
		if math.IsNaN(call.DestLatitude) || math.IsInf(call.DestLatitude, 0) || call.DestLatitude < -90 || call.DestLatitude > 90 ||
			math.IsNaN(call.DestLongitude) || math.IsInf(call.DestLongitude, 0) || call.DestLongitude < -180 || call.DestLongitude > 180 {
			fail(fmt.Errorf("delivery %d has invalid destination coordinates", call.ID))
			return
		}
		duration := int(math.Ceil(bestDistance / estimatedSpeedKmh * 60))
		currentTime = currentTime.Add(time.Duration(duration) * time.Minute)
		stops = append(stops, logistics.OptimizedStop{
			DeliveryID: call.ID, Sequence: len(stops) + 1, Address: call.DestAddress,
			Lat: call.DestLatitude, Lng: call.DestLongitude, ETA: currentTime, ArrivalTime: currentTime,
			DepartureTime: currentTime, DistanceFromPreviousKm: bestDistance,
			DurationFromPreviousMin: duration, WeightKg: call.WeightKg,
		})
		totalDistance += bestDistance
		totalWeight += call.WeightKg
		lat, lon = call.DestLatitude, call.DestLongitude
		remaining = append(remaining[:best], remaining[best+1:]...)
	}
	returnDistance := utils.CalculateDistance(lat, lon, job.DepotLat, job.DepotLng)
	returnDuration := int(math.Ceil(returnDistance / estimatedSpeedKmh * 60))
	totalDistance += returnDistance
	currentTime = currentTime.Add(time.Duration(returnDuration) * time.Minute)
	if job.VehicleCapacityKg != nil && totalWeight > *job.VehicleCapacityKg {
		fail(fmt.Errorf("route weight %.2f kg exceeds vehicle capacity %.2f kg", totalWeight, *job.VehicleCapacityKg))
		return
	}
	if job.MaxDistanceKm != nil && totalDistance > *job.MaxDistanceKm {
		fail(fmt.Errorf("route distance %.2f km exceeds maximum %.2f km", totalDistance, *job.MaxDistanceKm))
		return
	}
	if job.MaxDurationMin != nil && int(currentTime.Sub(started).Minutes()) > *job.MaxDurationMin {
		fail(fmt.Errorf("estimated duration exceeds configured maximum"))
		return
	}
	result := logistics.OptimizedRouteResult{Stops: stops, EstimationMethod: "NEAREST_NEIGHBOR_GEODESIC_ESTIMATE", AssumedSpeedKmh: estimatedSpeedKmh, TotalDistanceKm: totalDistance,
		TotalDurationMin: int(currentTime.Sub(started).Minutes()), Timestamp: time.Now().UTC()}
	finished := time.Now().UTC()
	if err := db.Model(&job).Updates(map[string]any{
		"status": logistics.OptimizationStatusCompleted, "completed_at": finished,
		"optimized_route": datatypes.NewJSONType(result), "total_distance_km": totalDistance,
		"total_duration_min": result.TotalDurationMin, "deliveries_count": len(stops), "unassigned_count": 0,
	}).Error; err != nil {
		fail(err)
	}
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
