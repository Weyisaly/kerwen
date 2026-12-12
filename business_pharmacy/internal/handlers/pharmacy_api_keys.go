package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy API Keys Management
// ---------------------------------------------------------------

// PharmacyAPIKeyList returns the pharmacy's API keys.
func PharmacyAPIKeyList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var keys []users.APIKey
	if err := database.DB.Where("business_id = ?", businessID).
		Order("created_at DESC").Find(&keys).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Mask the keys for security
	type maskedKey struct {
		ID         uint   `json:"id"`
		Name       string `json:"name"`
		KeyPrefix  string `json:"key_prefix"`
		IsActive   bool   `json:"is_active"`
		CreatedAt  string `json:"created_at"`
		LastUsedAt string `json:"last_used_at,omitempty"`
	}
	masked := make([]maskedKey, 0, len(keys))
	for _, k := range keys {
		masked = append(masked, maskedKey{
			ID:         k.ID,
			Name:       k.Name,
			KeyPrefix:  k.KeyPrefix + "****",
			IsActive:   k.IsActive,
			CreatedAt:  k.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			LastUsedAt: k.LastUsedAt.UTC().Format("2006-01-02T15:04:05Z"),
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": masked})
}

// PharmacyAPIKeyCreate creates a new API key for the pharmacy.
func PharmacyAPIKeyCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type createReq struct {
		Name      string `json:"name" form:"name" binding:"required"`
		ExpiresAt *int64 `json:"expires_at,omitempty" form:"expires_at"` // Unix timestamp
	}
	var req createReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	rawKey, prefix, hash, err := users.GenerateRawAPIKey()
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	key := users.APIKey{
		BusinessID: businessID,
		Name:       req.Name,
		KeyPrefix:  prefix,
		KeyHash:    hash,
		IsActive:   true,
	}
	if req.ExpiresAt != nil && *req.ExpiresAt > 0 {
		t := time.Unix(*req.ExpiresAt, 0)
		key.ExpiresAt = &t
	}

	if err := database.DB.Create(&key).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":    "api key created",
		"key":        rawKey, // Only returned once!
		"id":         key.ID,
		"name":       key.Name,
		"expires_at": key.ExpiresAt,
	})
}

// PharmacyAPIKeyRevoke revokes an API key.
func PharmacyAPIKeyRevoke(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var key users.APIKey
	if err := database.DB.Where("business_id = ?", businessID).
		First(&key, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "api key not found"})
		return
	}

	now := time.Now().UTC()
	key.IsActive = false
	key.RevokedAt = &now
	if err := database.DB.Save(&key).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "api key revoked"})
}

// PharmacyAPIKeyRotate rotates (regenerates) an API key.
func PharmacyAPIKeyRotate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var key users.APIKey
	if err := database.DB.Where("business_id = ?", businessID).
		First(&key, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "api key not found"})
		return
	}

	if !key.IsActive {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot rotate inactive key"})
		return
	}

	rawKey, prefix, hash, err := users.GenerateRawAPIKey()
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	key.KeyPrefix = prefix
	key.KeyHash = hash
	key.RevokedAt = nil
	key.IsActive = true

	if err := database.DB.Save(&key).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "api key rotated",
		"key":     rawKey, // Only returned once!
	})
}
