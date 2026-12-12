package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Vendor Delivery Functions
//
// All functions require Bearer authentication with role=business
// and are scoped to the authenticated business_id from the token.
// ---------------------------------------------------------------

// ==================================================================
// 1. DELIVERY ORIGIN
//
// Returns the authenticated business's origin data (address, GPS,
// geographic hierarchy) used as the pickup/dispatch point for all
// deliveries. This is read directly from the BusinessAccount record
// identified by the JWT token.
// ==================================================================

// VendorDeliveryOrigin returns the business's delivery origin data.
func VendorDeliveryOrigin(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var biz users.BusinessAccount
	if err := database.DB.
		Preload("City").Preload("State").Preload("Country").
		Preload("District").
		First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	resp := vendors.DeliveryOriginResponse{
		BusinessID:   biz.ID,
		BusinessName: biz.Name,
		Code:         biz.Code,
		Login:        biz.Login,

		CountryID:    biz.CountryID,
		CountryName:  locationName(biz.Country),
		StateID:      biz.StateID,
		StateName:    locationName(biz.State),
		CityID:       biz.CityID,
		CityName:     locationName(biz.City),
		DistrictID:   biz.DistrictID,
		DistrictName: locationName(biz.District),

		Address:            biz.Address,
		AddressLine:        biz.Address,
		PrimaryPhone:       biz.PrimaryPhoneNumber,
		PhoneNumber:        biz.PrimaryPhoneNumber,
		Email:              biz.Email,
		Latitude:           biz.Latitude,
		Longitude:          biz.Longitude,
		IsLogistics:        biz.IsLogistics,
		LogisticsAvailable: biz.LogisticsAvailable,
		LogisticsFleetSize: biz.LogisticsFleetSize,
		IsOpen:             biz.IsOpen,
		AcceptsOrders:      true,
	}

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

// locationName returns a location model's Name or empty string if nil.
func locationName(model interface{}) string {
	if model == nil {
		return ""
	}
	switch m := model.(type) {
	case *location.Country:
		return m.Name
	case *location.State:
		return m.Name
	case *location.City:
		return m.Name
	case *location.District:
		return m.Name
	case *location.Street:
		return m.Name
	case *location.Village:
		return m.Name
	}
	return ""
}

// ==================================================================
// 2. BUSINESS DELIVERY ZONES
//
// CRUD for BusinessDeliveryZone — coverage areas where a business
// offers delivery. Scoped to the authenticated business.
// ==================================================================

// VendorDeliveryZoneList lists the authenticated business's delivery zones.
func VendorDeliveryZoneList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&delivery.BusinessDeliveryZone{}).Where("business_id = ?", businessID)

	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_active = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("is_primary")); raw != "" {
		q = q.Where("is_primary = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("zone_type")); raw != "" {
		q = q.Where("zone_type = ?", raw)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("zone_name ILIKE ? OR label ILIKE ?", like, like)
	}

	q = q.Preload("DeliveryZone").Preload("City").
		Order("is_primary DESC, created_at DESC")

	utils.RespondPaginated[delivery.BusinessDeliveryZone](c, q, "zone_name", "is_primary", "created_at")
}

// VendorDeliveryZoneCreate creates a delivery coverage zone for the business.
func VendorDeliveryZoneCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.BusinessDeliveryZoneCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if !delivery.IsValidLinkZoneType(req.ZoneType) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid zone_type"})
		return
	}

	zone := delivery.BusinessDeliveryZone{
		BusinessID:      businessID,
		DeliveryZoneID:  req.DeliveryZoneID,
		ZoneName:        req.ZoneName,
		ZoneType:        req.ZoneType,
		CityID:          req.CityID,
		IsPrimary:       false,
		IsActive:        true,
		BaseFee:         req.BaseFee,
		CurrencyCode:    req.CurrencyCode,
		Label:           req.Label,
		CenterLatitude:  req.CenterLatitude,
		CenterLongitude: req.CenterLongitude,
		RadiusMeters:    req.RadiusMeters,
		BoundaryPoints:  req.BoundaryPoints,
	}
	if req.IsPrimary != nil {
		zone.IsPrimary = *req.IsPrimary
	}
	if req.IsActive != nil {
		zone.IsActive = *req.IsActive
	}
	if req.CurrencyCode == "" {
		zone.CurrencyCode = "TMT"
	}

	// If this is primary, unset any existing primary zone
	if zone.IsPrimary {
		database.DB.Model(&delivery.BusinessDeliveryZone{}).
			Where("business_id = ? AND is_primary = ?", businessID, true).
			Update("is_primary", false)
	}

	if err := zone.Validate(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	zone.Prepare()

	if err := database.DB.Create(&zone).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	zone.HydrateBoundaryPoints()

	c.JSON(http.StatusCreated, gin.H{"message": "delivery zone created", "data": toZoneResponse(&zone)})
}

// VendorDeliveryZoneGet returns a single business delivery zone.
func VendorDeliveryZoneGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var zone delivery.BusinessDeliveryZone
	if err := database.DB.Where("business_id = ?", businessID).
		Preload("DeliveryZone").Preload("City").
		First(&zone, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery zone not found"})
		return
	}
	zone.HydrateBoundaryPoints()
	c.JSON(http.StatusOK, gin.H{"data": toZoneResponse(&zone)})
}

