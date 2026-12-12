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
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================================================================
// Vendor Delivery Agent Control Panel
//
// All functions require Bearer authentication with role=business
// and are scoped to the authenticated business_id from the JWT token.
// ==================================================================

// ------------------------------------------------------------------
// 1. LIST DELIVERY AGENTS
// ------------------------------------------------------------------

// VendorDeliveryAgentList returns the delivery agents assigned to the
// authenticated business, with pagination, filtering, and search.
func VendorDeliveryAgentList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&users.DeliveryAgent{}).Where("business_id = ?", businessID)

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if raw := strings.TrimSpace(c.Query("is_available")); raw != "" {
		q = q.Where("is_available = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("vehicle_type")); raw != "" {
		q = q.Where("vehicle_type = ?", raw)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR phone_number ILIKE ? OR login ILIKE ?", like, like, like)
	}

	q = q.Order("created_at DESC")

	utils.RespondPaginated[users.DeliveryAgent](c, q, "name", "status", "rating", "created_at")
}

// ------------------------------------------------------------------
// 2. GET DELIVERY AGENT DETAIL
// ------------------------------------------------------------------

// VendorDeliveryAgentGet returns detailed info for one delivery agent
// belonging to the authenticated business.
func VendorDeliveryAgentGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	// Check if agent is currently assigned to an active delivery call
	var activeCall delivery.DeliveryCall
	assigned := false
	var callID *uint
	var callCode string
	if err := database.DB.Where("driver_id = ? AND status IN ?", agent.ID,
		[]string{delivery.DeliveryCallStatusActive, delivery.DeliveryCallStatusInTransit}).
		First(&activeCall).Error; err == nil {
		assigned = true
		callID = &activeCall.ID
		callCode = activeCall.Code
	}

	c.JSON(http.StatusOK, gin.H{"data": toAgentDetailResponse(&agent, assigned, callID, callCode)})
}

// ------------------------------------------------------------------
// 3. CREATE / ASSIGN DELIVERY AGENT TO BUSINESS
// ------------------------------------------------------------------

// VendorDeliveryAgentCreate creates a new delivery agent and links them
// to the authenticated business.
func VendorDeliveryAgentCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.DeliveryAgentCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Duplicate login check
	var existing users.DeliveryAgent
	if err := database.DB.Where("login = ?", req.Login).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "delivery agent with this login already exists"})
		return
	}

	// Duplicate phone check
	if err := database.DB.Where("phone_number = ?", req.PhoneNumber).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "delivery agent with this phone number already exists"})
		return
	}

	subType := strings.ToUpper(strings.TrimSpace(req.SubscriptionType))
	if subType == "" {
		subType = "COMMISSION"
	}
	if subType != "COMMISSION" && subType != "MONTHLY" && subType != "SALARY" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "subscription_type must be COMMISSION, MONTHLY, or SALARY"})
		return
	}

	commissionPercent := 0.0
	if req.CommissionPercent != nil {
		commissionPercent = *req.CommissionPercent
	}

	salaryAmount := 0.0
	if req.SalaryAmount != nil {
		salaryAmount = *req.SalaryAmount
	}
	salaryCurrency := strings.ToUpper(strings.TrimSpace(req.SalaryCurrency))
	if salaryCurrency == "" {
		salaryCurrency = "TMT"
	}

	agent := users.DeliveryAgent{
		Login:             req.Login,
		Password:          req.Password,
		Name:              req.Name,
		PhoneNumber:       req.PhoneNumber,
		Email:             req.Email,
		VehicleType:       req.VehicleType,
		VehicleNumber:     req.VehicleNumber,
		VehicleModel:      req.VehicleModel,
		VehicleColor:      req.VehicleColor,
		CityID:            req.CityID,
		CountryID:         req.CountryID,
		Status:            "active",
		IsAvailable:       true,
		BusinessID:        &businessID,
		CommissionPercent: commissionPercent,
		SubscriptionType:  subType,
		SalaryAmount:      salaryAmount,
		SalaryCurrency:    salaryCurrency,
	}

	if err := agent.BeforeCreate(nil); err != nil {
		utils.InternalError(c, err)
		return
	}

	if err := database.DB.Create(&agent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "delivery agent created", "data": toAgentListResponse(&agent, false, nil, "")})
}

