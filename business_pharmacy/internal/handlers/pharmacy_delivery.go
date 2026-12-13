package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Delivery Management
// ---------------------------------------------------------------

// PharmacyDeliveryOrigin sets/gets the pharmacy's delivery origin point.
func PharmacyDeliveryOrigin(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var biz users.BusinessAccount
	if err := database.DB.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	if c.Request.Method == "GET" {
		c.JSON(http.StatusOK, gin.H{
			"latitude":  biz.Latitude,
			"longitude": biz.Longitude,
			"address":   biz.Address,
		})
		return
	}

	var req vendors.VendorDeliveryOriginRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	biz.Latitude = req.Latitude
	biz.Longitude = req.Longitude
	if req.Address != "" {
		biz.Address = req.Address
	}

	if err := database.DB.Save(&biz).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "delivery origin updated", "latitude": biz.Latitude, "longitude": biz.Longitude})
}

// PharmacyDeliveryZoneList returns the pharmacy's delivery zones (platform zones).
func PharmacyDeliveryZoneList(c *gin.Context) {
	q := database.DB.Model(&delivery.DeliveryZone{}).Where("is_active = ?", true)

	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("zone_name ILIKE ?", like)
	}

	utils.RespondPaginated[delivery.DeliveryZone](c, q, "zone_name", "is_active", "created_at")
}

// PharmacyDeliveryZoneGet returns a single delivery zone.
func PharmacyDeliveryZoneGet(c *gin.Context) {
	var zone delivery.DeliveryZone
	if err := database.DB.First(&zone, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery zone not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": zone})
}

// PharmacyDeliveryRateList returns the pharmacy's delivery rates.
func PharmacyDeliveryRateList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&delivery.DeliveryRate{}).Where("business_id = ?", businessID)

	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_active = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("origin_zone_id")); raw != "" {
		q = q.Where("origin_zone_id = ?", raw)
	}

	utils.RespondPaginated[delivery.DeliveryRate](c, q, "base_price", "is_active", "created_at")
}

// PharmacyDeliveryRateCreate creates a new delivery rate.
func PharmacyDeliveryRateCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorDeliveryRateCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	rate := delivery.DeliveryRate{
		BusinessID:            &businessID,
		OriginZoneID:          &req.ZoneID,
		BasePrice:             req.BaseFee,
		DayBasePrice:          req.BaseFee,
		PricePerKg:            req.PerKgFee,
		PricePerKm:            req.PerKmFee,
		MinPrice:              req.MinFee,
		MaxPrice:              req.MaxFee,
		FreeDeliveryThreshold: req.FreeFrom,
		IsActive:              true,
		OriginType:            "ZONE",
		OriginID:              0,
		IsWithinLocation:      true,
		IsBidirectional:       true,
		Priority:              0,
		Tier:                  delivery.TierStandard,
		CurrencyCode:          "TMT",
	}
	if req.IsActive != nil {
		rate.IsActive = *req.IsActive
	}

	if err := database.DB.Create(&rate).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "delivery rate created", "data": rate})
}

// PharmacyDeliveryRateGet returns a single delivery rate.
func PharmacyDeliveryRateGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var rate delivery.DeliveryRate
	if err := database.DB.Where("business_id = ?", businessID).
		First(&rate, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery rate not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rate})
}

// PharmacyDeliveryRateUpdate updates a delivery rate.
func PharmacyDeliveryRateUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var rate delivery.DeliveryRate
	if err := database.DB.Where("business_id = ?", businessID).
		First(&rate, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery rate not found"})
		return
	}

	var req vendors.VendorDeliveryRateUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.BaseFee != nil {
		updates["base_price"] = *req.BaseFee
		updates["day_base_price"] = *req.BaseFee
	}
	if req.PerKmFee != nil {
		updates["price_per_km"] = *req.PerKmFee
	}
	if req.PerKgFee != nil {
		updates["price_per_kg"] = *req.PerKgFee
	}
	if req.MinFee != nil {
		updates["min_price"] = *req.MinFee
	}
	if req.MaxFee != nil {
		updates["max_price"] = *req.MaxFee
	}
	if req.FreeFrom != nil {
		updates["free_delivery_threshold"] = *req.FreeFrom
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&rate).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.First(&rate, rate.ID)
	c.JSON(http.StatusOK, gin.H{"message": "delivery rate updated", "data": rate})
}

// PharmacyDeliveryRateDelete removes a delivery rate.
func PharmacyDeliveryRateDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var rate delivery.DeliveryRate
	if err := database.DB.Where("business_id = ?", businessID).
		First(&rate, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery rate not found"})
		return
	}

	if err := database.DB.Delete(&rate).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "delivery rate deleted"})
}

