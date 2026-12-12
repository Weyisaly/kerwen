package auth

import (
	"caravan/pkg/database"
	"caravan/pkg/models/users"
	"caravan/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// RefreshTokenRequest holds the payload for token refresh.
type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" form:"refresh_token" binding:"required"`
}

// RefreshTokenResponse holds the response with newly issued tokens.
type RefreshTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

// IsDeliveryAgentActive reports whether a delivery agent account is permitted to authenticate.
func IsDeliveryAgentActive(agent *users.DeliveryAgent) bool {
	if agent == nil {
		return false
	}
	status := strings.ToLower(strings.TrimSpace(agent.Status))
	return status != "suspended" && status != "inactive" && status != "blocked"
}

// RefreshTokenHandler verifies a delivery agent refresh token, checks active status in the database,
// and issues fresh access and refresh tokens.
func RefreshTokenHandler(c *gin.Context) {
	var input RefreshTokenRequest
	if err := utils.BindAny(c, &input); err != nil || input.RefreshToken == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "refresh_token is required"})
		return
	}

	claims, err := ValidateRefreshToken(input.RefreshToken)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired refresh token"})
		return
	}

	if claims.UserRole != "delivery_agent" {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied: delivery_agent role required"})
		return
	}

	if claims.IssuedAt != nil && IsTokenRevoked(claims.UserRole, claims.UserID, claims.IssuedAt.Time) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "session has been revoked, please login again"})
		return
	}

	var agent users.DeliveryAgent
	if err := database.DB.First(&agent, claims.UserID).Error; err != nil || !IsDeliveryAgentActive(&agent) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "delivery agent account not found or disabled"})
		return
	}

	var vendorID uint
	if agent.BusinessID != nil {
		vendorID = *agent.BusinessID
	}

	newAccess, newRefresh, err := GenerateTokens(agent.ID, "delivery_agent", vendorID, nil)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token":   newAccess,
		"refresh_token":  newRefresh,
		"expires_in":     AccessExpirySeconds(),
		"delivery_agent": agent,
	})
}
