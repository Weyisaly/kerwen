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
// Vendor Employee Management (Staff beyond roles)
// ---------------------------------------------------------------

// VendorEmployeeList returns the authenticated vendor's employees.
func VendorEmployeeList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&users.BusinessEmployee{}).Where("business_id = ?", businessID)

	branchID := GetUintQuery(c, "branch_id")
	if branchID > 0 {
		q = q.Where("branch_id = ?", branchID)
	}
	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_active = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("is_on_shift")); raw != "" {
		q = q.Where("is_on_shift = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("role")); raw != "" {
		q = q.Where("role = ?", users.EmployeeRole(raw))
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("first_name ILIKE ? OR last_name ILIKE ? OR phone ILIKE ? OR login ILIKE ?", like, like, like, like)
	}

	utils.RespondPaginated[users.BusinessEmployee](c, q, "first_name", "role", "phone", "created_at")
}

// VendorEmployeeCreate creates a new employee for the vendor's business.
func VendorEmployeeCreate(c *gin.Context) {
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

// VendorEmployeeGet returns a single employee owned by the vendor's business.
func VendorEmployeeGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var e users.BusinessEmployee
	if err := database.DB.Where("business_id = ?", businessID).
		First(&e, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "employee not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": e})
}

// VendorEmployeeUpdate updates an employee owned by the vendor's business.
func VendorEmployeeUpdate(c *gin.Context) {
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

// VendorEmployeeDelete removes an employee owned by the vendor's business.
func VendorEmployeeDelete(c *gin.Context) {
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

// VendorEmployeeToggle toggles is_active for an employee.
func VendorEmployeeToggle(c *gin.Context) {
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

// VendorEmployeeShiftStart starts a shift for an employee.
func VendorEmployeeShiftStart(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var e users.BusinessEmployee
	if err := database.DB.Where("business_id = ?", businessID).
		First(&e, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "employee not found"})
		return
	}

	if e.IsOnShift {
		c.JSON(http.StatusConflict, gin.H{"error": "employee is already on shift"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&e).Updates(map[string]any{
		"is_on_shift":      true,
		"last_shift_start": &now,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "shift started", "is_on_shift": true, "last_shift_start": now})
}

// VendorEmployeeShiftEnd ends a shift for an employee.
func VendorEmployeeShiftEnd(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var e users.BusinessEmployee
	if err := database.DB.Where("business_id = ?", businessID).
		First(&e, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "employee not found"})
		return
	}

	if !e.IsOnShift {
		c.JSON(http.StatusConflict, gin.H{"error": "employee is not on shift"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&e).Updates(map[string]any{
		"is_on_shift":    false,
		"last_shift_end": &now,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "shift ended", "is_on_shift": false, "last_shift_end": now})
}

// GetUintQuery extracts a uint query parameter, returning 0 if absent or invalid.
func GetUintQuery(c *gin.Context, param string) uint {
	if raw := strings.TrimSpace(c.Query(param)); raw != "" {
		if v, err := parseUint(raw); err == nil {
			return v
		}
	}
	return 0
}

func parseUint(s string) (uint, error) {
	var n uint
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return 0, nil
		}
		n = n*10 + uint(ch-'0')
	}
	return n, nil
}