// ------------------------------------------------------------------
// 4. UPDATE DELIVERY AGENT INFO
// ------------------------------------------------------------------

// VendorDeliveryAgentUpdate updates a delivery agent's information.
func VendorDeliveryAgentUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	var req vendors.DeliveryAgentUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.PhoneNumber != nil {
		updates["phone_number"] = *req.PhoneNumber
	}
	if req.Email != nil {
		updates["email"] = *req.Email
	}
	if req.VehicleType != nil {
		updates["vehicle_type"] = *req.VehicleType
	}
	if req.VehicleNumber != nil {
		updates["vehicle_number"] = *req.VehicleNumber
	}
	if req.VehicleModel != nil {
		updates["vehicle_model"] = *req.VehicleModel
	}
	if req.VehicleColor != nil {
		updates["vehicle_color"] = *req.VehicleColor
	}
	if req.CityID != nil {
		updates["city_id"] = req.CityID
	}
	if req.CountryID != nil {
		updates["country_id"] = req.CountryID
	}
	if req.CommissionPercent != nil {
		updates["commission_percent"] = *req.CommissionPercent
	}
	if req.SubscriptionType != nil {
		st := strings.ToUpper(strings.TrimSpace(*req.SubscriptionType))
		if st != "COMMISSION" && st != "MONTHLY" && st != "SALARY" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "subscription_type must be COMMISSION, MONTHLY, or SALARY"})
			return
		}
		updates["subscription_type"] = st
	}
	if req.SalaryAmount != nil {
		updates["salary_amount"] = *req.SalaryAmount
	}
	if req.SalaryCurrency != nil {
		updates["salary_currency"] = strings.ToUpper(strings.TrimSpace(*req.SalaryCurrency))
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&agent).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.Where("business_id = ?", businessID).First(&agent, agent.ID)
	assigned := isAgentAssigned(agent.ID)
	c.JSON(http.StatusOK, gin.H{"message": "delivery agent updated", "data": toAgentDetailResponse(&agent, assigned, nil, "")})
}

// ------------------------------------------------------------------
// 5. TOGGLE DELIVERY AGENT STATUS / AVAILABILITY
// ------------------------------------------------------------------

// VendorDeliveryAgentStatusUpdate toggles a delivery agent's availability
// (online/offline) or status (active/busy/suspended).
func VendorDeliveryAgentStatusUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	var req vendors.DeliveryAgentStatusUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.IsAvailable != nil {
		updates["is_available"] = *req.IsAvailable
	}
	if req.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*req.Status))
		if st != "active" && st != "offline" && st != "busy" && st != "suspended" && st != "inactive" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "status must be active, offline, busy, suspended, or inactive"})
			return
		}
		updates["status"] = st
		if st == "offline" || st == "suspended" || st == "inactive" {
			updates["is_available"] = false
		}
		if st == "active" {
			updates["is_available"] = true
		}
	}

	if len(updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one of is_available or status is required"})
		return
	}

	if err := database.DB.Model(&agent).Updates(updates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Where("business_id = ?", businessID).First(&agent, agent.ID)
	assigned := isAgentAssigned(agent.ID)
	c.JSON(http.StatusOK, gin.H{"message": "delivery agent status updated", "data": toAgentDetailResponse(&agent, assigned, nil, "")})
}

// ------------------------------------------------------------------
// 6. DELETE / REMOVE DELIVERY AGENT FROM BUSINESS
// ------------------------------------------------------------------

// VendorDeliveryAgentDelete removes a delivery agent from the business.
// Blocks deletion if the agent is currently assigned to an active call.
func VendorDeliveryAgentDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	if isAgentAssigned(agent.ID) {
		c.JSON(http.StatusConflict, gin.H{"error": "cannot remove delivery agent currently assigned to an active delivery call"})
		return
	}

	if err := database.DB.Delete(&agent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "delivery agent removed from business"})
}

// ------------------------------------------------------------------
// 7. UPDATE DELIVERY AGENT GPS LOCATION
// ------------------------------------------------------------------

