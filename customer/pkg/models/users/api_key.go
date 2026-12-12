package users

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// APIKey represents an API credential issued to a BusinessAccount.
// Only the SHA-256 hash is persisted; the raw key is returned once upon creation or rotation.
type APIKey struct {
	gorm.Model

	BusinessID uint             `json:"business_id" form:"business_id" gorm:"index;not null"`
	Business   *BusinessAccount `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	Name      string                       `json:"name" form:"name" gorm:"size:120;not null"`
	KeyPrefix string                       `json:"key_prefix" gorm:"size:20;index;not null"`
	KeyHash   string                       `json:"-" gorm:"size:64;uniqueIndex;not null"`
	Scopes    datatypes.JSONType[[]string] `json:"scopes,omitempty" gorm:"type:jsonb"`

	IsActive         bool       `json:"is_active" form:"is_active" gorm:"default:true;index"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty" form:"expires_at" gorm:"index"`
	LastUsedAt       *time.Time `json:"last_used_at,omitempty"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty" gorm:"index"`
	CreatedByAdminID *uint      `json:"created_by_admin_id,omitempty" gorm:"index"`
}

// IsExpired reports whether the API key has passed its expiration timestamp.
func (k *APIKey) IsExpired(now time.Time) bool {
	return k.ExpiresAt != nil && now.After(*k.ExpiresAt)
}

// IsUsable reports whether the API key is active, unrevoked, and not expired.
func (k *APIKey) IsUsable(now time.Time) bool {
	return k.IsActive && k.RevokedAt == nil && !k.IsExpired(now)
}

// GenerateRawAPIKey creates a cryptographically random API key, its display prefix, and its SHA-256 hash.
func GenerateRawAPIKey() (raw string, prefix string, hash string, err error) {
	buf := make([]byte, 24)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", fmt.Errorf("generate api key: %w", err)
	}
	raw = "cvn_live_" + hex.EncodeToString(buf)
	prefix = raw[:16]
	hash = HashAPIKey(raw)
	return raw, prefix, hash, nil
}

// HashAPIKey computes the SHA-256 hex digest of a raw API key.
func HashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