// VendorDeliveryZoneUpdate updates a business delivery zone.
func VendorDeliveryZoneUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var zone delivery.BusinessDeliveryZone
	if err := database.DB.Where("business_id = ?", businessID).
		First(&zone, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery zone not found"})
		return
	}

	var req vendors.BusinessDeliveryZoneUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.ZoneName != nil {
		updates["zone_name"] = *req.ZoneName
	}
	if req.ZoneType != nil {
		if !delivery.IsValidLinkZoneType(*req.ZoneType) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid zone_type"})
			return
		}
		updates["zone_type"] = *req.ZoneType
	}
	if req.CityID != nil {
		updates["city_id"] = req.CityID
	}
	if req.IsPrimary != nil && *req.IsPrimary {
		database.DB.Model(&delivery.BusinessDeliveryZone{}).
			Where("business_id = ? AND id != ? AND is_primary = ?", businessID, zone.ID, true).
			Update("is_primary", false)
		updates["is_primary"] = true
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if req.BaseFee != nil {
		updates["base_fee"] = *req.BaseFee
	}
	if req.CurrencyCode != nil {
		updates["currency_code"] = strings.ToUpper(strings.TrimSpace(*req.CurrencyCode))
	}
	if req.Label != nil {
		updates["label"] = *req.Label
	}
	if req.CenterLatitude != nil {
		updates["center_latitude"] = *req.CenterLatitude
	}
	if req.CenterLongitude != nil {
		updates["center_longitude"] = *req.CenterLongitude
	}
	if req.RadiusMeters != nil {
		updates["radius_meters"] = *req.RadiusMeters
	}
	if req.BoundaryPoints != nil {
		updates["boundary_points"] = req.BoundaryPoints
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&zone).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.Where("business_id = ?", businessID).
		Preload("DeliveryZone").Preload("City").
		First(&zone, zone.ID)
	zone.HydrateBoundaryPoints()
	c.JSON(http.StatusOK, gin.H{"message": "delivery zone updated", "data": toZoneResponse(&zone)})
}

// VendorDeliveryZoneDelete removes a business delivery zone.
func VendorDeliveryZoneDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var zone delivery.BusinessDeliveryZone
	if err := database.DB.Where("business_id = ?", businessID).
		First(&zone, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery zone not found"})
		return
	}

	if zone.IsPrimary {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot delete the primary zone; assign another zone as primary first"})
		return
	}

	if err := database.DB.Delete(&zone).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "delivery zone deleted"})
}

// toZoneResponse converts a BusinessDeliveryZone to its response DTO.
func toZoneResponse(z *delivery.BusinessDeliveryZone) vendors.BusinessDeliveryZoneResponse {
	resp := vendors.BusinessDeliveryZoneResponse{
		ID:              z.ID,
		BusinessID:      z.BusinessID,
		DeliveryZoneID:  z.DeliveryZoneID,
		ZoneName:        z.ZoneName,
		ZoneType:        z.ZoneType,
		CityID:          z.CityID,
		IsPrimary:       z.IsPrimary,
		IsActive:        z.IsActive,
		BaseFee:         z.BaseFee,
		CurrencyCode:    z.CurrencyCode,
		Label:           z.Label,
		CenterLatitude:  z.CenterLatitude,
		CenterLongitude: z.CenterLongitude,
		RadiusMeters:    z.RadiusMeters,
		Boundary:        z.Boundary,
		BoundaryPoints:  z.BoundaryPoints,
		VertexCount:     z.VertexCount,
		CreatedAt:       z.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		UpdatedAt:       z.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
	if z.City != nil {
		resp.CityName = z.City.Name
	}
	if z.DeliveryZone != nil {
		resp.ZoneName = z.DeliveryZone.ZoneName
	}
	return resp
}

// ==================================================================
// 3. BUSINESS DELIVERY RATES
//
// CRUD for DeliveryRate scoped to the authenticated business.
// Business-specific tariffs take priority over platform defaults.
// ==================================================================

// VendorDeliveryRateList lists the authenticated business's delivery rates.
func VendorDeliveryRateList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&delivery.DeliveryRate{}).Where("business_id = ?", businessID)

	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_active = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("tier")); raw != "" {
		q = q.Where("tier = ?", delivery.DeliveryTier(raw))
	}
	if raw := strings.TrimSpace(c.Query("origin_type")); raw != "" {
		q = q.Where("origin_type = ?", raw)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("notes ILIKE ?", like)
	}

	utils.RespondPaginated[delivery.DeliveryRate](c, q, "tier", "base_price", "priority", "created_at")
}

// VendorDeliveryRateCreate creates a delivery rate for the business.
func VendorDeliveryRateCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.BusinessDeliveryRateCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	tier := delivery.DeliveryTier(strings.ToUpper(strings.TrimSpace(req.Tier)))
	if !tier.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid tier"})
		return
	}
	if req.CurrencyCode == "" {
		req.CurrencyCode = "TMT"
	} else {
		req.CurrencyCode = strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
	}

	rate := delivery.DeliveryRate{
		BusinessID:         &businessID,
		OriginZoneID:       req.OriginZoneID,
		OriginType:         location.LocationType(strings.ToUpper(strings.TrimSpace(req.OriginType))),
		OriginID:           req.OriginID,
		DestZoneID:         req.DestZoneID,
		DestinationType:    (*location.LocationType)(nil),
		DestinationID:      req.DestinationID,
		IsWithinLocation:   false,
		IsBidirectional:    true,
		IsActive:           true,
		Priority:           0,
		Tier:               tier,
		BasePrice:          req.BasePrice,
		DayBasePrice:       req.DayBasePrice,
		NightBasePrice:     req.NightBasePrice,
		NightStartHour:     req.NightStartHour,
		NightEndHour:       req.NightEndHour,
		HasDoorstepFee:     false,
		DoorstepFee:        req.DoorstepFee,
		HasWeightPricing:   false,
		PricePerKg:         req.PricePerKg,
		MaxWeightKg:        req.MaxWeightKg,
		MinDeliveryMinutes: req.MinDeliveryMinutes,
		MaxDeliveryMinutes: req.MaxDeliveryMinutes,
		CurrencyCode:       req.CurrencyCode,
		Notes:              req.Notes,
	}
	if req.IsWithinLocation != nil {
		rate.IsWithinLocation = *req.IsWithinLocation
	}
	if req.IsBidirectional != nil {
		rate.IsBidirectional = *req.IsBidirectional
	}
	if req.IsActive != nil {
		rate.IsActive = *req.IsActive
	}
	if req.Priority != nil {
		rate.Priority = *req.Priority
	}
	if req.HasDoorstepFee != nil {
		rate.HasDoorstepFee = *req.HasDoorstepFee
	}
	if req.HasWeightPricing != nil {
		rate.HasWeightPricing = *req.HasWeightPricing
	}
	if req.DestinationType != nil {
		dt := location.LocationType(strings.ToUpper(strings.TrimSpace(*req.DestinationType)))
		rate.DestinationType = &dt
	}

	rate.Prepare()
	if err := rate.Validate(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := database.DB.Create(&rate).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "delivery rate created", "data": toRateResponse(&rate)})
}

