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

// RefreshTokenHandler verifies a business_cafe refresh token, checks active status and cafe scope,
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

	if claims.UserRole != "business_cafe" {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied: business_cafe role required"})
		return
	}

	if claims.IssuedAt != nil && auth.IsTokenRevoked(claims.UserRole, claims.UserID, claims.IssuedAt.Time) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "session has been revoked, please login again"})
		return
	}

	var biz users.BusinessAccount
	if err := database.DB.
		Preload("BusinessCategory").
		Preload("BusinessType").
		Preload("Categories").
		First(&biz, claims.UserID).Error; err != nil || !biz.IsActiveStatus() {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "business cafe account not found or inactive"})
		return
	}
	if !auth.IsCafeBusiness(&biz) {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied: invalid business account type"})
		return
	}

	newAccess, newRefresh, err := auth.GenerateTokens(biz.ID, "business_cafe", biz.ID, nil)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token":  newAccess,
		"refresh_token": newRefresh,
		"expires_in":    auth.AccessExpirySeconds(),
		"business":      biz,
	})
}
