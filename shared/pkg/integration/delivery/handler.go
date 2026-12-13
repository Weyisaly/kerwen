package delivery

import (
	"bytes"
	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== UNIFIED DELIVERY HANDLER ====================

// UnifiedDeliveryHandler provides a unified API for all delivery operations across services
type UnifiedDeliveryHandler struct {
	IntegrationService *DeliveryIntegrationService
	WebhookHandler     *WebhookHandler
	Client             *DeliveryServiceClient
}

// BroadcastDeliveryLocation sends live courier coordinates to connected clients.
func BroadcastDeliveryLocation(deliveryID, driverID uint, latitude, longitude, speed, heading, accuracy float64) {
	auth.BroadcastMessage("delivery_location", gin.H{
		"delivery_id": deliveryID, "driver_id": driverID,
		"latitude": latitude, "longitude": longitude, "speed": speed,
		"heading": heading, "accuracy": accuracy, "timestamp": time.Now().UTC(),
	})
}

// BroadcastDeliveryEvent publishes an event associated with a delivery.
func BroadcastDeliveryEvent(deliveryID uint, eventType string, data map[string]interface{}) {
	auth.BroadcastMessage("delivery_event", gin.H{"delivery_id": deliveryID, "event": eventType, "data": data, "timestamp": time.Now().UTC()})
}

// BroadcastDeliveryStatusChange publishes a delivery status transition.
func BroadcastDeliveryStatusChange(deliveryID uint, oldStatus, newStatus string) {
	auth.BroadcastMessage("delivery_status", gin.H{"delivery_id": deliveryID, "old_status": oldStatus, "new_status": newStatus, "timestamp": time.Now().UTC()})
}

// NewUnifiedDeliveryHandler creates a new unified delivery handler
func NewUnifiedDeliveryHandler(db *gorm.DB) *UnifiedDeliveryHandler {
	return &UnifiedDeliveryHandler{
		IntegrationService: NewDeliveryIntegrationService(db),
		WebhookHandler:     &WebhookHandler{Publisher: NewEventPublisher(db)},
		Client:             NewDeliveryServiceClient("", ""),
	}
}

// ==================== UNIFIED DELIVERY ENDPOINTS ====================

// CreateDelivery creates a delivery from any business service
func (h *UnifiedDeliveryHandler) CreateDelivery(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)
	if businessID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "business not authenticated"})
		return
	}

	var req UnifiedDeliveryRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Set source service from context
	req.SourceService = middleware.GetUserRole(c)
	req.BusinessID = businessID

	// Convert to delivery call
	call := req.ToDeliveryCall()

	// Handle logistics business if specified
	if req.LogisticsBusinessID != nil {
		// Verify logistics business
		var logisticsBiz users.BusinessAccount
		if err := database.DB.Where("id = ? AND is_logistics = ? AND logistics_available = ?", *req.LogisticsBusinessID, true, true).First(&logisticsBiz).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "logistics business not found or not available"})
			return
		}

		// Try to find matching rate
		var rate delivery.DeliveryRate
		if err := database.DB.Where("business_id = ? AND is_active = ?", *req.LogisticsBusinessID, true).
			Order("priority DESC").First(&rate).Error; err == nil {
			call.DeliveryRateID = &rate.ID
			call.Tier = rate.Tier
		}
	}

	if err := database.DB.Create(call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Publish event
	PublishCallCreated(database.DB, call)

	// Build response
	resp := ToUnifiedResponse(call)
	if call.DriverID != nil {
		var driver users.DeliveryAgent
		if err := database.DB.First(&driver, *call.DriverID).Error; err == nil {
			resp.AssignedDriver = &DriverInfo{
				ID:           driver.ID,
				Name:         driver.Name,
				Phone:        driver.PhoneNumber,
				VehicleType:  driver.VehicleType,
				VehiclePlate: driver.VehicleNumber,
				Rating:       driver.Rating,
			}
		}
	}

	c.JSON(http.StatusCreated, gin.H{"message": "delivery created", "data": resp})
}