// VendorDeliveryAgentLocationUpdate updates a delivery agent's current
// GPS coordinates (longitude/latitude).
func VendorDeliveryAgentLocationUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	var req vendors.DeliveryAgentLocationUpdate
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := database.DB.Model(&agent).Updates(map[string]any{
		"latitude":  req.Latitude,
		"longitude": req.Longitude,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":    "delivery agent location updated",
		"latitude":   req.Latitude,
		"longitude":  req.Longitude,
		"updated_at": time.Now().UTC().Format("2006-01-02T15:04:05Z"),
	})
}

// ------------------------------------------------------------------
// 8. ASSIGN DELIVERY AGENT TO DELIVERY CALL
// ------------------------------------------------------------------

// VendorDeliveryAgentAssign assigns a delivery agent to a delivery call
// (dispatches the call to the courier).
func VendorDeliveryAgentAssign(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.DeliveryAgentAssignRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify delivery call belongs to this business
	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, req.DeliveryCallID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery call not found"})
		return
	}

	// Verify delivery agent belongs to this business
	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, req.DriverID).
		First(&agent).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	// Check agent is available and active
	if !agent.IsAvailable || agent.Status != "active" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "delivery agent is not available or not active"})
		return
	}

	// Check call is not already assigned to another driver
	if call.DriverID != nil && *call.DriverID != 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "delivery call is already assigned to another driver"})
		return
	}

	// Check agent is not already on another active call
	if isAgentAssigned(req.DriverID) {
		c.JSON(http.StatusConflict, gin.H{"error": "delivery agent is already assigned to an active delivery call"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&call).Updates(map[string]any{
			"driver_id":   &req.DriverID,
			"status":      delivery.DeliveryCallStatusActive,
			"accepted_at": &now,
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&agent).Updates(map[string]any{
			"is_available": false,
			"status":       "busy",
		}).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":            "delivery agent assigned to delivery call",
		"delivery_call_id":   call.ID,
		"delivery_call_code": call.Code,
		"driver_id":          agent.ID,
		"driver_name":        agent.Name,
		"accepted_at":        now.Format("2006-01-02T15:04:05Z"),
	})
}

// ------------------------------------------------------------------
// 9. UNASSIGN DELIVERY AGENT FROM DELIVERY CALL
// ------------------------------------------------------------------

// VendorDeliveryAgentUnassign removes a delivery agent from their
// current delivery call assignment.
func VendorDeliveryAgentUnassign(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	// Find active call assigned to this agent
	var call delivery.DeliveryCall
	if err := database.DB.Where("driver_id = ? AND status IN ?", agent.ID,
		[]string{delivery.DeliveryCallStatusActive, delivery.DeliveryCallStatusInTransit}).
		First(&call).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent is not assigned to any active delivery call"})
		return
	}

	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&call).Updates(map[string]any{
			"driver_id": nil,
			"status":    delivery.DeliveryCallStatusAvailable,
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&agent).Updates(map[string]any{
			"is_available": true,
			"status":       "active",
		}).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":            "delivery agent unassigned from delivery call",
		"delivery_call_id":   call.ID,
		"delivery_call_code": call.Code,
		"driver_id":          agent.ID,
	})
}

// ------------------------------------------------------------------
// 10. DELIVERY AGENT PERFORMANCE STATS
// ------------------------------------------------------------------

// VendorDeliveryAgentStats returns performance statistics for a delivery agent.
func VendorDeliveryAgentStats(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	var stats vendors.DeliveryAgentStats

	database.DB.Model(&delivery.DeliveryCall{}).
		Where("driver_id = ?", agent.ID).
		Count(&stats.TotalDeliveries)

	database.DB.Model(&delivery.DeliveryCall{}).
		Where("driver_id = ? AND status = ?", agent.ID, delivery.DeliveryCallStatusCompleted).
		Count(&stats.CompletedDeliveries)

	database.DB.Model(&delivery.DeliveryCall{}).
		Where("driver_id = ? AND status = ?", agent.ID, delivery.DeliveryCallStatusFailed).
		Count(&stats.FailedDeliveries)

	database.DB.Model(&delivery.DeliveryCall{}).
		Where("driver_id = ? AND status = ?", agent.ID, delivery.DeliveryCallStatusCancelled).
		Count(&stats.CancelledDeliveries)

	database.DB.Model(&delivery.DeliveryCall{}).
		Where("driver_id = ? AND status = ?", agent.ID, delivery.DeliveryCallStatusCompleted).
		Select("COALESCE(SUM(agent_net_earnings), 0)").Scan(&stats.TotalEarnings)

	stats.AverageRating = agent.Rating

	c.JSON(http.StatusOK, gin.H{"data": stats})
}