// PharmacyDeliveryPriceCalculate calculates delivery price for given coordinates.
func PharmacyDeliveryPriceCalculate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorDeliveryPriceCalculateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	match, breakdown, distance, zoneName, err := delivery.CalculateBusinessQuote(database.DB, businessID,
		req.PickupLatitude, req.PickupLongitude, req.DeliveryLatitude, req.DeliveryLongitude,
		req.PackageWeight, req.PackageValue, req.ZoneID)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	response := vendors.VendorDeliveryPriceCalculateResponse{
		EstimatedFee: breakdown.Total, CurrencyCode: breakdown.Currency, DistanceKm: distance,
		ZoneName:  zoneName,
		Breakdown: map[string]float64{"base": breakdown.Base, "weight_fee": breakdown.WeightFee, "distance_fee": breakdown.DistanceFee, "delivery": breakdown.Delivery, "doorstep_fee": breakdown.DoorstepFee},
	}
	_ = match

	c.JSON(http.StatusOK, gin.H{"data": response})
}

// PharmacyDeliveryCallList returns the pharmacy's delivery calls.
func PharmacyDeliveryCallList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&delivery.DeliveryCall{}).Where("business_id = ?", businessID)

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", status)
	}

	q = q.Preload("Order").Preload("Driver").Order("created_at DESC")

	utils.RespondPaginated[delivery.DeliveryCall](c, q, "status", "created_at")
}

// PharmacyDeliveryCallCreate creates a new delivery call.
func PharmacyDeliveryCallCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorDeliveryCallCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	call := delivery.DeliveryCall{
		BusinessID:      &businessID,
		OrderID:         &req.OrderID,
		PickupLatitude:  req.PickupLatitude,
		PickupLongitude: req.PickupLongitude,
		Address:         req.PickupAddress,
		DestLatitude:    req.DeliveryLatitude,
		DestLongitude:   req.DeliveryLongitude,
		DestAddress:     req.DeliveryAddress,
		WeightKg:        req.PackageWeight,
		DeliveryFee:     req.PackageValue, // Using PackageValue as delivery fee for now
		CurrencyCode:    "TMT",
		Status:          delivery.DeliveryCallStatusAvailable,
		Description:     req.Notes,
	}

	if err := database.DB.Create(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Order").Preload("Driver").First(&call, call.ID)
	c.JSON(http.StatusCreated, gin.H{"message": "delivery call created", "data": call})
}

// PharmacyDeliveryCallGet returns a single delivery call.
func PharmacyDeliveryCallGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var call delivery.DeliveryCall
	if err := database.DB.
		Preload("Order").
		Preload("Driver").
		Where("business_id = ?", businessID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery call not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": call})
}

// PharmacyDeliveryCallUpdateStatus updates a delivery call's status.
func PharmacyDeliveryCallUpdateStatus(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorDeliveryCallStatusUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery call not found"})
		return
	}

	call.Status = req.Status
	if req.TrackingCode != "" {
		call.ProofPhoto = req.TrackingCode
	}
	if req.Notes != "" {
		call.Description = req.Notes
	}

	if err := database.DB.Save(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "delivery call status updated", "data": call})
}

// PharmacyLogisticsBusinessRateList returns available logistics businesses with their rates.
func PharmacyLogisticsBusinessRateList(c *gin.Context) {
	var logistics []users.BusinessAccount
	database.DB.Where("is_logistics = ? AND logistics_available = ? AND is_active_status = ?", true, true, true).
		Find(&logistics)

	rates := make([]vendors.VendorLogisticsBusinessRate, 0, len(logistics))
	for _, l := range logistics {
		// Get the logistics business's delivery rates
		var ratesList []delivery.DeliveryRate
		database.DB.Where("business_id = ? AND is_active = ?", l.ID, true).Find(&ratesList)

		for _, r := range ratesList {
			rates = append(rates, vendors.VendorLogisticsBusinessRate{
				BusinessID:   l.ID,
				BusinessName: l.Name,
				BaseFee:      r.BasePrice,
				PerKmFee:     0, // Not available in model
				PerKgFee:     r.PricePerKg,
				MinFee:       r.DoorstepFee,
				MaxFee:       0, // Not available in model
				FreeFrom:     0, // Not available in model
				IsActive:     r.IsActive,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": rates})
}

// PharmacyLogisticsDeliveryCallCreate creates a delivery call using a logistics business.
func PharmacyLogisticsDeliveryCallCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorLogisticsDeliveryCallCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify logistics business exists and is active
	var logistics users.BusinessAccount
	if err := database.DB.Where("id = ? AND is_logistics = ? AND logistics_available = ?", req.LogisticsBusinessID, true, true).
		First(&logistics).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "logistics business not found or not available"})
		return
	}

	call := delivery.DeliveryCall{
		BusinessID:      &businessID,
		OrderID:         &req.OrderID,
		PickupLatitude:  req.PickupLatitude,
		PickupLongitude: req.PickupLongitude,
		Address:         req.PickupAddress,
		DestLatitude:    req.DeliveryLatitude,
		DestLongitude:   req.DeliveryLongitude,
		DestAddress:     req.DeliveryAddress,
		WeightKg:        req.PackageWeight,
		DeliveryFee:     req.PackageValue,
		CurrencyCode:    "TMT",
		Status:          delivery.DeliveryCallStatusAvailable,
		Description:     req.Notes,
	}

	if err := database.DB.Create(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Order").Preload("Driver").First(&call, call.ID)
	c.JSON(http.StatusCreated, gin.H{"message": "logistics delivery call created", "data": call})
}
