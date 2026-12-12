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

// IsLogisticBusiness reports whether the BusinessAccount is scoped to the logistics service.
func IsLogisticBusiness(biz *users.BusinessAccount) bool {
	if biz == nil {
		return false
	}
	return biz.IsLogistics ||
		strings.EqualFold(biz.UserRole, "business_logistic") ||
		strings.EqualFold(biz.UserRole, "logistic")
}

// RefreshTokenHandler verifies a business_logistic refresh token, checks active status and logistic scope,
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

	if claims.UserRole != "business_logistic" {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied: business_logistic role required"})
		return
	}

	if claims.IssuedAt != nil && IsTokenRevoked(claims.UserRole, claims.UserID, claims.IssuedAt.Time) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "session has been revoked, please login again"})
		return
	}

	var biz users.BusinessAccount
	if err := database.DB.First(&biz, claims.UserID).Error; err != nil || !biz.IsActiveStatus() {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "business logistic account not found or inactive"})
		return
	}
	if !IsLogisticBusiness(&biz) {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied: invalid business account type"})
		return
	}

	newAccess, newRefresh, err := GenerateTokens(biz.ID, "business_logistic", biz.ID, nil)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token":  newAccess,
		"refresh_token": newRefresh,
		"expires_in":    AccessExpirySeconds(),
		"business":      biz,
	})
}