// GetDelivery retrieves a delivery with full details
func (h *UnifiedDeliveryHandler) GetDelivery(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var call delivery.DeliveryCall
	if err := database.DB.
		Preload("Driver").
		Preload("Business").
		Preload("DeliveryRate").
		Preload("OriginZone").
		Preload("DestZone").
		Preload("Proofs").
		Where("business_id = ?", businessID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	resp := ToUnifiedResponse(&call)
	if call.DriverID != nil {
		var driver users.DeliveryAgent
		if err := database.DB.First(&driver, *call.DriverID).Error; err == nil {
			resp.AssignedDriver = &DriverInfo{
				ID:           driver.ID,
				Name:         driver.Name,
				Phone:        driver.PhoneNumber,
				VehicleType:  driver.VehicleType,
				VehiclePlate: driver.VehicleNumber,
				Rating:       driver.Rating,
			}
		}
	}

	// Add pricing breakdown
	if call.DeliveryRateID != nil {
		var rate delivery.DeliveryRate
		if err := database.DB.First(&rate, *call.DeliveryRateID).Error; err == nil {
			resp.Pricing = &PricingBreakdown{
				BaseFee:     rate.BasePrice,
				DistanceFee: 0, // Would calculate from distance
				Total:       call.DeliveryFee,
				Currency:    call.CurrencyCode,
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

// UpdateDelivery updates a delivery
func (h *UnifiedDeliveryHandler) UpdateDelivery(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	var req map[string]interface{}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]interface{}{}
	allowedFields := []string{"status", "proof_photo", "description", "dest_address", "dest_latitude", "dest_longitude", "weight_kg", "delivery_fee", "notes"}
	for _, field := range allowedFields {
		if val, ok := req[field]; ok {
			updates[field] = val
		}
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&call).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.Preload("Driver").Preload("Business").First(&call, call.ID)
	resp := ToUnifiedResponse(&call)
	c.JSON(http.StatusOK, gin.H{"message": "delivery updated", "data": resp})
}

// DeleteDelivery removes a delivery only while it has no active courier work.
func (h *UnifiedDeliveryHandler) DeleteDelivery(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)
	if businessID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "business not authenticated"})
		return
	}
	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}
	if call.Status != delivery.DeliveryCallStatusAvailable && call.Status != delivery.DeliveryCallStatusCancelled && call.Status != delivery.DeliveryCallStatusFailed {
		c.JSON(http.StatusConflict, gin.H{"error": "only unassigned or terminal deliveries can be deleted"})
		return
	}
	if err := database.DB.Delete(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ==================== DRIVER ENDPOINTS ====================

// UpdateDriverStatus updates a driver's status and location
func (h *UnifiedDeliveryHandler) UpdateDriverStatus(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req DriverStatusUpdate
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify driver belongs to business
	var driver users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, req.DriverID).First(&driver).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	// Update driver
	driver.Status = req.Status
	if req.Latitude != 0 {
		driver.Latitude = req.Latitude
	}
	if req.Longitude != 0 {
		driver.Longitude = req.Longitude
	}

	if err := database.DB.Save(&driver).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// If driver has active delivery, broadcast location
	if req.Latitude != 0 && req.Longitude != 0 {
		var activeCall delivery.DeliveryCall
		if err := database.DB.Where("driver_id = ? AND status IN ?", req.DriverID, []string{delivery.DeliveryCallStatusActive, delivery.DeliveryCallStatusInTransit}).First(&activeCall).Error; err == nil {
			BroadcastDeliveryLocation(activeCall.ID, req.DriverID, req.Latitude, req.Longitude, req.Speed, req.Heading, req.Accuracy)
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "driver status updated", "data": driver})
}

// GetDriverShift returns driver's current shift
func (h *UnifiedDeliveryHandler) GetDriverShift(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	driverID := strings.TrimSpace(c.Query("driver_id"))
	if driverID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "driver_id required"})
		return
	}

	// Verify driver belongs to business
	var driver users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, driverID).First(&driver).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "driver not found"})
		return
	}

	// Get active shift
	var shift logistics.DriverShift
	if err := database.DB.Where("driver_id = ? AND status = ?", driverID, logistics.ShiftStatusActive).First(&shift).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no active shift"})
		return
	}

	_ = database.DB.Preload("Vehicle").Preload("Zone").First(&shift, shift.ID)
	c.JSON(http.StatusOK, gin.H{"data": shift})
}

// ==================== TRACKING ENDPOINTS ====================

// UpdateDeliveryTracking updates delivery tracking (called by driver app)
func (h *UnifiedDeliveryHandler) UpdateDeliveryTracking(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req DeliveryTrackingUpdate
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify delivery belongs to business
	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, req.DeliveryID).First(&call).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	// Verify driver is assigned
	if call.DriverID == nil || *call.DriverID != req.DriverID {
		c.JSON(http.StatusForbidden, gin.H{"error": "driver not assigned to this delivery"})
		return
	}

	// Update delivery location
	call.DestLatitude = req.Latitude
	call.DestLongitude = req.Longitude

	if err := database.DB.Save(&call).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Broadcast location update
	BroadcastDeliveryLocation(req.DeliveryID, req.DriverID, req.Latitude, req.Longitude, req.Speed, req.Heading, req.Accuracy)

	// If status changed, broadcast event
	if req.Status != "" && req.Status != call.Status {
		oldStatus := call.Status
		call.Status = req.Status
		database.DB.Save(&call)
		PublishStatusChanged(database.DB, &call, oldStatus, req.Status)
	}

	c.JSON(http.StatusOK, gin.H{"message": "tracking updated"})
}

