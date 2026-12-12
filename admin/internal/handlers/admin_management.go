package handlers

import (
	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
)

// ListPermissions returns all permission definitions, optionally filtered by module or active status.
func ListPermissions(c *gin.Context) {
	query := database.DB.Model(&users.Permission{}).Order("module ASC, code ASC")
	if mod := strings.TrimSpace(c.Query("module")); mod != "" {
		query = query.Where("module = ?", mod)
	}
	if active := strings.TrimSpace(c.Query("active")); active != "" {
		query = query.Where("is_active = ?", active == "true" || active == "1")
	}

	var items []users.Permission
	if err := query.Find(&items).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

type createPermissionRequest struct {
	Code        string `json:"code" binding:"required"`
	Name        string `json:"name" binding:"required"`
	Module      string `json:"module" binding:"required"`
	Description string `json:"description"`
	IsActive    *bool  `json:"is_active"`
}

// CreatePermission creates a new uniquely coded permission.
func CreatePermission(c *gin.Context) {
	var req createPermissionRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "code, name, and module are required"})
		return
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	perm := users.Permission{
		Code:        strings.TrimSpace(req.Code),
		Name:        strings.TrimSpace(req.Name),
		Module:      strings.TrimSpace(req.Module),
		Description: strings.TrimSpace(req.Description),
		IsActive:    isActive,
	}
	if err := database.DB.Create(&perm).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "permission code already exists or invalid data"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": perm})
}

type updatePermissionRequest struct {
	Name        *string `json:"name"`
	Module      *string `json:"module"`
	Description *string `json:"description"`
	IsActive    *bool   `json:"is_active"`
}

// UpdatePermission updates metadata or active status of an existing permission.
func UpdatePermission(c *gin.Context) {
	var perm users.Permission
	if err := database.DB.First(&perm, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "permission not found"})
		return
	}

	var req updatePermissionRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}

	if req.Name != nil {
		perm.Name = strings.TrimSpace(*req.Name)
	}
	if req.Module != nil {
		perm.Module = strings.TrimSpace(*req.Module)
	}
	if req.Description != nil {
		perm.Description = strings.TrimSpace(*req.Description)
	}
	if req.IsActive != nil {
		perm.IsActive = *req.IsActive
	}

	if err := database.DB.Save(&perm).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": perm})
}

// DeletePermission soft-deletes a permission (protected against deleting wildcard "*").
func DeletePermission(c *gin.Context) {
	var perm users.Permission
	if err := database.DB.First(&perm, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "permission not found"})
		return
	}
	if perm.Code == "*" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot delete wildcard permission"})
		return
	}
	if err := database.DB.Delete(&perm).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "permission deleted"})
}

// ListRolePresets returns built-in admin access role presets and their default permission codes.
func ListRolePresets(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"presets": database.RolePermissionPresets})
}

