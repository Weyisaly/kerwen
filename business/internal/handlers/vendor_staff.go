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
// Vendor Staff Roles (RBAC within a vendor business)
// ---------------------------------------------------------------

// VendorStaffRoleList returns the staff roles defined for the vendor's business.
func VendorStaffRoleList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&vendors.VendorStaffRole{}).Where("business_id = ?", businessID)
	utils.RespondPaginated[vendors.VendorStaffRole](c, q, "name", "is_active", "created_at")
}

// VendorStaffRoleCreate creates a new staff role for the vendor's business.
func VendorStaffRoleCreate(c *gin.Context) {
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
		Permissions: toPermissions(req.Permissions),
		IsActive:    true,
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

// VendorStaffRoleGet returns a single staff role owned by the vendor's business.
func VendorStaffRoleGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var role vendors.VendorStaffRole
	if err := database.DB.Where("business_id = ?", businessID).
		First(&role, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "staff role not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": role})
}

// VendorStaffRoleUpdate updates a staff role owned by the vendor's business.
func VendorStaffRoleUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var role vendors.VendorStaffRole
	if err := database.DB.Where("business_id = ?", businessID).
		First(&role, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "staff role not found"})
		return
	}

	if role.IsSystem {
		c.JSON(http.StatusForbidden, gin.H{"error": "system roles cannot be modified"})
		return
	}

	var req vendors.VendorStaffRoleCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{
		"name":        req.Name,
		"description": req.Description,
		"permissions": toPermissions(req.Permissions),
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}

	if err := database.DB.Model(&role).Updates(updates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "staff role updated", "data": role})
}

// VendorStaffRoleDelete removes a staff role owned by the vendor's business.
func VendorStaffRoleDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var role vendors.VendorStaffRole
	if err := database.DB.Where("business_id = ?", businessID).
		First(&role, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "staff role not found"})
		return
	}

	if role.IsSystem {
		c.JSON(http.StatusForbidden, gin.H{"error": "system roles cannot be deleted"})
		return
	}

	if err := database.DB.Delete(&role).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "staff role deleted"})
}

func toPermissions(values []string) datatypes.JSONType[[]string] {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return datatypes.NewJSONType(out)
}