// VendorDeliveryRateGet returns a single business delivery rate.
func VendorDeliveryRateGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var rate delivery.DeliveryRate
	if err := database.DB.Where("business_id = ?", businessID).
		First(&rate, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery rate not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": toRateResponse(&rate)})
}

// VendorDeliveryRateUpdate updates a business delivery rate.
func VendorDeliveryRateUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var rate delivery.DeliveryRate
	if err := database.DB.Where("business_id = ?", businessID).
		First(&rate, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery rate not found"})
		return
	}

	var req vendors.BusinessDeliveryRateUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.OriginZoneID != nil {
		updates["origin_zone_id"] = req.OriginZoneID
	}
	if req.OriginType != nil {
		updates["origin_type"] = strings.ToUpper(strings.TrimSpace(*req.OriginType))
	}
	if req.OriginID != nil {
		updates["origin_id"] = *req.OriginID
	}
	if req.DestZoneID != nil {
		updates["dest_zone_id"] = req.DestZoneID
	}
	if req.DestinationType != nil {
		dt := location.LocationType(strings.ToUpper(strings.TrimSpace(*req.DestinationType)))
		updates["destination_type"] = dt
	}
	if req.DestinationID != nil {
		updates["destination_id"] = req.DestinationID
	}
	if req.IsWithinLocation != nil {
		updates["is_within_location"] = *req.IsWithinLocation
	}
	if req.IsBidirectional != nil {
		updates["is_bidirectional"] = *req.IsBidirectional
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if req.Priority != nil {
		updates["priority"] = *req.Priority
	}
	if req.Tier != nil {
		t := delivery.DeliveryTier(strings.ToUpper(strings.TrimSpace(*req.Tier)))
		if !t.Valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid tier"})
			return
		}
		updates["tier"] = t
	}
	if req.BasePrice != nil {
		updates["base_price"] = *req.BasePrice
	}
	if req.DayBasePrice != nil {
		updates["day_base_price"] = *req.DayBasePrice
	}
	if req.NightBasePrice != nil {
		updates["night_base_price"] = *req.NightBasePrice
	}
	if req.NightStartHour != nil {
		updates["night_start_hour"] = *req.NightStartHour
	}
	if req.NightEndHour != nil {
		updates["night_end_hour"] = *req.NightEndHour
	}
	if req.HasDoorstepFee != nil {
		updates["has_doorstep_fee"] = *req.HasDoorstepFee
	}
	if req.DoorstepFee != nil {
		updates["doorstep_fee"] = *req.DoorstepFee
	}
	if req.HasWeightPricing != nil {
		updates["has_weight_pricing"] = *req.HasWeightPricing
	}
	if req.PricePerKg != nil {
		updates["price_per_kg"] = *req.PricePerKg
	}
	if req.MaxWeightKg != nil {
		updates["max_weight_kg"] = *req.MaxWeightKg
	}
	if req.MinDeliveryMinutes != nil {
		updates["min_delivery_minutes"] = *req.MinDeliveryMinutes
	}
	if req.MaxDeliveryMinutes != nil {
		updates["max_delivery_minutes"] = *req.MaxDeliveryMinutes
	}
	if req.CurrencyCode != nil {
		updates["currency_code"] = strings.ToUpper(strings.TrimSpace(*req.CurrencyCode))
	}
	if req.Notes != nil {
		updates["notes"] = *req.Notes
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&rate).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.Where("business_id = ?", businessID).First(&rate, rate.ID)
	c.JSON(http.StatusOK, gin.H{"message": "delivery rate updated", "data": toRateResponse(&rate)})
}

