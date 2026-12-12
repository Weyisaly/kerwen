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
// Cafe Employee Management (Staff)
// ---------------------------------------------------------------

// CafeEmployeeList returns the authenticated cafe's employees.
func CafeEmployeeList(c *gin.Context) {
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

// CafeEmployeeCreate creates a new employee for the cafe's business.
func CafeEmployeeCreate(c *gin.Context) {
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

// CafeEmployeeGet returns a single employee owned by the cafe's business.
func CafeEmployeeGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var e users.BusinessEmployee
	if err := database.DB.Where("business_id = ?", businessID).
		First(&e, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "employee not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": e})
}

// CafeEmployeeUpdate updates an employee owned by the cafe's business.
func CafeEmployeeUpdate(c *gin.Context) {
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

// CafeEmployeeDelete removes an employee owned by the cafe's business.
func CafeEmployeeDelete(c *gin.Context) {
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

// CafeEmployeeToggle toggles is_active for an employee.
func CafeEmployeeToggle(c *gin.Context) {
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

// CafeEmployeeShiftStart starts a shift for an employee.
func CafeEmployeeShiftStart(c *gin.Context) {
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

// CafeEmployeeShiftEnd ends a shift for an employee.
func CafeEmployeeShiftEnd(c *gin.Context) {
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
