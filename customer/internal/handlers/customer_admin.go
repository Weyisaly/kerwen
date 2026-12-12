package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/analytics"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== ADMIN EXPERIMENT MANAGEMENT ====================

// AdminCreateSegment creates a new customer segment (admin only).
func AdminCreateSegment(c *gin.Context) {
	var req analytics.CustomerSegment
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	segmentService := analytics.NewSegmentService(database.DB)
	if err := segmentService.CreateSegment(&req); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": segmentToResponse(req)})
}

// AdminUpdateSegment updates a customer segment (admin only).
func AdminUpdateSegment(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid segment id"})
		return
	}

	var req analytics.CustomerSegment
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	segmentService := analytics.NewSegmentService(database.DB)
	segment, err := segmentService.GetSegment(uint(id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "segment not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Update fields
	segment.Name = req.Name
	segment.Description = req.Description
	segment.Rules = req.Rules
	segment.IsActive = req.IsActive

	if err := database.DB.Save(segment).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": segmentToResponse(*segment)})
}

// AdminDeleteSegment deletes a customer segment (admin only).
func AdminDeleteSegment(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid segment id"})
		return
	}

	if err := database.DB.Delete(&analytics.CustomerSegment{}, id).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "segment deleted"})
}

// AdminCreateReport creates a new report (admin only).
func AdminCreateReport(c *gin.Context) {
	var req analytics.Report
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	reportService := analytics.NewReportService(database.DB)
	if err := reportService.CreateReport(&req); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": reportToResponse(req)})
}

// AdminListReports lists all reports (admin only).
func AdminListReports(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	status := c.Query("status")

	reportService := analytics.NewReportService(database.DB)
	reports, total, err := reportService.ListReports(page, limit, status)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(reports))
	for _, r := range reports {
		items = append(items, reportToResponse(r))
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

// AdminGetReport returns a specific report (admin only).
func AdminGetReport(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid report id"})
		return
	}

	reportService := analytics.NewReportService(database.DB)
	report, err := reportService.GetReport(uint(id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "report not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": reportToResponse(*report)})
}

// AdminRunReport manually triggers a report generation (admin only).
func AdminRunReport(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid report id"})
		return
	}

	reportService := analytics.NewReportService(database.DB)
	if err := reportService.RunReport(uint(id)); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "report generation started"})
}

// ==================== ADMIN DELIVERY TIME SLOT MANAGEMENT ====================

// AdminCreateTimeSlot creates a new delivery time slot (admin only).
func AdminCreateTimeSlot(c *gin.Context) {
	var req orders.DeliveryTimeSlot
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.BusinessID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "business_id is required"})
		return
	}

	if req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	if req.StartTime == "" || req.EndTime == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "start_time and end_time are required"})
		return
	}

	deliveryService := orders.NewScheduledDeliveryService(database.DB)
	if err := deliveryService.CreateTimeSlot(&req); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": timeSlotToResponse(req)})
}

// AdminUpdateTimeSlot updates a delivery time slot (admin only).
func AdminUpdateTimeSlot(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid time slot id"})
		return
	}

	var req orders.DeliveryTimeSlot
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.Name != "" {
		updates["name"] = req.Name
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	if req.StartTime != "" {
		updates["start_time"] = req.StartTime
	}
	if req.EndTime != "" {
		updates["end_time"] = req.EndTime
	}
	if len(req.DaysOfWeek) > 0 {
		updates["days_of_week"] = req.DaysOfWeek
	}
	if req.MaxOrdersPerSlot > 0 {
		updates["max_orders_per_slot"] = req.MaxOrdersPerSlot
	}
	if req.DeliveryFee >= 0 {
		updates["delivery_fee"] = req.DeliveryFee
	}
	if req.MinOrderAmount >= 0 {
		updates["min_order_amount"] = req.MinOrderAmount
	}
	if req.FreeDeliveryFrom >= 0 {
		updates["free_delivery_from"] = req.FreeDeliveryFrom
	}
	if len(req.OrderTypes) > 0 {
		updates["order_types"] = req.OrderTypes
	}
	if req.MinLeadTimeMinutes >= 0 {
		updates["min_lead_time_minutes"] = req.MinLeadTimeMinutes
	}
	if req.MaxAdvanceDays >= 0 {
		updates["max_advance_days"] = req.MaxAdvanceDays
	}
	if req.IsActive {
		updates["is_active"] = req.IsActive
	}
	if req.IsDefault {
		updates["is_default"] = req.IsDefault
	}
	if req.SortOrder >= 0 {
		updates["sort_order"] = req.SortOrder
	}
	if req.Metadata.Data() != nil {
		updates["metadata"] = req.Metadata
	}

	deliveryService := orders.NewScheduledDeliveryService(database.DB)
	if err := deliveryService.UpdateTimeSlot(uint(id), updates); err != nil {
		utils.InternalError(c, err)
		return
	}

	var slot orders.DeliveryTimeSlot
	database.DB.First(&slot, id)
	c.JSON(http.StatusOK, gin.H{"data": timeSlotToResponse(slot)})
}

// AdminDeleteTimeSlot deletes a delivery time slot (admin only).
func AdminDeleteTimeSlot(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid time slot id"})
		return
	}

	deliveryService := orders.NewScheduledDeliveryService(database.DB)
	if err := deliveryService.DeleteTimeSlot(uint(id)); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "time slot deleted"})
}
