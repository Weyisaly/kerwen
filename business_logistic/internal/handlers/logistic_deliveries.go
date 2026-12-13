package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Logistics Delivery Operations
// ---------------------------------------------------------------

// LogisticDeliveryList returns the logistics business's delivery calls with filtering and pagination.
func LogisticDeliveryList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&delivery.DeliveryCall{}).Where("business_id = ?", businessID)

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", status)
	}

	driverID := strings.TrimSpace(c.Query("driver_id"))
	if driverID != "" {
		q = q.Where("driver_id = ?", driverID)
	}

	zoneID := strings.TrimSpace(c.Query("zone_id"))
	if zoneID != "" {
		q = q.Where("origin_zone_id = ? OR dest_zone_id = ?", zoneID, zoneID)
	}

	tier := strings.TrimSpace(c.Query("tier"))
	if tier != "" {
		q = q.Where("tier = ?", tier)
	}

	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("code ILIKE ? OR customer_name ILIKE ? OR customer_phone ILIKE ? OR address ILIKE ? OR dest_address ILIKE ?",
			like, like, like, like, like)
	}

	// Date range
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

	q = q.Preload("Business").Preload("Driver").Preload("DeliveryRate").Preload("OriginZone").Preload("DestZone").
		Order("created_at DESC")

	utils.RespondPaginated[delivery.DeliveryCall](c, q, "code", "status", "tier", "delivery_fee", "created_at")
}

// LogisticDeliveryGet returns a single delivery call with all details.
func LogisticDeliveryGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var call delivery.DeliveryCall
	if err := database.DB.
		Preload("Business").
		Preload("Driver").
		Preload("DeliveryRate").
		Preload("OriginZone").
		Preload("DestZone").
		Preload("Proofs").
		Where("business_id = ?", businessID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": call})
}

// LogisticDeliveryCreate creates a new delivery call.
func LogisticDeliveryCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorDeliveryCallCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.PickupLatitude < -90 || req.PickupLatitude > 90 || req.DeliveryLatitude < -90 || req.DeliveryLatitude > 90 ||
		req.PickupLongitude < -180 || req.PickupLongitude > 180 || req.DeliveryLongitude < -180 || req.DeliveryLongitude > 180 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "delivery coordinates are invalid"})
		return
	}

	// Verify order if provided
	var orderID *uint
	if req.OrderID > 0 {
		var order orders.Order
		if err := database.DB.Where("business_id = ? AND id = ?", businessID, req.OrderID).First(&order).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "order not found"})
			return
		}
		orderID = &req.OrderID
	}

	call := delivery.DeliveryCall{
		BusinessID:      &businessID,
		OrderID:         orderID,
		PickupLatitude:  req.PickupLatitude,
		PickupLongitude: req.PickupLongitude,
		Address:         req.PickupAddress,
		DestLatitude:    req.DeliveryLatitude,
		DestLongitude:   req.DeliveryLongitude,
		DistanceKm:      utils.CalculateDistance(req.PickupLatitude, req.PickupLongitude, req.DeliveryLatitude, req.DeliveryLongitude),
		DestAddress:     req.DeliveryAddress,
		WeightKg:        req.PackageWeight,
		DeliveryFee:     req.PackageValue,
		CurrencyCode:    "TMT",
		Status:          delivery.DeliveryCallStatusAvailable,
		Description:     req.Notes,
	}

	call.OriginZone = utils.FindMatchingDeliveryZone(database.DB, call.PickupLatitude, call.PickupLongitude, call.OriginCityID)
	call.DestZone = utils.FindMatchingDeliveryZone(database.DB, call.DestLatitude, call.DestLongitude, call.DestCityID)
	if call.OriginZone != nil {
		call.OriginZoneID = &call.OriginZone.ID
	}
	if call.DestZone != nil {
		call.DestZoneID = &call.DestZone.ID
	}

	if err := database.DB.Create(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Business").Preload("Driver").Preload("DeliveryRate").
		Preload("OriginZone").Preload("DestZone").First(&call, call.ID)
	c.JSON(http.StatusCreated, gin.H{"message": "delivery created", "data": call})
}

// LogisticDeliveryUpdate updates a delivery call.
func LogisticDeliveryUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	var req vendors.VendorDeliveryCallStatusUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.Status != "" {
		updates["status"] = req.Status
	}
	if req.TrackingCode != "" {
		updates["proof_photo"] = req.TrackingCode
	}
	if req.Notes != "" {
		updates["description"] = req.Notes
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&call).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.Preload("Business").Preload("Driver").First(&call, call.ID)
	c.JSON(http.StatusOK, gin.H{"message": "delivery updated", "data": call})
}

