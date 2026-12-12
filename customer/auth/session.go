package auth

import (
	"caravan/pkg/cache"
	"context"
	"fmt"
	"sync"
	"time"
)

var (
	revokedMu     sync.RWMutex
	revokedBefore = make(map[string]int64)
)

func revocationKey(role string, userID uint) string {
	return fmt.Sprintf("auth:revoked_before:%s:%d", role, userID)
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
