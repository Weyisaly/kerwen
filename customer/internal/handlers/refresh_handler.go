package handlers

import (
	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"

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

// RefreshTokenHandler verifies a customer refresh token, checks active status in the database,
// and issues fresh access and refresh tokens.
func RefreshTokenHandler(c *gin.Context) {
	var input RefreshTokenRequest
	if err := utils.BindAny(c, &input); err != nil || input.RefreshToken == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "refresh_token is required"})
		return
	}

	claims, err := auth.ValidateRefreshToken(input.RefreshToken)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired refresh token"})
		return
	}

	if claims.UserRole != "user" {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied: customer role required"})
		return
	}

	if claims.IssuedAt != nil && auth.IsTokenRevoked(claims.UserRole, claims.UserID, claims.IssuedAt.Time) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "session has been revoked, please login again"})
		return
	}

	var customer users.Customer
	if err := database.DB.First(&customer, claims.UserID).Error; err != nil || !customer.IsActive {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "customer account not found or disabled"})
		return
	}

	newAccess, newRefresh, err := auth.GenerateTokens(customer.ID, "user", 0, nil)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token":  newAccess,
		"refresh_token": newRefresh,
		"expires_in":    auth.AccessExpirySeconds(),
		"customer":      customer,
	})
}