// GetDeliveryTracking gets tracking info for a delivery
func (h *UnifiedDeliveryHandler) GetDeliveryTracking(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var call delivery.DeliveryCall
	if err := database.DB.
		Preload("Driver").
		Where("business_id = ?", businessID).
		First(&call, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	// Get driver location if available
	var location map[string]interface{}
	if call.DriverID != nil {
		var driver users.DeliveryAgent
		if err := database.DB.Select("latitude, longitude, updated_at").First(&driver, *call.DriverID).Error; err == nil {
			location = map[string]interface{}{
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
		"pickup":           map[string]interface{}{"lat": call.PickupLatitude, "lng": call.PickupLongitude, "address": call.Address},
		"destination":      map[string]interface{}{"lat": call.DestLatitude, "lng": call.DestLongitude, "address": call.DestAddress},
		"current_location": location,
		"distance_km":      call.DistanceKm,
		"weight_kg":        call.WeightKg,
		"updated_at":       call.UpdatedAt,
	})
}

// ==================== PROOF OF DELIVERY ENDPOINTS ====================

// UploadProof uploads proof of delivery
func (h *UnifiedDeliveryHandler) UploadProof(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	deliveryID := strings.TrimSpace(c.Query("delivery_id"))
	if deliveryID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "delivery_id required"})
		return
	}

	// Verify delivery belongs to business
	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).First(&call, deliveryID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	var req ProofOfDeliveryRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Handle file upload for photos
	if req.URL == "" && (req.Type == "PICKUP_PHOTO" || req.Type == "DROPOFF_PHOTO" || req.Type == "DAMAGE_PHOTO" || req.Type == "PACKAGE_LABEL" || req.Type == "CUSTOMER_SELFIE" || req.Type == "ID_CARD") {
		if ct := c.GetHeader("Content-Type"); ct != "" && strings.Contains(ct, "multipart/form-data") {
			url, err := utils.UploadSingleImageFromForm(c, "file", "proofs")
			if err != nil {
				utils.UploadFailure(c, err)
				return
			}
			if url != "" {
				req.URL = url
			}
		}
		if req.URL == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "photo file required for this proof type"})
			return
		}
	}

	capturedBy := logistics.ProofCapturedByDriver
	if req.CapturedBy != "" {
		capturedBy = logistics.ProofCapturedBy(req.CapturedBy)
	}

	proof := logistics.DeliveryProof{
		DeliveryCallID: call.ID,
		Type:           logistics.ProofType(req.Type),
		URL:            req.URL,
		Latitude:       req.Latitude,
		Longitude:      req.Longitude,
		Accuracy:       req.Accuracy,
		CapturedAt:     time.Now().UTC(),
		CapturedBy:     capturedBy,
		Verified:       true,
		OTPCode:        req.OTPCode,
		BarcodeValue:   req.BarcodeValue,
		SignatureData:  req.SignatureData,
		SignerName:     req.SignerName,
		Notes:          req.Notes,
	}

	if err := database.DB.Create(&proof).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Publish event
	PublishProofUploaded(database.DB, &proof)

	c.JSON(http.StatusCreated, gin.H{"message": "proof uploaded", "data": proof})
}

// ==================== PRICING ENDPOINTS ====================