// VendorDeliveryRateDelete removes a business delivery rate.
func VendorDeliveryRateDelete(c *gin.Context) {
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

// toRateResponse converts a DeliveryRate to its response DTO.
func toRateResponse(r *delivery.DeliveryRate) vendors.BusinessDeliveryRateResponse {
	var destTypeStr *string
	if r.DestinationType != nil {
		s := string(*r.DestinationType)
		destTypeStr = &s
	}
	return vendors.BusinessDeliveryRateResponse{
		ID:                 r.ID,
		BusinessID:         uintPtrVal(r.BusinessID),
		OriginZoneID:       r.OriginZoneID,
		OriginType:         string(r.OriginType),
		OriginID:           r.OriginID,
		DestZoneID:         r.DestZoneID,
		DestinationType:    destTypeStr,
		DestinationID:      r.DestinationID,
		IsWithinLocation:   r.IsWithinLocation,
		IsBidirectional:    r.IsBidirectional,
		IsActive:           r.IsActive,
		Priority:           r.Priority,
		Tier:               string(r.Tier),
		BasePrice:          r.BasePrice,
		DayBasePrice:       r.DayBasePrice,
		NightBasePrice:     r.NightBasePrice,
		NightStartHour:     r.NightStartHour,
		NightEndHour:       r.NightEndHour,
		HasDoorstepFee:     r.HasDoorstepFee,
		DoorstepFee:        r.DoorstepFee,
		HasWeightPricing:   r.HasWeightPricing,
		PricePerKg:         r.PricePerKg,
		MaxWeightKg:        r.MaxWeightKg,
		MinDeliveryMinutes: r.MinDeliveryMinutes,
		MaxDeliveryMinutes: r.MaxDeliveryMinutes,
		CurrencyCode:       r.CurrencyCode,
		Notes:              r.Notes,
		CreatedAt:          r.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		UpdatedAt:          r.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

// ==================================================================
// 4. DELIVERY PRICE CALCULATION
//
// Calculates the delivery price for a shipment using the business's
// rates, falling back to platform defaults.
// ==================================================================

// VendorDeliveryPriceCalculate calculates the delivery price for a
// shipment from the business's origin to a destination zone.
func VendorDeliveryPriceCalculate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.DeliveryPriceCalculateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	tier := delivery.DeliveryTier(strings.ToUpper(strings.TrimSpace(req.Tier)))
	if tier == "" {
		tier = delivery.TierStandard
	}
	if !tier.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid tier"})
		return
	}

	repo := delivery.NewRateRepository(database.DB)
	lookup := delivery.RateLookup{
		OriginZoneID:           req.OriginZoneID,
		DestZoneID:             req.DestZoneID,
		BusinessID:             &businessID,
		Tier:                   tier,
		FallbackToStandardTier: true,
		BusinessOnly:           false,
	}

	match, err := repo.FindApplicableRate(context.Background(), lookup)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	q := delivery.RateQuery{
		WeightKg:     req.WeightKg,
		DistanceKm:   req.DistanceKm,
		OrderAmount:  req.OrderAmount,
		At:           time.Now().UTC(),
		Night:        req.Night,
		Packaging:    req.Packaging,
		PackageCount: req.PackageCount,
		Doorstep:     req.Doorstep,
		Multiplier:   req.Multiplier,
	}
	if q.PackageCount == 0 {
		q.PackageCount = 1
	}

	breakdown, err := match.Rate.Calculate(q)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp := vendors.DeliveryPriceCalculateResponse{
		RateID:       match.Rate.ID,
		Level:        string(match.Level),
		Platform:     match.Platform,
		Reversed:     match.Reversed,
		OriginZoneID: match.OriginZoneID,
		DestZoneID:   match.DestZoneID,
		Base:         breakdown.Base,
		WeightFee:    breakdown.WeightFee,
		DistanceFee:  breakdown.DistanceFee,
		Delivery:     breakdown.Delivery,
		PackagingFee: breakdown.PackagingFee,
		DoorstepFee:  breakdown.DoorstepFee,
		Total:        breakdown.Total,
		IsNight:      breakdown.IsNight,
		FreeDelivery: breakdown.FreeDelivery,
		Currency:     breakdown.Currency,
		MinMinutes:   breakdown.MinMinutes,
		MaxMinutes:   breakdown.MaxMinutes,
	}

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

// PlatformDeliveryPriceCalculate calculates the delivery price using
// platform rates only (BusinessID IS NULL). If no platform rate exists for
// the selected zones, it falls back to IsLogistics=true businesses that have
// delivery rates covering those zones (zone-to-zone).
func PlatformDeliveryPriceCalculate(c *gin.Context) {
	var req vendors.PlatformDeliveryPriceCalculateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	tier := delivery.DeliveryTier(strings.ToUpper(strings.TrimSpace(req.Tier)))
	if tier == "" {
		tier = delivery.TierStandard
	}
	if !tier.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid tier"})
		return
	}

	repo := delivery.NewRateRepository(database.DB)
	// BusinessID is nil and BusinessOnly is false -> only platform rates
	// (business_id IS NULL) are considered.
	lookup := delivery.RateLookup{
		OriginZoneID:           req.OriginZoneID,
		DestZoneID:             req.DestZoneID,
		BusinessID:             nil,
		Tier:                   tier,
		FallbackToStandardTier: true,
		BusinessOnly:           false,
	}

	match, err := repo.FindApplicableRate(context.Background(), lookup)

	resp := vendors.PlatformDeliveryPriceCalculateResponse{
		OriginZoneID:    req.OriginZoneID,
		DestZoneID:      req.DestZoneID,
		HasPlatformRate: false,
	}

	if err != nil {
		// No platform rate found for these zones. Look for logistics businesses
		// (IsLogistics=true) that have delivery rates covering origin -> dest.
		resp.LogisticsRates = findLogisticsRatesForZones(
			req.OriginZoneID, req.DestZoneID,
			req.WeightKg, req.DistanceKm, req.OrderAmount,
			tier, req.Night, req.Packaging, req.PackageCount, req.Doorstep, req.Multiplier,
		)
		c.JSON(http.StatusOK, gin.H{"data": resp})
		return
	}

	// Platform rate found
	q := delivery.RateQuery{
		WeightKg:     req.WeightKg,
		DistanceKm:   req.DistanceKm,
		OrderAmount:  req.OrderAmount,
		At:           time.Now().UTC(),
		Night:        req.Night,
		Packaging:    req.Packaging,
		PackageCount: req.PackageCount,
		Doorstep:     req.Doorstep,
		Multiplier:   req.Multiplier,
	}
	if q.PackageCount == 0 {
		q.PackageCount = 1
	}

	breakdown, err := match.Rate.Calculate(q)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp.RateID = match.Rate.ID
	resp.Level = string(match.Level)
	resp.Platform = true
	resp.Reversed = match.Reversed
	resp.HasPlatformRate = true
	resp.Base = breakdown.Base
	resp.WeightFee = breakdown.WeightFee
	resp.DistanceFee = breakdown.DistanceFee
	resp.Delivery = breakdown.Delivery
	resp.PackagingFee = breakdown.PackagingFee
	resp.DoorstepFee = breakdown.DoorstepFee
	resp.Total = breakdown.Total
	resp.IsNight = breakdown.IsNight
	resp.FreeDelivery = breakdown.FreeDelivery
	resp.Currency = breakdown.Currency
	resp.MinMinutes = breakdown.MinMinutes
	resp.MaxMinutes = breakdown.MaxMinutes

	// Also include logistics business rates as alternatives
	resp.LogisticsRates = findLogisticsRatesForZones(
		req.OriginZoneID, req.DestZoneID,
		req.WeightKg, req.DistanceKm, req.OrderAmount,
		tier, req.Night, req.Packaging, req.PackageCount, req.Doorstep, req.Multiplier,
	)

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

// findLogisticsRatesForZones returns delivery rates from IsLogistics=true
// businesses that cover the origin -> dest zone route, with calculated prices.
func findLogisticsRatesForZones(
	originZoneID, destZoneID uint,
	weightKg, distanceKm, orderAmount float64,
	tier delivery.DeliveryTier,
	night *bool, packaging bool, packageCount int, doorstep bool, multiplier float64,
) []vendors.LogisticsBusinessRateResponse {
	// Find all active logistics businesses
	var logisticsBizs []users.BusinessAccount
	if err := database.DB.Model(&users.BusinessAccount{}).
		Where("is_logistics = ? AND is_active = ?", true, true).
		Find(&logisticsBizs).Error; err != nil {
		return nil
	}

	var result []vendors.LogisticsBusinessRateResponse

	for _, biz := range logisticsBizs {
		// Find active rates from this logistics business covering origin -> dest
		var rates []delivery.DeliveryRate
		q := database.DB.
			Where("business_id = ? AND is_active = ?", biz.ID, true).
			Where("origin_type = ?", location.LocationTypeZone)

		// Match origin->dest, or origin-only (any dest), or bidirectional dest->origin
		q = q.Where(`
			(origin_id = ? AND (destination_id = ? OR destination_id IS NULL))
			OR (is_bidirectional = ? AND origin_id = ? AND destination_id = ?)
		`, originZoneID, destZoneID, true, destZoneID, originZoneID)

		if err := q.Find(&rates).Error; err != nil {
			continue
		}

		for _, rate := range rates {
			rateQuery := delivery.RateQuery{
				WeightKg:     weightKg,
				DistanceKm:   distanceKm,
				OrderAmount:  orderAmount,
				At:           time.Now().UTC(),
				Night:        night,
				Packaging:    packaging,
				PackageCount: packageCount,
				Doorstep:     doorstep,
				Multiplier:   multiplier,
			}
			if rateQuery.PackageCount == 0 {
				rateQuery.PackageCount = 1
			}

			breakdown, calcErr := rate.Calculate(rateQuery)
			if calcErr != nil {
				continue
			}

			destTypeStr := ""
			if rate.DestinationType != nil {
				destTypeStr = string(*rate.DestinationType)
			}

			result = append(result, vendors.LogisticsBusinessRateResponse{
				RateID:             rate.ID,
				BusinessID:         uintPtrVal(rate.BusinessID),
				BusinessName:       biz.Name,
				Tier:               string(rate.Tier),
				OriginZoneID:       rate.OriginZoneID,
				OriginType:         string(rate.OriginType),
				OriginID:           rate.OriginID,
				DestZoneID:         rate.DestZoneID,
				DestinationType:    &destTypeStr,
				DestinationID:      rate.DestinationID,
				BasePrice:          rate.BasePrice,
				DayBasePrice:       rate.DayBasePrice,
				NightBasePrice:     rate.NightBasePrice,
				CurrencyCode:       rate.CurrencyCode,
				MinDeliveryMinutes: rate.MinDeliveryMinutes,
				MaxDeliveryMinutes: rate.MaxDeliveryMinutes,
				IsActive:           rate.IsActive,

				CalculatedBase:      breakdown.Base,
				CalculatedDelivery:  breakdown.Delivery,
				CalculatedPackaging: breakdown.PackagingFee,
				CalculatedDoorstep:  breakdown.DoorstepFee,
				CalculatedTotal:     breakdown.Total,
				CalculatedCurrency:  breakdown.Currency,
				CalculatedIsNight:   breakdown.IsNight,
			})
		}
	}

	return result
}

// ==================================================================
// 5. DELIVERY CALLS
//
// CRUD for DeliveryCall scoped to the authenticated business.
// Businesses create delivery calls to dispatch orders to couriers.
// ==================================================================

// VendorDeliveryCallList lists the authenticated business's delivery calls.
// Shows calls where the business is either the owner or the logistics customer.
func VendorDeliveryCallList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&delivery.DeliveryCall{}).
		Where("business_id = ? OR logistics_business_id = ?", businessID, businessID)

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", delivery.NormalizeDeliveryCallStatus(status))
	}
	tier := strings.TrimSpace(c.Query("tier"))
	if tier != "" {
		q = q.Where("tier = ?", tier)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("code ILIKE ? OR customer_name ILIKE ? OR customer_phone ILIKE ? OR description ILIKE ?", like, like, like, like)
	}

	q = q.Preload("Business").Preload("Driver").Preload("DeliveryRate").
		Order("created_at DESC")

	utils.RespondPaginated[delivery.DeliveryCall](c, q, "code", "status", "created_at")
}

