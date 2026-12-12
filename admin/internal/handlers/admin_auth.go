package handlers

import (
	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type adminLoginRequest struct {
	Email    string `json:"email" form:"email"`
	Login    string `json:"login" form:"login"`
	Password string `json:"password" form:"password" binding:"required"`
}

// AdminLogin authenticates a platform administrator by email or login and returns JWT tokens
// along with the admin's resolved permission codes.
func AdminLogin(c *gin.Context) {
	var req adminLoginRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email/login and password are required"})
		return
	}

	identifier := strings.TrimSpace(req.Email)
	if identifier == "" {
		identifier = strings.TrimSpace(req.Login)
	}
	if identifier == "" || req.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email/login and password are required"})
		return
	}

	var admin users.Admin
	err := database.DB.
		Preload("PermissionList", "is_active = ?", true).
		Where("LOWER(TRIM(email)) = LOWER(?) OR LOWER(TRIM(login)) = LOWER(?)", identifier, identifier).
		First(&admin).Error
	if err != nil {
		auth.CheckPasswordOrDummy(req.Password, "", false)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	if !auth.CheckPasswordOrDummy(req.Password, admin.Password, true) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	if !admin.IsActive {
		c.JSON(http.StatusForbidden, gin.H{"error": "administrator account is disabled"})
		return
	}

	perms := admin.EffectivePermissions()
	access, refresh, err := auth.GenerateTokens(admin.ID, middleware.RoleAdmin, 0, perms)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token":  access,
		"refresh_token": refresh,
		"expires_in":    auth.AccessExpirySeconds(),
		"admin":         admin,
		"permissions":   perms,
	})
}

// AdminMe returns the currently authenticated administrator's profile and resolved permissions.
func AdminMe(c *gin.Context) {
	var admin users.Admin
	if err := database.DB.
		Preload("PermissionList", "is_active = ?", true).
		First(&admin, middleware.GetUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "administrator not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"admin":       admin,
		"permissions": admin.EffectivePermissions(),
	})
}

type adminChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" form:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" form:"new_password" binding:"required"`
}

// AdminChangePassword updates the authenticated administrator's password.
func AdminChangePassword(c *gin.Context) {
	var req adminChangePasswordRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "current_password and new_password are required"})
		return
	}
	if len(req.NewPassword) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "new_password must be at least 8 characters"})
		return
	}

	var admin users.Admin
	if err := database.DB.First(&admin, middleware.GetUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "administrator not found"})
		return
	}
	if !auth.CheckPassword(req.CurrentPassword, admin.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "current password is incorrect"})
		return
	}

	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	if err := database.DB.Model(&admin).Update("password", hash).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "password updated"})
}

// AdminLogout acknowledges administrator logout (client discards JWT tokens).
func AdminLogout(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}