// ------------------------------------------------------------------
// Helper functions
// ------------------------------------------------------------------

// isAgentAssigned checks whether a delivery agent is currently assigned
// to an active or in-transit delivery call.
func isAgentAssigned(agentID uint) bool {
	var count int64
	database.DB.Model(&delivery.DeliveryCall{}).
		Where("driver_id = ? AND status IN ?", agentID,
			[]string{delivery.DeliveryCallStatusActive, delivery.DeliveryCallStatusInTransit}).
		Count(&count)
	return count > 0
}

// toAgentListResponse converts a DeliveryAgent to a list response DTO.
func toAgentListResponse(a *users.DeliveryAgent, assigned bool, callID *uint, callCode string) vendors.DeliveryAgentListResponse {
	return vendors.DeliveryAgentListResponse{
		ID:                a.ID,
		Code:              a.Code,
		Login:             a.Login,
		Name:              a.Name,
		PhoneNumber:       a.PhoneNumber,
		Email:             a.Email,
		Avatar:            a.Avatar,
		VehicleType:       a.VehicleType,
		VehicleNumber:     a.VehicleNumber,
		VehicleModel:      a.VehicleModel,
		VehicleColor:      a.VehicleColor,
		Status:            a.Status,
		IsAvailable:       a.IsAvailable,
		Rating:            a.Rating,
		ReviewCount:       a.ReviewCount,
		Longitude:         a.Longitude,
		Latitude:          a.Latitude,
		CityID:            a.CityID,
		CountryID:         a.CountryID,
		CommissionPercent: a.CommissionPercent,
		SubscriptionType:  a.SubscriptionType,
		SalaryAmount:      a.SalaryAmount,
		IsAssigned:        assigned,
		CreatedAt:         a.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		UpdatedAt:         a.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

// toAgentDetailResponse converts a DeliveryAgent to a detail response DTO.
func toAgentDetailResponse(a *users.DeliveryAgent, assigned bool, callID *uint, callCode string) vendors.DeliveryAgentDetailResponse {
	return vendors.DeliveryAgentDetailResponse{
		ID:                  a.ID,
		Code:                a.Code,
		Login:               a.Login,
		Name:                a.Name,
		PhoneNumber:         a.PhoneNumber,
		Email:               a.Email,
		Avatar:              a.Avatar,
		IDCardImage:         a.IDCardImage,
		DrivingLicenseImage: a.DrivingLicenseImage,
		LicenseImage:        a.LicenseImage,
		VehicleImage:        a.VehicleImage,
		VehicleType:         a.VehicleType,
		VehicleNumber:       a.VehicleNumber,
		VehicleModel:        a.VehicleModel,
		VehicleColor:        a.VehicleColor,
		Status:              a.Status,
		IsAvailable:         a.IsAvailable,
		Rating:              a.Rating,
		ReviewCount:         a.ReviewCount,
		Longitude:           a.Longitude,
		Latitude:            a.Latitude,
		CityID:              a.CityID,
		CountryID:           a.CountryID,
		PushToken:           a.PushToken,
		CommissionPercent:   a.CommissionPercent,
		SubscriptionType:    a.SubscriptionType,
		SalaryAmount:        a.SalaryAmount,
		SalaryCurrency:      a.SalaryCurrency,
		IDCardExpiresAt:     optionalTime(a.IDCardExpiresAt),
		LicenseExpiresAt:    optionalTime(a.LicenseExpiresAt),
		LastChecklistAt:     optionalTime(a.LastChecklistAt),
		ChecklistPhoto:      a.ChecklistPhoto,
		IsAssigned:          assigned,
		CurrentCallID:       callID,
		CurrentCallCode:     callCode,
		CreatedAt:           a.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		UpdatedAt:           a.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

// optionalTime returns an RFC3339 UTC string or empty string for nil/zero time.
func optionalTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05Z")
}