// LogisticDeliveryAssign assigns a driver to a delivery.
func LogisticDeliveryAssign(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		DriverID uint `json:"driver_id" form:"driver_id" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	if call.Status != delivery.DeliveryCallStatusAvailable {
		c.JSON(http.StatusBadRequest, gin.H{"error": "delivery is not available for assignment"})
		return
	}

	// Verify driver belongs to this business and is active
	var driver users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND id = ? AND is_available = ?", businessID, req.DriverID, true).
		First(&driver).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "driver not found or inactive"})
		return
	}

	// Check if driver already has too many active deliveries
	var activeCount int64
	database.DB.Model(&delivery.DeliveryCall{}).
		Where("driver_id = ? AND status IN ?", req.DriverID, []string{delivery.DeliveryCallStatusActive, delivery.DeliveryCallStatusInTransit}).
		Count(&activeCount)

	if activeCount >= 10 { // Configurable limit
		c.JSON(http.StatusBadRequest, gin.H{"error": "driver has too many active deliveries"})
		return
	}

	now := time.Now().UTC()
	call.DriverID = &req.DriverID
	call.Status = delivery.DeliveryCallStatusActive
	call.AcceptedAt = &now

	if err := database.DB.Save(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Update driver status
	driver.Status = "on_delivery"
	database.DB.Save(&driver)

	_ = database.DB.Preload("Driver").First(&call, call.ID)
	c.JSON(http.StatusOK, gin.H{"message": "driver assigned", "data": call})
}

// LogisticDeliveryPickup marks a delivery as picked up.
func LogisticDeliveryPickup(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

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
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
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
	call.AcceptedAt = &now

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

	_ = database.DB.Preload("Proofs").First(&call, call.ID)
	c.JSON(http.StatusOK, gin.H{"message": "pickup confirmed", "data": call})
}

// LogisticDeliveryDeliver marks a delivery as delivered.
func LogisticDeliveryDeliver(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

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
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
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

	// Update driver stats
	if call.DriverID != nil {
		var driver users.DeliveryAgent
		if err := database.DB.First(&driver, *call.DriverID).Error; err == nil {
			driver.Status = "available"
			database.DB.Save(&driver)
		}
	}

	_ = database.DB.Preload("Proofs").First(&call, call.ID)
	c.JSON(http.StatusOK, gin.H{"message": "delivery completed", "data": call})
}

// LogisticDeliveryFail marks a delivery as failed.
func LogisticDeliveryFail(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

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
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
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
	if call.DriverID != nil {
		var driver users.DeliveryAgent
		if err := database.DB.First(&driver, *call.DriverID).Error; err == nil {
			driver.Status = "available"
			database.DB.Save(&driver)
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "delivery marked as failed", "data": call})
}

// LogisticDeliveryCancel cancels a delivery.
func LogisticDeliveryCancel(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		Reason string `json:"reason" form:"reason" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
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
	if call.DriverID != nil {
		var driver users.DeliveryAgent
		if err := database.DB.First(&driver, *call.DriverID).Error; err == nil {
			driver.Status = "available"
			database.DB.Save(&driver)
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "delivery cancelled", "data": call})
}

// LogisticDeliveryBulkCreate creates multiple deliveries from CSV/JSON.
func LogisticDeliveryBulkCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		Deliveries []vendors.VendorLogisticsDeliveryCallCreateRequest `json:"deliveries" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(req.Deliveries) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no deliveries provided"})
		return
	}

	if len(req.Deliveries) > 500 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "maximum 500 deliveries per batch"})
		return
	}

	created := 0
	failed := 0
	errors := []string{}

	tx := database.DB.Begin()

	for i, d := range req.Deliveries {
		call := delivery.DeliveryCall{
			BusinessID:      &businessID,
			PickupLatitude:  d.PickupLatitude,
			PickupLongitude: d.PickupLongitude,
			Address:         d.PickupAddress,
			DestLatitude:    d.DeliveryLatitude,
			DestLongitude:   d.DeliveryLongitude,
			DestAddress:     d.DeliveryAddress,
			WeightKg:        d.PackageWeight,
			DeliveryFee:     d.PackageValue,
			CurrencyCode:    "TMT",
			Status:          delivery.DeliveryCallStatusAvailable,
			Description:     d.Notes,
		}

		if err := tx.Create(&call).Error; err != nil {
			failed++
			errors = append(errors, "row "+strconv.Itoa(i+1)+": "+err.Error())
			continue
		}
		created++
	}

	if failed > 0 {
		tx.Rollback()
	} else {
		tx.Commit()
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "bulk create completed",
		"created": created,
		"failed":  failed,
		"errors":  errors,
	})
}

// LogisticDeliveryTracking returns real-time tracking for a delivery.
func LogisticDeliveryTracking(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var call delivery.DeliveryCall
	if err := database.DB.
		Preload("Driver").
		Where("business_id = ?", businessID).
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
