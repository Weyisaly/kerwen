package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Employee Management (Staff)
// ---------------------------------------------------------------

// PharmacyEmployeeList returns the authenticated pharmacy's employees.
func PharmacyEmployeeList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&users.BusinessEmployee{}).Where("business_id = ?", businessID)

	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_active = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("branch_id")); raw != "" {
		q = q.Where("branch_id = ?", raw)
	}
	if raw := strings.TrimSpace(c.Query("role")); raw != "" {
		q = q.Where("role = ?", raw)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("first_name ILIKE ? OR last_name ILIKE ? OR email ILIKE ? OR phone ILIKE ?", like, like, like, like)
	}

	utils.RespondPaginated[users.BusinessEmployee](c, q, "first_name", "role", "created_at")
}

// PharmacyEmployeeCreate creates a new employee for the pharmacy's business.
func PharmacyEmployeeCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var e users.BusinessEmployee
	if err := utils.BindAny(c, &e); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	e.BusinessID = businessID

	if err := database.DB.Create(&e).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "employee created", "data": e})
}

// PharmacyEmployeeGet returns a single employee owned by the pharmacy's business.
func PharmacyEmployeeGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var e users.BusinessEmployee
	if err := database.DB.Where("business_id = ?", businessID).
		First(&e, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "employee not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": e})
}

// PharmacyEmployeeUpdate updates an employee owned by the pharmacy's business.
func PharmacyEmployeeUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var e users.BusinessEmployee
	if err := database.DB.Where("business_id = ?", businessID).
		First(&e, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "employee not found"})
		return
	}

	if err := utils.BindAny(c, &e); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	e.BusinessID = businessID // enforce ownership

	if err := database.DB.Save(&e).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "employee updated", "data": e})
}

// PharmacyEmployeeDelete removes an employee owned by the pharmacy's business.
func PharmacyEmployeeDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var e users.BusinessEmployee
	if err := database.DB.Where("business_id = ?", businessID).
		First(&e, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "employee not found"})
		return
	}

	if err := database.DB.Delete(&e).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "employee deleted"})
}

// PharmacyEmployeeToggle toggles is_active for an employee.
func PharmacyEmployeeToggle(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var e users.BusinessEmployee
	if err := database.DB.Where("business_id = ?", businessID).
		First(&e, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "employee not found"})
		return
	}

	type toggleReq struct {
		IsActive *bool `json:"is_active,omitempty" form:"is_active"`
	}
	var req toggleReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.IsActive == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "is_active is required"})
		return
	}

	if err := database.DB.Model(&e).Update("is_active", *req.IsActive).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "employee status updated", "is_active": e.IsActive})
}

// PharmacyEmployeeShiftStart starts a shift for an employee.
func PharmacyEmployeeShiftStart(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var e users.BusinessEmployee
	if err := database.DB.Where("business_id = ?", businessID).
		First(&e, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "employee not found"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&e).Updates(map[string]any{
		"shift_started_at": &now,
		"is_on_shift":      true,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "shift started", "shift_started_at": now})
}

// PharmacyEmployeeShiftEnd ends a shift for an employee.
func PharmacyEmployeeShiftEnd(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var e users.BusinessEmployee
	if err := database.DB.Where("business_id = ?", businessID).
		First(&e, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "employee not found"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&e).Updates(map[string]any{
		"shift_ended_at": &now,
		"is_on_shift":    false,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "shift ended", "shift_ended_at": now})
}
