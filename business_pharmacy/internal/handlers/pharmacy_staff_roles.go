package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
)

// ---------------------------------------------------------------
// Pharmacy Staff Roles Management
// ---------------------------------------------------------------

// PharmacyStaffRoleList returns the pharmacy's custom staff roles.
func PharmacyStaffRoleList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&vendors.VendorStaffRole{}).Where("business_id = ?", businessID)

	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_active = ?", raw == "true" || raw == "1")
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR description ILIKE ?", like, like)
	}

	q = q.Order("is_default DESC, name ASC")

	utils.RespondPaginated[vendors.VendorStaffRole](c, q, "name", "is_active", "created_at")
}

// PharmacyStaffRoleCreate creates a new staff role for the pharmacy.
func PharmacyStaffRoleCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorStaffRoleCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	role := vendors.VendorStaffRole{
		BusinessID:  businessID,
		Name:        req.Name,
		Description: req.Description,
		Permissions: datatypes.NewJSONType(req.Permissions),
		IsActive:    true,
		IsDefault:   false,
	}
	if req.IsActive != nil {
		role.IsActive = *req.IsActive
	}

	if err := database.DB.Create(&role).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "staff role created", "data": role})
}

// PharmacyStaffRoleGet returns a single staff role.
func PharmacyStaffRoleGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var role vendors.VendorStaffRole
	if err := database.DB.Where("business_id = ?", businessID).
		First(&role, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "staff role not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": role})
}

// PharmacyStaffRoleUpdate updates a staff role.
func PharmacyStaffRoleUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var role vendors.VendorStaffRole
	if err := database.DB.Where("business_id = ?", businessID).
		First(&role, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "staff role not found"})
		return
	}

	var req vendors.VendorStaffRoleUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if len(req.Permissions) > 0 {
		updates["permissions"] = req.Permissions
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&role).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.First(&role, role.ID)
	c.JSON(http.StatusOK, gin.H{"message": "staff role updated", "data": role})
}

// PharmacyStaffRoleDelete removes a staff role.
func PharmacyStaffRoleDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var role vendors.VendorStaffRole
	if err := database.DB.Where("business_id = ?", businessID).
		First(&role, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "staff role not found"})
		return
	}

	if role.IsDefault {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot delete default staff role"})
		return
	}

	if err := database.DB.Delete(&role).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "staff role deleted"})
}
