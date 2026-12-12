package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Delivery Agent Management
// ---------------------------------------------------------------

// PharmacyDeliveryAgentList returns the pharmacy's delivery agents.
func PharmacyDeliveryAgentList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&users.DeliveryAgent{}).Where("business_id = ?", businessID)

	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_active = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("status")); raw != "" {
		q = q.Where("status = ?", raw)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR phone_number ILIKE ?", like, like)
	}

	utils.RespondPaginated[users.DeliveryAgent](c, q, "name", "status", "created_at")
}

// PharmacyDeliveryAgentCreate creates a new delivery agent for the pharmacy.
func PharmacyDeliveryAgentCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorDeliveryAgentCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	agent := users.DeliveryAgent{
		BusinessID:    &businessID,
		Login:         req.Phone,  // Use phone as login for now
		Password:      "changeme", // Default password
		Name:          req.FirstName + " " + req.LastName,
		PhoneNumber:   req.Phone,
		Email:         req.Email,
		VehicleType:   req.VehicleType,
		VehicleNumber: req.VehiclePlate,
		Status:        "available",
	}

	if err := database.DB.Create(&agent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "delivery agent created", "data": agent})
}

// PharmacyDeliveryAgentGet returns a single delivery agent.
func PharmacyDeliveryAgentGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.
		Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": agent})
}

// PharmacyDeliveryAgentUpdate updates a delivery agent.
func PharmacyDeliveryAgentUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	var req vendors.VendorDeliveryAgentUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.FirstName != nil || req.LastName != nil {
		name := agent.Name
		if req.FirstName != nil {
			name = *req.FirstName + " " + name
		}
		if req.LastName != nil {
			name = name + " " + *req.LastName
		}
		updates["name"] = strings.TrimSpace(name)
	}
	if req.Phone != nil {
		updates["phone_number"] = *req.Phone
	}
	if req.Email != nil {
		updates["email"] = *req.Email
	}
	if req.VehicleType != nil {
		updates["vehicle_type"] = *req.VehicleType
	}
	if req.VehiclePlate != nil {
		updates["vehicle_number"] = *req.VehiclePlate
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&agent).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.First(&agent, agent.ID)
	c.JSON(http.StatusOK, gin.H{"message": "delivery agent updated", "data": agent})
}

// PharmacyDeliveryAgentStatusUpdate updates a delivery agent's status.
func PharmacyDeliveryAgentStatusUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorDeliveryAgentStatusUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	agent.Status = req.Status
	if req.LocationLat != nil {
		agent.Latitude = *req.LocationLat
	}
	if req.LocationLng != nil {
		agent.Longitude = *req.LocationLng
	}

	if err := database.DB.Save(&agent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "delivery agent status updated", "data": agent})
}

// PharmacyDeliveryAgentDelete removes a delivery agent.
func PharmacyDeliveryAgentDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	if err := database.DB.Delete(&agent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "delivery agent deleted"})
}

// PharmacyDeliveryAgentLocationUpdate updates a delivery agent's location.
func PharmacyDeliveryAgentLocationUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorDeliveryAgentLocationUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	agent.Latitude = req.Latitude
	agent.Longitude = req.Longitude
	if req.Heading != 0 {
		// No Heading field in model
	}
	if req.Speed != 0 {
		// No Speed field in model
	}

	if err := database.DB.Save(&agent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "location updated", "latitude": agent.Latitude, "longitude": agent.Longitude})
}

// PharmacyDeliveryAgentAssign assigns a delivery agent to an order.
func PharmacyDeliveryAgentAssign(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorDeliveryAgentAssignRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify agent belongs to this business
	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, req.DeliveryAgentID).
		First(&agent).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	// Verify order belongs to this business
	var order orders.Order
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, req.OrderID).
		First(&order).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	// Assign agent to order
	order.DeliveryAgentID = &agent.ID
	if err := database.DB.Save(&order).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Update agent status
	agent.Status = "assigned"
	if err := database.DB.Save(&agent).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "delivery agent assigned", "order_id": order.ID, "agent_id": agent.ID})
}

// PharmacyDeliveryAgentUnassign unassigns a delivery agent from an order.
func PharmacyDeliveryAgentUnassign(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Verify order belongs to this business
	var order orders.Order
	if err := database.DB.Where("business_id = ?", businessID).
		First(&order, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	if order.DeliveryAgentID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "order has no assigned delivery agent"})
		return
	}

	// Unassign agent
	agentID := *order.DeliveryAgentID
	order.DeliveryAgentID = nil
	if err := database.DB.Save(&order).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Update agent status
	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ? AND id = ?", businessID, agentID).
		First(&agent).Error; err == nil {
		agent.Status = "available"
		database.DB.Save(&agent)
	}

	c.JSON(http.StatusOK, gin.H{"message": "delivery agent unassigned"})
}

// PharmacyDeliveryAgentStats returns statistics for a delivery agent.
func PharmacyDeliveryAgentStats(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var agent users.DeliveryAgent
	if err := database.DB.Where("business_id = ?", businessID).
		First(&agent, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	var stats vendors.VendorDeliveryAgentStats

	// Total deliveries assigned
	database.DB.Model(&orders.Order{}).
		Where("business_id = ? AND delivery_agent_id = ?", businessID, agent.ID).
		Count(&stats.TotalDeliveries)

	// Completed deliveries
	database.DB.Model(&orders.Order{}).
		Where("business_id = ? AND delivery_agent_id = ? AND status = ?", businessID, agent.ID, orders.StatusCompleted).
		Count(&stats.CompletedDeliveries)

	// Cancelled deliveries
	database.DB.Model(&orders.Order{}).
		Where("business_id = ? AND delivery_agent_id = ? AND status = ?", businessID, agent.ID, orders.StatusCancelled).
		Count(&stats.CancelledDeliveries)

	// Avg delivery time (simplified - would need more detailed tracking in production)
	stats.AvgDeliveryTime = 30 // minutes

	// Total earnings (from delivery fees + tips)
	database.DB.Model(&orders.Order{}).
		Where("business_id = ? AND delivery_agent_id = ? AND status = ?", businessID, agent.ID, orders.StatusCompleted).
		Select("COALESCE(SUM(delivery_fee + doorstep_fee), 0)").Scan(&stats.TotalEarnings)

	// Rating (would come from customer ratings in production)
	stats.Rating = 4.5

	c.JSON(http.StatusOK, gin.H{"data": stats})
}
