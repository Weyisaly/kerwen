package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Vendor API Key Management (Integrations)
// ---------------------------------------------------------------

// VendorAPIKeyList returns the authenticated vendor's API keys (masked, no raw key).
func VendorAPIKeyList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var keys []users.APIKey
	if err := database.DB.Where("business_id = ?", businessID).
		Order("created_at DESC").Find(&keys).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	type maskedKey struct {
		ID        uint   `json:"id"`
		Name      string `json:"name"`
		KeyPrefix string `json:"key_prefix"`
		IsActive  bool   `json:"is_active"`
		ExpiresAt string `json:"expires_at,omitempty"`
		CreatedAt string `json:"created_at"`
	}
	result := make([]maskedKey, 0, len(keys))
	for _, k := range keys {
		expiresAt := ""
		if k.ExpiresAt != nil {
			expiresAt = k.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z")
		}
		result = append(result, maskedKey{
			ID:        k.ID,
			Name:      k.Name,
			KeyPrefix: k.KeyPrefix,
			IsActive:  k.IsActive,
			ExpiresAt: expiresAt,
			CreatedAt: k.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		})
	}
	c.JSON(http.StatusOK, gin.H{"data": result})
}

// VendorAPIKeyCreate creates a new API key for the vendor's business.
// The raw key is returned only once upon creation.
func VendorAPIKeyCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type createReq struct {
		Name          string `json:"name" binding:"required"`
		Scopes        string `json:"scopes,omitempty" form:"scopes"` // comma-separated permission codes
		ExpiresInDays int    `json:"expires_in_days,omitempty" form:"expires_in_days"`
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

	var scopes []string
	if req.Scopes != "" {
		for _, s := range splitScopes(req.Scopes) {
			if s = strings.TrimSpace(s); s != "" {
				scopes = append(scopes, s)
			}
		}
	}
	if len(scopes) == 0 {
		scopes = []string{
			"business.read", "catalog.read", "branches.read", "products.read",
			"cart.read", "cart.write", "orders.read", "orders.write",
		}
	}

	key := users.APIKey{
		BusinessID: businessID,
		Name:       req.Name,
		KeyPrefix:  prefix,
		KeyHash:    hash,
		Scopes:     toPermissions(scopes),
		IsActive:   true,
	}
	if req.ExpiresInDays > 0 {
		exp := time.Now().UTC().AddDate(0, 0, req.ExpiresInDays)
		key.ExpiresAt = &exp
	}

	if err := database.DB.Create(&key).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Return the raw key only once
	c.JSON(http.StatusCreated, gin.H{
		"message": "api key created",
		"data": gin.H{
			"id":     key.ID,
			"name":   key.Name,
			"key":    rawKey, // only returned on creation
			"prefix": key.KeyPrefix,
			"scopes": key.Scopes.Data(),
			"active": key.IsActive,
		},
	})
}

// VendorAPIKeyRevoke revokes (deactivates) an API key.
func VendorAPIKeyRevoke(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var key users.APIKey
	if err := database.DB.Where("business_id = ?", businessID).
		First(&key, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "api key not found"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&key).Updates(map[string]any{
		"is_active":  false,
		"revoked_at": &now,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "api key revoked"})
}

// VendorAPIKeyRotate rotates (regenerates) an API key value.
func VendorAPIKeyRotate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var key users.APIKey
	if err := database.DB.Where("business_id = ?", businessID).
		First(&key, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "api key not found"})
		return
	}

	rawKey, prefix, hash, err := users.GenerateRawAPIKey()
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	if err := database.DB.Model(&key).Updates(map[string]any{
		"key_prefix": prefix,
		"key_hash":   hash,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "api key rotated",
		"data": gin.H{
			"id":     key.ID,
			"name":   key.Name,
			"key":    rawKey, // only returned on rotation
			"prefix": prefix,
		},
	})
}

func splitScopes(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