// VendorDeliveryCallCreate creates a new delivery call for the business.
// Origin defaults to the business's registered address/coordinates.
// If the business does not have LogisticsAvailable=true, a LogisticsBusinessID
// must be provided referencing an active IsLogistics business, or the call
// must use a platform delivery rate.
func VendorDeliveryCallCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.DeliveryCallCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	tier := delivery.DeliveryTier(strings.ToUpper(strings.TrimSpace(req.Tier)))
	if !tier.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid tier"})
		return
	}
	if req.CurrencyCode == "" {
		req.CurrencyCode = "TMT"
	} else {
		req.CurrencyCode = strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
	}
	if req.SettlementMethod == "" {
		req.SettlementMethod = "DIRECT_CASH"
	}

	// Fetch the calling business
	var biz users.BusinessAccount
	if err := database.DB.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	// Logistics availability check
	hasLogistics := biz.LogisticsAvailable && biz.IsLogistics

	// Determine the logistics provider business ID
	var logisticsBusinessID *uint
	var logisticsBiz *users.BusinessAccount

	if req.LogisticsBusinessID != nil && *req.LogisticsBusinessID != 0 {
		// Explicit logistics business requested
		var lb users.BusinessAccount
		if err := database.DB.Where("id = ? AND is_logistics = ? AND is_active = ?",
			*req.LogisticsBusinessID, true, true).First(&lb).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "logistics business not found or not active"})
			return
		}
		logisticsBusinessID = &lb.ID
		logisticsBiz = &lb
	} else if !hasLogistics {
		// No logistics capability and no logistics business specified
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "business does not have logistics capability. Provide logistics_business_id referencing an active logistics business, or use platform delivery rates",
		})
		return
	}

	// Determine BusinessID: if using external logistics, the call belongs to that business
	callBusinessID := businessID
	if logisticsBiz != nil {
		callBusinessID = logisticsBiz.ID
	}

	// Default origin to caller's business coordinates if not provided
	pickupLat := req.PickupLatitude
	pickupLon := req.PickupLongitude
	address := req.Address
	originCityID := req.OriginCityID

	if (pickupLat == 0 && pickupLon == 0) || address == "" {
		pickupLat = biz.Latitude
		pickupLon = biz.Longitude
		if address == "" {
			address = biz.Address
		}
		if biz.CityID != nil {
			originCityID = biz.CityID
		}
	}

	call := delivery.DeliveryCall{
		BusinessID:          &callBusinessID,
		LogisticsBusinessID: logisticsBusinessID,
		OrderID:             req.OrderID,
		Tier:                tier,
		DeliveryRateID:      req.DeliveryRateID,

		OriginCityID:    originCityID,
		PickupLatitude:  pickupLat,
		PickupLongitude: pickupLon,
		Address:         address,

		DestCityID:    req.DestCityID,
		DestLatitude:  req.DestLatitude,
		DestLongitude: req.DestLongitude,
		DestAddress:   req.DestAddress,

		WeightKg:           req.WeightKg,
		DistanceKm:         req.DistanceKm,
		IsNightDelivery:    req.IsNightDelivery,
		HasPackaging:       req.HasPackaging,
		IsDoorstepDelivery: req.IsDoorstepDelivery,
		DeliveryFee:        req.DeliveryFee,
		CurrencyCode:       req.CurrencyCode,

		DriverID:      nil,
		CustomerID:    req.CustomerID,
		CustomerName:  req.CustomerName,
		CustomerPhone: req.CustomerPhone,

		AgentPaidCashAtPickup:     req.AgentPaidCashAtPickup,
		TotalCustomerCollect:      req.TotalCustomerCollect,
		SettlementMethod:          req.SettlementMethod,
		CashCollectedFromCustomer: 0,
		AgentNetEarnings:          0,
		PlatformCommission:        0,
		SubscriptionType:          "",

		Status:       delivery.DeliveryCallStatusAvailable,
		ProofPhoto:   "",
		FailReason:   "",
		FailNote:     "",
		ScheduledFor: req.ScheduledFor,
		AcceptedAt:   nil,
		CompletedAt:  nil,
		Description:  req.Description,
	}

	call.BeforeCreate(nil)

	if err := database.DB.Create(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Business").Preload("LogisticsBusiness").Preload("Driver").Preload("DeliveryRate").First(&call, call.ID)

	c.JSON(http.StatusCreated, gin.H{"message": "delivery call created", "data": toCallResponse(&call)})
}

