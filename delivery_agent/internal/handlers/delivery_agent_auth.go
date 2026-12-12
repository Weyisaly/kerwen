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

type deliveryAgentLoginRequest struct {
	Email       string `json:"email" form:"email"`
	Login       string `json:"login" form:"login"`
	PhoneNumber string `json:"phone_number" form:"phone_number"`
	Password    string `json:"password" form:"password" binding:"required"`
}

// DeliveryAgentLogin authenticates a delivery agent by login, email, or phone number and returns JWT tokens.
func DeliveryAgentLogin(c *gin.Context) {
	var req deliveryAgentLoginRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "login/email and password are required"})
		return
	}

	identifier := strings.TrimSpace(req.Login)
	if identifier == "" {
		identifier = strings.TrimSpace(req.Email)
	}
	if identifier == "" {
		identifier = strings.TrimSpace(req.PhoneNumber)
	}
	if identifier == "" || req.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "login/email and password are required"})
		return
	}

	var agent users.DeliveryAgent
	err := database.DB.
		Preload("Business").
		Preload("City").
		Preload("Country").
		Where("LOWER(TRIM(login)) = LOWER(?) OR LOWER(TRIM(email)) = LOWER(?) OR TRIM(phone_number) = ?", identifier, identifier, identifier).
		First(&agent).Error
	if err != nil {
		auth.CheckPasswordOrDummy(req.Password, "", false)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	if !auth.CheckPasswordOrDummy(req.Password, agent.Password, true) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	if !auth.IsDeliveryAgentActive(&agent) {
		c.JSON(http.StatusForbidden, gin.H{"error": "delivery agent account is disabled"})
		return
	}

	var vendorID uint
	if agent.BusinessID != nil {
		vendorID = *agent.BusinessID
	}

	access, refresh, err := auth.GenerateTokens(agent.ID, middleware.RoleDelivery, vendorID, nil)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token":   access,
		"refresh_token":  refresh,
		"expires_in":     auth.AccessExpirySeconds(),
		"delivery_agent": agent,
	})
}

// DeliveryAgentMe returns the currently authenticated delivery agent's profile.
func DeliveryAgentMe(c *gin.Context) {
	var agent users.DeliveryAgent
	if err := database.DB.
		Preload("Business").
		Preload("City").
		Preload("Country").
		First(&agent, middleware.GetUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"delivery_agent": agent})
}

type deliveryAgentUpdateProfileRequest struct {
	Name           *string  `json:"name" form:"name"`
	Email          *string  `json:"email" form:"email"`
	PhoneNumber    *string  `json:"phone_number" form:"phone_number"`
	Avatar         *string  `json:"avatar" form:"avatar"`
	VehicleType    *string  `json:"vehicle_type" form:"vehicle_type"`
	VehicleNumber  *string  `json:"vehicle_number" form:"vehicle_number"`
	VehicleModel   *string  `json:"vehicle_model" form:"vehicle_model"`
	VehicleColor   *string  `json:"vehicle_color" form:"vehicle_color"`
	IsAvailable    *bool    `json:"is_available" form:"is_available"`
	Longitude      *float64 `json:"longitude" form:"longitude"`
	Latitude       *float64 `json:"latitude" form:"latitude"`
	PushToken      *string  `json:"push_token" form:"push_token"`
	ChecklistPhoto *string  `json:"checklist_photo" form:"checklist_photo"`
}

// DeliveryAgentUpdateMe updates the authenticated delivery agent's profile fields.
func DeliveryAgentUpdateMe(c *gin.Context) {
	var req deliveryAgentUpdateProfileRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var agent users.DeliveryAgent
	if err := database.DB.First(&agent, middleware.GetUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}

	updates := map[string]any{}
	if req.Name != nil {
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Email != nil {
		updates["email"] = strings.TrimSpace(*req.Email)
	}
	if req.PhoneNumber != nil {
		updates["phone_number"] = strings.TrimSpace(*req.PhoneNumber)
	}
	if req.Avatar != nil {
		updates["avatar"] = strings.TrimSpace(*req.Avatar)
	}
	if req.VehicleType != nil {
		updates["vehicle_type"] = strings.TrimSpace(*req.VehicleType)
	}
	if req.VehicleNumber != nil {
		updates["vehicle_number"] = strings.TrimSpace(*req.VehicleNumber)
	}
	if req.VehicleModel != nil {
		updates["vehicle_model"] = strings.TrimSpace(*req.VehicleModel)
	}
	if req.VehicleColor != nil {
		updates["vehicle_color"] = strings.TrimSpace(*req.VehicleColor)
	}
	if req.IsAvailable != nil {
		updates["is_available"] = *req.IsAvailable
	}
	if req.Longitude != nil {
		updates["longitude"] = *req.Longitude
	}
	if req.Latitude != nil {
		updates["latitude"] = *req.Latitude
	}
	if req.PushToken != nil {
		updates["push_token"] = strings.TrimSpace(*req.PushToken)
	}
	if req.ChecklistPhoto != nil {
		updates["checklist_photo"] = strings.TrimSpace(*req.ChecklistPhoto)
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&agent).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
		if err := database.DB.First(&agent, agent.ID).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"delivery_agent": agent})
}

type deliveryAgentChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" form:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" form:"new_password" binding:"required"`
}

// DeliveryAgentChangePassword updates the authenticated delivery agent's password and revokes old tokens.
func DeliveryAgentChangePassword(c *gin.Context) {
	var req deliveryAgentChangePasswordRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "current_password and new_password are required"})
		return
	}
	if len(req.NewPassword) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "new_password must be at least 8 characters"})
		return
	}

	var agent users.DeliveryAgent
	if err := database.DB.First(&agent, middleware.GetUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery agent not found"})
		return
	}
	if !auth.CheckPassword(req.CurrentPassword, agent.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "current password is incorrect"})
		return
	}

	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	if err := database.DB.Model(&agent).Update("password", hash).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	auth.RevokeUserTokens(middleware.RoleDelivery, agent.ID)
	c.JSON(http.StatusOK, gin.H{"message": "password updated"})
}

// DeliveryAgentLogout revokes the current delivery agent session tokens and acknowledges logout.
func DeliveryAgentLogout(c *gin.Context) {
	auth.RevokeUserTokens(middleware.RoleDelivery, middleware.GetUserID(c))
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}
