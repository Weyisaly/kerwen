package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== SCHEDULED DELIVERY ====================

// GetAvailableDeliverySlots returns available delivery slots for a business/date range.
func GetAvailableDeliverySlots(c *gin.Context) {
	businessIDStr := strings.TrimSpace(c.Query("business_id"))
	businessID, err := strconv.ParseUint(businessIDStr, 10, 64)
	if err != nil || businessID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "business_id is required"})
		return
	}

	branchIDStr := c.Query("branch_id")
	var branchID *uint
	if branchIDStr != "" {
		if id, err := strconv.ParseUint(branchIDStr, 10, 64); err == nil {
			b := uint(id)
			branchID = &b
		}
	}

	startDateStr := c.DefaultQuery("start_date", time.Now().UTC().Format("2006-01-02"))
	endDateStr := c.DefaultQuery("end_date", time.Now().UTC().AddDate(0, 0, 14).Format("2006-01-02"))

	startDate, err := time.Parse("2006-01-02", startDateStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid start_date format (YYYY-MM-DD)"})
		return
	}

	endDate, err := time.Parse("2006-01-02", endDateStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid end_date format (YYYY-MM-DD)"})
		return
	}

	if endDate.Before(startDate) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "end_date must be after start_date"})
		return
	}

	if endDate.Sub(startDate) > 30*24*time.Hour {
		c.JSON(http.StatusBadRequest, gin.H{"error": "max date range is 30 days"})
		return
	}

	deliveryService := orders.NewScheduledDeliveryService(database.DB)
	slots, err := deliveryService.GetAvailableSlots(uint(businessID), branchID, startDate, endDate)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": slots})
}