// CalculatePrice calculates delivery price with all rules
func (h *UnifiedDeliveryHandler) CalculatePrice(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req PricingCalculationRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	reqMap := map[string]interface{}{
		"base_price":            req.BasePrice,
		"weight_kg":             req.WeightKg,
		"distance_km":           req.DistanceKm,
		"order_value":           req.OrderValue,
		"zone_id":               req.ZoneID,
		"driver_id":             req.DriverID,
		"vehicle_id":            req.VehicleID,
		"customer_id":           req.CustomerID,
		"business_id":           businessID,
		"logistics_business_id": req.VehicleID, // Reuse for logistics business
	}

	result, err := h.IntegrationService.CalculateIntegratedPrice(reqMap)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// ==================== WEBHOOK ENDPOINTS ====================

// CreateWebhook creates a webhook subscription
func (h *UnifiedDeliveryHandler) CreateWebhook(c *gin.Context) {
	h.WebhookHandler.CreateWebhook(c)
}

// GetWebhooks returns all webhooks
func (h *UnifiedDeliveryHandler) GetWebhooks(c *gin.Context) {
	h.WebhookHandler.GetWebhooks(c)
}

// UpdateWebhook updates a webhook
func (h *UnifiedDeliveryHandler) UpdateWebhook(c *gin.Context) {
	h.WebhookHandler.UpdateWebhook(c)
}

// DeleteWebhook deletes a webhook
func (h *UnifiedDeliveryHandler) DeleteWebhook(c *gin.Context) {
	h.WebhookHandler.DeleteWebhook(c)
}

// TestWebhook tests a webhook
func (h *UnifiedDeliveryHandler) TestWebhook(c *gin.Context) {
	h.WebhookHandler.TestWebhook(c)
}

// ==================== EXPORT ENDPOINTS ====================

// ExportDeliveries exports deliveries
func (h *UnifiedDeliveryHandler) ExportDeliveries(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)
	var calls []delivery.DeliveryCall
	q := database.DB.Where("business_id = ?", businessID).Order("created_at DESC")
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if from := strings.TrimSpace(c.Query("from")); from != "" {
		if parsed, err := time.Parse(time.RFC3339, from); err == nil {
			q = q.Where("created_at >= ?", parsed)
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "from must be RFC3339"})
			return
		}
	}
	if to := strings.TrimSpace(c.Query("to")); to != "" {
		if parsed, err := time.Parse(time.RFC3339, to); err == nil {
			q = q.Where("created_at < ?", parsed)
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "to must be RFC3339"})
			return
		}
	}
	if err := q.Limit(10000).Find(&calls).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	_ = w.Write([]string{"id", "code", "order_id", "status", "pickup_address", "destination_address", "delivery_fee", "currency", "created_at"})
	for _, call := range calls {
		orderID := ""
		if call.OrderID != nil {
			orderID = strconv.FormatUint(uint64(*call.OrderID), 10)
		}
		_ = w.Write([]string{strconv.FormatUint(uint64(call.ID), 10), call.Code, orderID, call.Status, call.Address, call.DestAddress, fmt.Sprintf("%.2f", call.DeliveryFee), call.CurrencyCode, call.CreatedAt.UTC().Format(time.RFC3339)})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		utils.InternalError(c, err)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename=deliveries.csv")
	c.Data(http.StatusOK, "text/csv; charset=utf-8", out.Bytes())
}

// ==================== ANALYTICS ENDPOINTS ====================

// GetAnalyticsOverview returns analytics overview
func (h *UnifiedDeliveryHandler) GetAnalyticsOverview(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)
	from, to := time.Now().UTC().AddDate(0, 0, -30), time.Now().UTC()
	if raw := strings.TrimSpace(c.Query("from")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "from must be RFC3339"})
			return
		}
		from = parsed
	}
	if raw := strings.TrimSpace(c.Query("to")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "to must be RFC3339"})
			return
		}
		to = parsed
	}
	if !to.After(from) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "to must be after from"})
		return
	}
	var rows []struct {
		Status  string
		Count   int64
		Revenue float64
	}
	if err := database.DB.Model(&delivery.DeliveryCall{}).
		Select("status, COUNT(*) AS count, COALESCE(SUM(delivery_fee), 0) AS revenue").
		Where("business_id = ? AND created_at >= ? AND created_at < ?", businessID, from, to).
		Group("status").Scan(&rows).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	var total int64
	var fee float64
	byStatus := make(map[string]int64, len(rows))
	for _, row := range rows {
		byStatus[row.Status] = row.Count
		total += row.Count
		fee += row.Revenue
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"from": from, "to": to, "total_deliveries": total, "delivery_fee_total": fee, "by_status": byStatus}})
}

// ==================== REGISTER ROUTES ====================

// RegisterUnifiedRoutes registers all unified delivery routes
func RegisterUnifiedRoutes(vendor *gin.RouterGroup, handler *UnifiedDeliveryHandler) {
	// Delivery operations
	vendor.POST("/delivery", handler.CreateDelivery)
	vendor.GET("/delivery/:id", handler.GetDelivery)
	vendor.PUT("/delivery/:id", handler.UpdateDelivery)
	vendor.DELETE("/delivery/:id", handler.DeleteDelivery)

	// Driver management
	vendor.PUT("/driver/status", handler.UpdateDriverStatus)
	vendor.GET("/driver/shift", handler.GetDriverShift)

	// Tracking
	vendor.POST("/tracking", handler.UpdateDeliveryTracking)
	vendor.GET("/delivery/:id/tracking", handler.GetDeliveryTracking)

	// Proof of delivery
	vendor.POST("/delivery/:id/proof", handler.UploadProof)

	// Pricing
	vendor.POST("/pricing/calculate", handler.CalculatePrice)

	// Webhooks
	vendor.POST("/webhooks", handler.CreateWebhook)
	vendor.GET("/webhooks", handler.GetWebhooks)
	vendor.PUT("/webhooks/:id", handler.UpdateWebhook)
	vendor.DELETE("/webhooks/:id", handler.DeleteWebhook)

	// Export
	vendor.GET("/export/deliveries", handler.ExportDeliveries)

	// Analytics
	vendor.GET("/analytics/overview", handler.GetAnalyticsOverview)
}