// VendorDeliveryCallGet returns a single business delivery call.
func VendorDeliveryCallGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ? OR logistics_business_id = ?", businessID, businessID).
		Preload("Business").Preload("LogisticsBusiness").Preload("Driver").Preload("DeliveryRate").
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery call not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": toCallResponse(&call)})
}

// VendorDeliveryCallUpdateStatus updates a delivery call's status.
func VendorDeliveryCallUpdateStatus(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.DeliveryCallUpdateStatusRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	normalized := delivery.NormalizeDeliveryCallStatus(req.Status)
	if normalized == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status"})
		return
	}

	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ? OR logistics_business_id = ?", businessID, businessID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery call not found"})
		return
	}

	updates := map[string]any{
		"status": normalized,
	}
	if req.FailReason != "" {
		updates["fail_reason"] = req.FailReason
	}
	if req.FailNote != "" {
		updates["fail_note"] = req.FailNote
	}
	if req.ProofPhoto != "" {
		updates["proof_photo"] = req.ProofPhoto
	}

	now := time.Now().UTC()
	switch normalized {
	case delivery.DeliveryCallStatusActive:
		updates["accepted_at"] = &now
	case delivery.DeliveryCallStatusCompleted:
		updates["completed_at"] = &now
	}

	if err := database.DB.Model(&call).Updates(updates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Business").Preload("Driver").Preload("DeliveryRate").First(&call, call.ID)
	c.JSON(http.StatusOK, gin.H{"message": "delivery call status updated", "data": toCallResponse(&call)})
}

