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

func containsCafeKeyword(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	for _, kw := range []string{"cafe", "restaurant", "coffee", "food", "bistro", "bakery", "dining"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

// IsCafeBusiness reports whether the BusinessAccount is scoped to the cafe/restaurant service.
func IsCafeBusiness(biz *users.BusinessAccount) bool {
	if biz == nil || biz.IsLogistics {
		return false
	}
	if strings.EqualFold(biz.UserRole, "business_cafe") || strings.EqualFold(biz.UserRole, "cafe") {
		return true
	}
	if biz.BusinessType != nil && (containsCafeKeyword(biz.BusinessType.Slug) || containsCafeKeyword(biz.BusinessType.Name)) {
		return true
	}
	if biz.BusinessCategory != nil && (containsCafeKeyword(biz.BusinessCategory.Slug) || containsCafeKeyword(biz.BusinessCategory.Name)) {
		return true
	}
	for _, cat := range biz.Categories {
		if containsCafeKeyword(cat.Slug) || containsCafeKeyword(cat.Name) {
			return true
		}
	}
	return false
}

// IsPharmacyBusiness reports whether the BusinessAccount is scoped to the pharmacy service.
func IsPharmacyBusiness(biz *users.BusinessAccount) bool {
	if biz == nil || biz.IsLogistics {
		return false
	}
	if strings.EqualFold(biz.UserRole, "business_pharmacy") || strings.EqualFold(biz.UserRole, "pharmacy") {
		return true
	}
	if biz.BusinessType != nil && (containsPharmacyKeyword(biz.BusinessType.Slug) || containsPharmacyKeyword(biz.BusinessType.Name)) {
		return true
	}
	if biz.BusinessCategory != nil && (containsPharmacyKeyword(biz.BusinessCategory.Slug) || containsPharmacyKeyword(biz.BusinessCategory.Name)) {
		return true
	}
	for _, cat := range biz.Categories {
		if containsPharmacyKeyword(cat.Slug) || containsPharmacyKeyword(cat.Name) {
			return true
		}
	}
	return false
}

func containsPharmacyKeyword(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	for _, kw := range []string{"pharmacy", "drugstore", "chemist", "medicine", "drug", "apothecary"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

// RefreshTokenHandler verifies a business_cafe refresh token, checks active status and cafe scope,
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

	if claims.UserRole != "business_cafe" {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied: business_cafe role required"})
		return
	}

	if claims.IssuedAt != nil && IsTokenRevoked(claims.UserRole, claims.UserID, claims.IssuedAt.Time) {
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
	if !IsCafeBusiness(&biz) {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied: invalid business account type"})
		return
	}

	newAccess, newRefresh, err := GenerateTokens(biz.ID, "business_cafe", biz.ID, nil)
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
