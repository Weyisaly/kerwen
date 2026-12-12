package auth

import (
	"caravan/shared/pkg/cache"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	revokedMu     sync.RWMutex
	revokedBefore = make(map[string]int64)

	resetMu     sync.Mutex
	resetTokens = make(map[string]passwordResetEntry)

	ErrInvalidResetToken = errors.New("invalid or expired reset token")
)

type passwordResetEntry struct {
	Role      string    `json:"role"`
	UserID    uint      `json:"user_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

func revocationKey(role string, userID uint) string {
	return fmt.Sprintf("auth:revoked_before:%s:%d", role, userID)
}

func resetTokenKey(hash string) string {
	return "auth:pwd_reset:" + hash
}

// RevokeUserTokens invalidates all access and refresh tokens issued before now
// for the given role and user ID. Uses Redis when available and an in-memory fallback.
func RevokeUserTokens(role string, userID uint) {
	if role == "" || userID == 0 {
		return
	}
	ts := time.Now().UTC().UnixNano()
	key := revocationKey(role, userID)

	revokedMu.Lock()
	revokedBefore[key] = ts
	revokedMu.Unlock()

	ttl := RefreshExpiry()
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	cache.SetJSON(context.Background(), key, ts, ttl)
}

// IsTokenRevoked reports whether a token issued at issuedAt has been invalidated
// by a subsequent password reset, password change, or logout.
func IsTokenRevoked(role string, userID uint, issuedAt time.Time) bool {
	if role == "" || userID == 0 || issuedAt.IsZero() {
		return false
	}
	key := revocationKey(role, userID)
	iat := issuedAt.UTC().UnixNano()

	revokedMu.RLock()
	localCutoff := revokedBefore[key]
	revokedMu.RUnlock()
	if localCutoff > 0 && iat <= localCutoff {
		return true
	}

	if remoteCutoff, ok := cache.GetJSON[int64](context.Background(), key); ok && remoteCutoff > 0 {
		if iat <= remoteCutoff {
			return true
		}
	}
	return false
}

// CreatePasswordResetToken creates a single-use, short-lived password reset token
// scoped to the given role and userID.
func CreatePasswordResetToken(role string, userID uint, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	raw, err := GenerateSecureToken()
	if err != nil {
		return "", err
	}
	hash := HashToken(raw)
	entry := passwordResetEntry{
		Role:      role,
		UserID:    userID,
		ExpiresAt: time.Now().UTC().Add(ttl),
	}

	resetMu.Lock()
	resetTokens[hash] = entry
	resetMu.Unlock()

	cache.SetJSON(context.Background(), resetTokenKey(hash), entry, ttl)
	return raw, nil
}

// ConsumePasswordResetToken validates and consumes a single-use password reset token,
// returning the associated userID if valid and matching the expected role.
func ConsumePasswordResetToken(expectedRole, raw string) (uint, error) {
	if raw == "" {
		return 0, ErrInvalidResetToken
	}
	hash := HashToken(raw)
	now := time.Now().UTC()

	resetMu.Lock()
	entry, ok := resetTokens[hash]
	if ok {
		delete(resetTokens, hash)
	}
	resetMu.Unlock()

	if !ok {
		if remote, found := cache.GetJSON[passwordResetEntry](context.Background(), resetTokenKey(hash)); found {
			entry = remote
			ok = true
		}
	}
	cache.InvalidateKeys(context.Background(), resetTokenKey(hash))

	if !ok || entry.Role != expectedRole || now.After(entry.ExpiresAt) || entry.UserID == 0 {
		return 0, ErrInvalidResetToken
	}
	return entry.UserID, nil
}