// toCallResponse converts a DeliveryCall to its response DTO.
func toCallResponse(call *delivery.DeliveryCall) vendors.DeliveryCallResponse {
	return vendors.DeliveryCallResponse{
		ID:                        call.ID,
		Code:                      call.Code,
		OrderID:                   call.OrderID,
		BusinessID:                uintPtrVal(call.BusinessID),
		LogisticsBusinessID:       call.LogisticsBusinessID,
		Tier:                      string(call.Tier),
		DeliveryRateID:            call.DeliveryRateID,
		OriginCityID:              call.OriginCityID,
		PickupLatitude:            call.PickupLatitude,
		PickupLongitude:           call.PickupLongitude,
		Address:                   call.Address,
		DestCityID:                call.DestCityID,
		DestLatitude:              call.DestLatitude,
		DestLongitude:             call.DestLongitude,
		DestAddress:               call.DestAddress,
		WeightKg:                  call.WeightKg,
		DistanceKm:                call.DistanceKm,
		IsNightDelivery:           call.IsNightDelivery,
		HasPackaging:              call.HasPackaging,
		IsDoorstepDelivery:        call.IsDoorstepDelivery,
		DeliveryFee:               call.DeliveryFee,
		CurrencyCode:              call.CurrencyCode,
		DriverID:                  call.DriverID,
		CustomerID:                call.CustomerID,
		CustomerName:              call.CustomerName,
		CustomerPhone:             call.CustomerPhone,
		AgentPaidCashAtPickup:     call.AgentPaidCashAtPickup,
		TotalCustomerCollect:      call.TotalCustomerCollect,
		SettlementMethod:          call.SettlementMethod,
		CashCollectedFromCustomer: call.CashCollectedFromCustomer,
		AgentNetEarnings:          call.AgentNetEarnings,
		PlatformCommission:        call.PlatformCommission,
		SubscriptionType:          call.SubscriptionType,
		Status:                    call.Status,
		ProofPhoto:                call.ProofPhoto,
		FailReason:                call.FailReason,
		FailNote:                  call.FailNote,
		ScheduledFor:              call.ScheduledFor,
		AcceptedAt:                call.AcceptedAt,
		CompletedAt:               call.CompletedAt,
		Description:               call.Description,
		CreatedAt:                 call.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		UpdatedAt:                 call.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

// ==================================================================
// Logistics Business Delivery Rates
//
// Returns delivery rates from businesses where IsLogistics is true.
// These are third-party logistics/delivery providers that can handle
// deliveries on behalf of other businesses.
// ==================================================================

// VendorLogisticsBusinessRateList returns all logistics businesses (IsLogistics=true)
// together with their active delivery rates. The authenticated business can use
// this to find and select a logistics partner for deliveries.
func VendorLogisticsBusinessRateList(c *gin.Context) {
	// Find all logistics businesses
	var logisticsBizs []users.BusinessAccount
	q := database.DB.Model(&users.BusinessAccount{}).
		Where("is_logistics = ?", true).
		Where("is_active = ?", true).
		Preload("City").Preload("Country")

	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR login ILIKE ? OR description ILIKE ?", like, like, like)
	}
	q = q.Order("name ASC")

	if err := q.Find(&logisticsBizs).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// For each logistics business, fetch their active delivery rates
	result := make([]vendors.LogisticsBusinessRateListResponse, 0, len(logisticsBizs))
	for _, biz := range logisticsBizs {
		bizInfo := vendors.LogisticsBusinessInfo{
			ID:                 biz.ID,
			Code:               biz.Code,
			Login:              biz.Login,
			Name:               biz.Name,
			Description:        biz.Description,
			Logo:               biz.Logo,
			Banner:             biz.Banner,
			PrimaryPhoneNumber: biz.PrimaryPhoneNumber,
			Email:              biz.Email,
			Rating:             biz.Rating,
			ReviewCount:        biz.ReviewCount,
			IsLogistics:        biz.IsLogistics,
			LogisticsAvailable: biz.LogisticsAvailable,
			LogisticsFleetSize: biz.LogisticsFleetSize,
			IsOpen:             biz.IsOpen,
			CityID:             biz.CityID,
			CountryID:          biz.CountryID,
			Latitude:           biz.Latitude,
			Longitude:          biz.Longitude,
			Address:            biz.Address,
		}
		if biz.City != nil {
			bizInfo.CityName = biz.City.Name
		}
		if biz.Country != nil {
			bizInfo.CountryName = biz.Country.Name
		}

		// Fetch active delivery rates for this logistics business
		var rates []delivery.DeliveryRate
		if err := database.DB.
			Where("business_id = ? AND is_active = ?", biz.ID, true).
			Order("tier ASC, base_price ASC").
			Find(&rates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}

		rateResponses := make([]vendors.LogisticsBusinessRateResponse, 0, len(rates))
		for _, rate := range rates {
			rateResponses = append(rateResponses, vendors.LogisticsBusinessRateResponse{
				RateID:             rate.ID,
				BusinessID:         uintPtrVal(rate.BusinessID),
				BusinessName:       biz.Name,
				Tier:               string(rate.Tier),
				OriginZoneID:       rate.OriginZoneID,
				OriginType:         string(rate.OriginType),
				OriginID:           rate.OriginID,
				DestZoneID:         rate.DestZoneID,
				DestinationType:    nil,
				DestinationID:      rate.DestinationID,
				BasePrice:          rate.BasePrice,
				DayBasePrice:       rate.DayBasePrice,
				NightBasePrice:     rate.NightBasePrice,
				CurrencyCode:       rate.CurrencyCode,
				MinDeliveryMinutes: rate.MinDeliveryMinutes,
				MaxDeliveryMinutes: rate.MaxDeliveryMinutes,
				IsActive:           rate.IsActive,
			})
			if rate.DestinationType != nil {
				s := string(*rate.DestinationType)
				rateResponses[len(rateResponses)-1].DestinationType = &s
			}
		}

		result = append(result, vendors.LogisticsBusinessRateListResponse{
			Business: bizInfo,
			Rates:    rateResponses,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": result, "count": len(result)})
}

// VendorLogisticsDeliveryCallCreate creates a new delivery call using a specific
// logistics business (IsLogistics=true). The calling business specifies which
// logistics partner should handle the delivery.
func VendorLogisticsDeliveryCallCreate(c *gin.Context) {
	var req vendors.LogisticsDeliveryCallCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify the logistics business exists and is active
	var logisticsBiz users.BusinessAccount
	if err := database.DB.Where("id = ? AND is_logistics = ? AND is_active = ?",
		req.LogisticsBusinessID, true, true).First(&logisticsBiz).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "logistics business not found or not active"})
		return
	}

	tier := delivery.DeliveryTier(strings.ToUpper(strings.TrimSpace(req.Tier)))
	if !tier.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid tier"})
		return
	}
	if req.CurrencyCode == "" {
		req.CurrencyCode = "TMT"
	} else {
		req.CurrencyCode = strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
	}
	if req.SettlementMethod == "" {
		req.SettlementMethod = "DIRECT_CASH"
	}

	// If no delivery rate specified, try to find one from the logistics business
	var rateID *uint
	if req.DeliveryRateID != nil {
		rateID = req.DeliveryRateID
		// Verify the rate belongs to this logistics business
		var cnt int64
		database.DB.Model(&delivery.DeliveryRate{}).
			Where("id = ? AND business_id = ? AND is_active = ?", *req.DeliveryRateID, req.LogisticsBusinessID, true).
			Count(&cnt)
		if cnt == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "delivery rate not found or does not belong to this logistics business"})
			return
		}
	}

	call := delivery.DeliveryCall{
		BusinessID:          &req.LogisticsBusinessID, // The delivery call belongs to the logistics business
		LogisticsBusinessID: &req.LogisticsBusinessID,
		OrderID:             req.OrderID,
		Tier:                tier,
		DeliveryRateID:      rateID,

		OriginCityID:    req.OriginCityID,
		PickupLatitude:  req.PickupLatitude,
		PickupLongitude: req.PickupLongitude,
		Address:         req.Address,

		DestCityID:    req.DestCityID,
		DestLatitude:  req.DestLatitude,
		DestLongitude: req.DestLongitude,
		DestAddress:   req.DestAddress,

		WeightKg:           req.WeightKg,
		DistanceKm:         req.DistanceKm,
		IsNightDelivery:    req.IsNightDelivery,
		HasPackaging:       req.HasPackaging,
		IsDoorstepDelivery: req.IsDoorstepDelivery,
		DeliveryFee:        req.DeliveryFee,
		CurrencyCode:       req.CurrencyCode,

		DriverID:      nil,
		CustomerID:    req.CustomerID,
		CustomerName:  req.CustomerName,
		CustomerPhone: req.CustomerPhone,

		AgentPaidCashAtPickup:     req.AgentPaidCashAtPickup,
		TotalCustomerCollect:      req.TotalCustomerCollect,
		SettlementMethod:          req.SettlementMethod,
		CashCollectedFromCustomer: 0,
		AgentNetEarnings:          0,
		PlatformCommission:        0,
		SubscriptionType:          "",

		Status:       delivery.DeliveryCallStatusAvailable,
		ProofPhoto:   "",
		FailReason:   "",
		FailNote:     "",
		ScheduledFor: req.ScheduledFor,
		AcceptedAt:   nil,
		CompletedAt:  nil,
		Description:  req.Description,
	}

	// Default origin to logistics business coordinates if not provided
	if (call.PickupLatitude == 0 && call.PickupLongitude == 0) || call.Address == "" {
		call.PickupLatitude = logisticsBiz.Latitude
		call.PickupLongitude = logisticsBiz.Longitude
		if call.Address == "" {
			call.Address = logisticsBiz.Address
		}
		if logisticsBiz.CityID != nil {
			call.OriginCityID = logisticsBiz.CityID
		}
	}

	call.BeforeCreate(nil)

	if err := database.DB.Create(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Business").Preload("Driver").Preload("DeliveryRate").First(&call, call.ID)

	c.JSON(http.StatusCreated, gin.H{
		"message": "delivery call created for logistics business",
		"data":    toCallResponse(&call),
	})
}

// uintPtrVal dereferences a *uint, returning 0 if nil.
func uintPtrVal(v *uint) uint {
	if v == nil {
		return 0
	}
	return *v
}

// ==================================================================
// Compile-time type safety checks for location models
// ==================================================================
