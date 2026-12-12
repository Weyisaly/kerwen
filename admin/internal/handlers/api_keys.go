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
	"gorm.io/datatypes"
)

type apiKeyView struct {
	users.APIKey
	IsExpired bool `json:"is_expired"`
	IsUsable  bool `json:"is_usable"`
}

func toAPIKeyView(k users.APIKey, now time.Time) apiKeyView {
	return apiKeyView{
		APIKey:    k,
		IsExpired: k.IsExpired(now),
		IsUsable:  k.IsUsable(now),
	}
}

// ListBusinessAPIKeys lists API keys for a specific business account (or all if :id is omitted).
func ListBusinessAPIKeys(c *gin.Context) {
	query := database.DB.Model(&users.APIKey{}).Order("id DESC")
	if bid := strings.TrimSpace(c.Param("id")); bid != "" {
		query = query.Where("business_id = ?", bid)
	} else if bidQ := strings.TrimSpace(c.Query("business_id")); bidQ != "" {
		query = query.Where("business_id = ?", bidQ)
	}
	if active := strings.TrimSpace(c.Query("active")); active != "" {
		query = query.Where("is_active = ?", active == "true" || active == "1")
	}

	var keys []users.APIKey
	if err := query.Find(&keys).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	now := time.Now().UTC()
	items := make([]apiKeyView, 0, len(keys))
	for _, k := range keys {
		items = append(items, toAPIKeyView(k, now))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

type createAPIKeyRequest struct {
	Name          string     `json:"name" binding:"required"`
	Scopes        []string   `json:"scopes"`
	ExpiresAt     *time.Time `json:"expires_at"`
	ExpiresInDays *int       `json:"expires_in_days"`
}

// CreateBusinessAPIKey issues a new API key for a BusinessAccount.
// The raw key is returned once in the response and only its SHA-256 hash is stored.
func CreateBusinessAPIKey(c *gin.Context) {
	var business users.BusinessAccount
	if err := database.DB.Select("id").First(&business, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	var req createAPIKeyRequest
	if err := utils.BindAny(c, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	expiresAt := req.ExpiresAt
	if expiresAt == nil && req.ExpiresInDays != nil {
		if *req.ExpiresInDays <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "expires_in_days must be positive"})
			return
		}
		t := time.Now().UTC().AddDate(0, 0, *req.ExpiresInDays)
		expiresAt = &t
	}

	raw, prefix, hash, err := users.GenerateRawAPIKey()
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	adminID := middleware.GetUserID(c)
	key := users.APIKey{
		BusinessID:       business.ID,
		Name:             strings.TrimSpace(req.Name),
		KeyPrefix:        prefix,
		KeyHash:          hash,
		Scopes:           datatypes.NewJSONType(req.Scopes),
		IsActive:         true,
		ExpiresAt:        expiresAt,
		CreatedByAdminID: &adminID,
	}
	if err := database.DB.Create(&key).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"data":    toAPIKeyView(key, time.Now().UTC()),
		"raw_key": raw,
	})
}

type updateAPIKeyRequest struct {
	Name          *string    `json:"name"`
	Scopes        *[]string  `json:"scopes"`
	IsActive      *bool      `json:"is_active"`
	ExpiresAt     *time.Time `json:"expires_at"`
	ExpiresInDays *int       `json:"expires_in_days"`
	ClearExpiry   bool       `json:"clear_expiry"`
	Rotate        bool       `json:"rotate"`
}

// UpdateBusinessAPIKey updates an existing API key's metadata, active status, expiration,
// or rotates its secret (returning a new raw_key once).
func UpdateBusinessAPIKey(c *gin.Context) {
	var key users.APIKey
	if err := database.DB.First(&key, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "api key not found"})
		return
	}

	var req updateAPIKeyRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "name cannot be empty"})
			return
		}
		key.Name = name
	}
	if req.Scopes != nil {
		key.Scopes = datatypes.NewJSONType(*req.Scopes)
	}
	if req.IsActive != nil {
		key.IsActive = *req.IsActive
		if *req.IsActive {
			key.RevokedAt = nil
		}
	}
	if req.ClearExpiry {
		key.ExpiresAt = nil
	} else if req.ExpiresAt != nil {
		key.ExpiresAt = req.ExpiresAt
	} else if req.ExpiresInDays != nil {
		if *req.ExpiresInDays <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "expires_in_days must be positive"})
			return
		}
		t := time.Now().UTC().AddDate(0, 0, *req.ExpiresInDays)
		key.ExpiresAt = &t
	}

	var rawKey string
	if req.Rotate {
		raw, prefix, hash, err := users.GenerateRawAPIKey()
		if err != nil {
			utils.InternalError(c, err)
			return
		}
		key.KeyPrefix = prefix
		key.KeyHash = hash
		key.RevokedAt = nil
		rawKey = raw
	}

	if err := database.DB.Save(&key).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	resp := gin.H{"data": toAPIKeyView(key, time.Now().UTC())}
	if rawKey != "" {
		resp["raw_key"] = rawKey
	}
	c.JSON(http.StatusOK, resp)
}

// DeleteBusinessAPIKey revokes and soft-deletes an API key.
func DeleteBusinessAPIKey(c *gin.Context) {
	var key users.APIKey
	if err := database.DB.First(&key, c.Param("id")).Error; err != nil {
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
	if err := database.DB.Delete(&key).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "api key revoked and deleted"})
}