// GetDeliveryTimeSlots returns all delivery time slots for a business (for admin/management).
func GetDeliveryTimeSlots(c *gin.Context) {
	businessIDStr := strings.TrimSpace(c.Query("business_id"))
	businessID, err := strconv.ParseUint(businessIDStr, 10, 64)
	if err != nil || businessID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "business_id is required"})
		return
	}

	branchIDStr := c.Query("branch_id")
	var branchID *uint
	if branchIDStr != "" {
		if id, err := strconv.ParseUint(branchIDStr, 10, 64); err == nil {
			b := uint(id)
			branchID = &b
		}
	}

	activeOnly := c.Query("active_only") != "false"

	deliveryService := orders.NewScheduledDeliveryService(database.DB)
	slots, err := deliveryService.GetTimeSlots(uint(businessID), branchID, activeOnly)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(slots))
	for _, s := range slots {
		items = append(items, timeSlotToResponse(s))
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

// CreateScheduledDelivery creates a scheduled delivery for an order.
func CreateScheduledDelivery(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		OrderID              uint   `json:"order_id" binding:"required"`
		TimeSlotID           uint   `json:"time_slot_id" binding:"required"`
		DeliveryDate         string `json:"delivery_date" binding:"required"` // YYYY-MM-DD
		DeliveryAddressID    *uint  `json:"delivery_address_id"`
		DeliveryInstructions string `json:"delivery_instructions"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify order belongs to customer
	var order orders.Order
	if err := database.DB.Where("id = ? AND customer_id = ?", req.OrderID, customerID).First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Check if order already has scheduled delivery
	var existing orders.ScheduledDelivery
	err := database.DB.Where("order_id = ?", req.OrderID).First(&existing).Error
	if err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "order already has scheduled delivery"})
		return
	}

	// Parse delivery date
	deliveryDate, err := time.Parse("2006-01-02", req.DeliveryDate)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid delivery_date format (YYYY-MM-DD)"})
		return
	}

	delivery := &orders.ScheduledDelivery{
		OrderID:              req.OrderID,
		BusinessID:           order.BusinessID,
		BranchID:             order.BranchID,
		TimeSlotID:           req.TimeSlotID,
		DeliveryDate:         deliveryDate,
		DeliveryAddressID:    req.DeliveryAddressID,
		DeliveryInstructions: req.DeliveryInstructions,
		DeliveryType:         order.OrderType,
		Status:               orders.ScheduledDeliveryStatusPending,
	}

	deliveryService := orders.NewScheduledDeliveryService(database.DB)
	if err := deliveryService.CreateScheduledDelivery(delivery); err != nil {
		if errors.Is(err, gorm.ErrInvalidData) {
			c.JSON(http.StatusConflict, gin.H{"error": "time slot not available or full"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Reload with relations
	database.DB.Preload("TimeSlot").Preload("DeliveryAddress").Preload("Business").First(delivery, delivery.ID)

	c.JSON(http.StatusCreated, gin.H{"data": scheduledDeliveryToResponse(delivery)})
}

// GetScheduledDelivery returns a scheduled delivery for an order.
func GetScheduledDelivery(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid scheduled delivery id"})
		return
	}

	// Check if customer owns the order
	var delivery orders.ScheduledDelivery
	err = database.DB.Where("id = ?", id).
		Joins("JOIN orders ON orders.id = scheduled_deliveries.order_id").
		Where("orders.customer_id = ?", customerID).
		Preload("TimeSlot").
		Preload("DeliveryAddress").
		Preload("Business").
		Preload("DeliveryAgent").
		First(&delivery).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "scheduled delivery not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": scheduledDeliveryToResponse(&delivery)})
}

// GetCustomerScheduledDeliveries returns all scheduled deliveries for the customer.
func GetCustomerScheduledDeliveries(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	statusStr := c.Query("status")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	var status *orders.ScheduledDeliveryStatus
	if statusStr != "" {
		s := orders.ScheduledDeliveryStatus(strings.ToUpper(statusStr))
		status = &s
	}

	deliveryService := orders.NewScheduledDeliveryService(database.DB)
	deliveries, total, err := deliveryService.GetCustomerScheduledDeliveries(customerID, status, page, limit)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(deliveries))
	for _, d := range deliveries {
		items = append(items, scheduledDeliveryToResponse(&d))
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// RescheduleDelivery reschedules a delivery to a new slot/date.
func RescheduleDelivery(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid scheduled delivery id"})
		return
	}

	var req struct {
		TimeSlotID   uint   `json:"time_slot_id" binding:"required"`
		DeliveryDate string `json:"delivery_date" binding:"required"` // YYYY-MM-DD
		Reason       string `json:"reason"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify ownership
	var delivery orders.ScheduledDelivery
	err = database.DB.Where("id = ?", id).
		Joins("JOIN orders ON orders.id = scheduled_deliveries.order_id").
		Where("orders.customer_id = ?", customerID).
		First(&delivery).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "scheduled delivery not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	deliveryDate, err := time.Parse("2006-01-02", req.DeliveryDate)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid delivery_date format (YYYY-MM-DD)"})
		return
	}

	deliveryService := orders.NewScheduledDeliveryService(database.DB)
	if err := deliveryService.RescheduleDelivery(uint(id), req.TimeSlotID, deliveryDate, req.Reason); err != nil {
		if errors.Is(err, gorm.ErrInvalidData) {
			c.JSON(http.StatusConflict, gin.H{"error": "cannot reschedule: invalid status or slot full"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Reload
	database.DB.Preload("TimeSlot").Preload("DeliveryAddress").Preload("Business").First(&delivery, delivery.ID)

	c.JSON(http.StatusOK, gin.H{"data": scheduledDeliveryToResponse(&delivery)})
}

// CancelScheduledDelivery cancels a scheduled delivery.
func CancelScheduledDelivery(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid scheduled delivery id"})
		return
	}

	var req struct {
		Reason string `json:"reason"`
	}
	utils.BindAny(c, &req)

	// Verify ownership
	var delivery orders.ScheduledDelivery
	err = database.DB.Where("id = ?", id).
		Joins("JOIN orders ON orders.id = scheduled_deliveries.order_id").
		Where("orders.customer_id = ?", customerID).
		First(&delivery).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "scheduled delivery not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	deliveryService := orders.NewScheduledDeliveryService(database.DB)
	if err := deliveryService.CancelDelivery(uint(id), req.Reason); err != nil {
		if errors.Is(err, gorm.ErrInvalidData) {
			c.JSON(http.StatusConflict, gin.H{"error": "cannot cancel in current status"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}
}

// ==================== RESPONSE HELPERS ====================

func scheduledDeliveryToResponse(d *orders.ScheduledDelivery) gin.H {
	timeSlot := gin.H{}
	if d.TimeSlot != nil {
		timeSlot = timeSlotToResponse(*d.TimeSlot)
	}

	deliveryAddress := gin.H{}
	if d.DeliveryAddress != nil {
		deliveryAddress = gin.H{
			"id":                d.DeliveryAddress.ID,
			"title":             d.DeliveryAddress.Title,
			"address_line":      d.DeliveryAddress.AddressLine,
			"formatted_address": d.DeliveryAddress.AddressLine,
		}
	}

	business := gin.H{}
	if d.Business != nil {
		business = gin.H{
			"id":   d.Business.ID,
			"name": d.Business.Name,
		}
	}

	deliveryAgent := gin.H{}
	if d.DeliveryAgent != nil {
		deliveryAgent = gin.H{
			"id":    d.DeliveryAgent.ID,
			"name":  d.DeliveryAgent.Name,
			"phone": d.DeliveryAgent.PhoneNumber,
		}
	}

	var windowStart, windowEnd, deliveryDate, confirmedAt, preparedAt, pickedUpAt, deliveredAt, cancelledAt, rescheduledAt *string
	if !d.WindowStart.IsZero() {
		t := d.WindowStart.Format(time.RFC3339)
		windowStart = &t
	}
	if !d.WindowEnd.IsZero() {
		t := d.WindowEnd.Format(time.RFC3339)
		windowEnd = &t
	}
	if !d.DeliveryDate.IsZero() {
		t := d.DeliveryDate.Format("2006-01-02")
		deliveryDate = &t
	}
	if d.ConfirmedAt != nil {
		t := d.ConfirmedAt.Format(time.RFC3339)
		confirmedAt = &t
	}
	if d.PreparedAt != nil {
		t := d.PreparedAt.Format(time.RFC3339)
		preparedAt = &t
	}
	if d.PickedUpAt != nil {
		t := d.PickedUpAt.Format(time.RFC3339)
		pickedUpAt = &t
	}
	if d.DeliveredAt != nil {
		t := d.DeliveredAt.Format(time.RFC3339)
		deliveredAt = &t
	}
	if d.CancelledAt != nil {
		t := d.CancelledAt.Format(time.RFC3339)
		cancelledAt = &t
	}
	if d.RescheduledAt != nil {
		t := d.RescheduledAt.Format(time.RFC3339)
		rescheduledAt = &t
	}

	return gin.H{
		"id":                    d.ID,
		"order_id":              d.OrderID,
		"business":              business,
		"time_slot":             timeSlot,
		"delivery_date":         deliveryDate,
		"window_start":          windowStart,
		"window_end":            windowEnd,
		"status":                string(d.Status),
		"delivery_address":      deliveryAddress,
		"delivery_instructions": d.DeliveryInstructions,
		"delivery_type":         string(d.DeliveryType),
		"delivery_agent":        deliveryAgent,
		"confirmed_at":          confirmedAt,
		"prepared_at":           preparedAt,
		"picked_up_at":          pickedUpAt,
		"delivered_at":          deliveredAt,
		"cancelled_at":          cancelledAt,
		"rescheduled_at":        rescheduledAt,
		"reschedule_reason":     d.RescheduleReason,
		"customer_notified":     d.CustomerNotified,
		"reminder_sent":         d.ReminderSent,
		"created_at":            d.CreatedAt,
		"updated_at":            d.UpdatedAt,
	}
}

func timeSlotToResponse(s orders.DeliveryTimeSlot) gin.H {
	orderTypes := s.OrderTypes
	if orderTypes == nil {
		orderTypes = []string{}
	}

	return gin.H{
		"id":                    s.ID,
		"business_id":           s.BusinessID,
		"branch_id":             s.BranchID,
		"name":                  s.Name,
		"description":           s.Description,
		"start_time":            s.StartTime,
		"end_time":              s.EndTime,
		"days_of_week":          s.DaysOfWeek,
		"max_orders_per_slot":   s.MaxOrdersPerSlot,
		"current_orders":        s.CurrentOrders,
		"delivery_fee":          s.DeliveryFee,
		"min_order_amount":      s.MinOrderAmount,
		"free_delivery_from":    s.FreeDeliveryFrom,
		"order_types":           orderTypes,
		"min_lead_time_minutes": s.MinLeadTimeMinutes,
		"max_advance_days":      s.MaxAdvanceDays,
		"is_active":             s.IsActive,
		"is_default":            s.IsDefault,
		"sort_order":            s.SortOrder,
		"created_at":            s.CreatedAt,
		"updated_at":            s.UpdatedAt,
	}
}