// ListAdmins returns a paginated list of administrators with their assigned permissions.
func ListAdmins(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	query := database.DB.Model(&users.Admin{})
	if search := strings.TrimSpace(c.Query("search")); search != "" {
		like := "%" + search + "%"
		query = query.Where("name ILIKE ? OR lastname ILIKE ? OR email ILIKE ? OR login ILIKE ?", like, like, like, like)
	}
	if role := strings.TrimSpace(c.Query("access_role")); role != "" {
		query = query.Where("access_role = ?", role)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	var items []users.Admin
	if err := query.Preload("PermissionList").
		Order("id DESC").
		Offset((page - 1) * limit).
		Limit(limit).
		Find(&items).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"items": items,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// GetAdmin returns a single administrator by ID along with resolved permission codes.
func GetAdmin(c *gin.Context) {
	var admin users.Admin
	if err := database.DB.Preload("PermissionList").First(&admin, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "administrator not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data":                  admin,
		"effective_permissions": admin.EffectivePermissions(),
	})
}

type createAdminRequest struct {
	Login           string   `json:"login" binding:"required"`
	Email           string   `json:"email"`
	Password        string   `json:"password" binding:"required"`
	Name            string   `json:"name"`
	Lastname        string   `json:"lastname"`
	AccessRole      string   `json:"access_role"`
	PermissionCodes []string `json:"permission_codes"`
	IsActive        *bool    `json:"is_active"`
}

// CreateAdmin creates a new administrator account and assigns permissions by code or role preset.
func CreateAdmin(c *gin.Context) {
	var req createAdminRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "login and password are required"})
		return
	}
	if len(req.Password) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password must be at least 8 characters"})
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	accessRole := strings.TrimSpace(req.AccessRole)
	if accessRole == "" {
		accessRole = users.AdminRoleAdmin
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	codes := req.PermissionCodes
	if len(codes) == 0 {
		if preset, ok := database.RolePermissionPresets[accessRole]; ok {
			codes = preset
		}
	}

	admin := users.Admin{
		Login:       strings.TrimSpace(req.Login),
		Email:       strings.TrimSpace(req.Email),
		Password:    hash,
		UserRole:    middleware.RoleAdmin,
		AccessRole:  accessRole,
		Name:        strings.TrimSpace(req.Name),
		Lastname:    strings.TrimSpace(req.Lastname),
		Permissions: datatypes.NewJSONType(codes),
		IsActive:    isActive,
	}

	if err := database.DB.Create(&admin).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "could not create administrator (login may already exist)"})
		return
	}

	if len(codes) > 0 {
		if err := database.AssignPermissionsByCode(database.DB, admin.ID, codes, middleware.GetUserID(c)); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	_ = database.DB.Preload("PermissionList").First(&admin, admin.ID).Error
	c.JSON(http.StatusCreated, gin.H{
		"data":                  admin,
		"effective_permissions": admin.EffectivePermissions(),
	})
}

type updateAdminRequest struct {
	Email      *string `json:"email"`
	Name       *string `json:"name"`
	Lastname   *string `json:"lastname"`
	AccessRole *string `json:"access_role"`
	IsActive   *bool   `json:"is_active"`
	Password   *string `json:"password"`
}

// UpdateAdmin updates administrator profile fields, access role, or active status.
func UpdateAdmin(c *gin.Context) {
	var admin users.Admin
	if err := database.DB.First(&admin, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "administrator not found"})
		return
	}

	var req updateAdminRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}

	if req.Email != nil {
		admin.Email = strings.TrimSpace(*req.Email)
	}
	if req.Name != nil {
		admin.Name = strings.TrimSpace(*req.Name)
	}
	if req.Lastname != nil {
		admin.Lastname = strings.TrimSpace(*req.Lastname)
	}
	if req.AccessRole != nil {
		admin.AccessRole = strings.TrimSpace(*req.AccessRole)
	}
	if req.IsActive != nil {
		admin.IsActive = *req.IsActive
	}
	if req.Password != nil && *req.Password != "" {
		if len(*req.Password) < 8 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "password must be at least 8 characters"})
			return
		}
		hash, err := auth.HashPassword(*req.Password)
		if err != nil {
			utils.InternalError(c, err)
			return
		}
		admin.Password = hash
	}

	if err := database.DB.Save(&admin).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	_ = database.DB.Preload("PermissionList").First(&admin, admin.ID).Error
	c.JSON(http.StatusOK, gin.H{
		"data":                  admin,
		"effective_permissions": admin.EffectivePermissions(),
	})
}

type assignPermissionsRequest struct {
	Codes      []string `json:"codes"`
	RolePreset string   `json:"role_preset"`
}

// AssignAdminPermissions grants permissions to an administrator by unique permission codes
// or by a named role_preset (e.g. "finance_manager", "super_admin").
func AssignAdminPermissions(c *gin.Context) {
	var admin users.Admin
	if err := database.DB.First(&admin, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "administrator not found"})
		return
	}

	var req assignPermissionsRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "codes or role_preset is required"})
		return
	}

	codes := req.Codes
	if req.RolePreset != "" {
		preset, ok := database.RolePermissionPresets[strings.TrimSpace(req.RolePreset)]
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "unknown role_preset"})
			return
		}
		codes = preset
	}

	if err := database.AssignPermissionsByCode(database.DB, admin.ID, codes, middleware.GetUserID(c)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	_ = database.DB.Preload("PermissionList").First(&admin, admin.ID).Error
	c.JSON(http.StatusOK, gin.H{
		"data":                  admin,
		"effective_permissions": admin.EffectivePermissions(),
	})
}
