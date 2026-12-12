package auth

import (
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims is the JWT payload embedded in both access and refresh tokens.
type Claims struct {
	UserID      uint     `json:"user_id"`
	UserRole    string   `json:"user_role"`
	VendorID    uint     `json:"vendor_id,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
	jwt.RegisteredClaims
}

// GenerateTokens is a convenience helper that generates both access and refresh tokens.
func GenerateTokens(userID uint, role string, vendorID uint, permissions []string) (string, string, error) {
	access, err := GenerateAccessTokenWithMeta(userID, role, vendorID, permissions)
	if err != nil {
		return "", "", err
	}
	refresh, err := GenerateRefreshToken(userID, role)
	if err != nil {
		return "", "", err
	}
	return access, refresh, nil
}

// GenerateAccessToken creates a short-lived signed JWT for the given user.
func GenerateAccessToken(userID uint, role string) (string, error) {
	return GenerateAccessTokenWithMeta(userID, role, 0, nil)
}

// GenerateAccessTokenWithMeta embeds optional vendor + permission claims (staff).
func GenerateAccessTokenWithMeta(userID uint, role string, vendorID uint, permissions []string) (string, error) {
	secret, err := signingKey("JWT_ACCESS_SECRET")
	if err != nil {
		return "", err
	}
	expiry := AccessExpiry()

	claims := Claims{
		UserID:      userID,
		UserRole:    role,
		VendorID:    vendorID,
		Permissions: permissions,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(expiry)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   strconv.Itoa(int(userID)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(secret)
}

// GenerateRefreshToken creates a long-lived signed JWT for the given user.
func GenerateRefreshToken(userID uint, role string) (string, error) {
	secret, err := signingKey("JWT_REFRESH_SECRET")
	if err != nil {
		return "", err
	}
	days, _ := strconv.Atoi(os.Getenv("JWT_REFRESH_EXPIRY_DAYS"))
	if days == 0 {
		days = 7
	}

	claims := Claims{
		UserID:   userID,
		UserRole: role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(days) * 24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   strconv.Itoa(int(userID)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(secret)
}

// ValidateAccessToken parses and validates an access token, returning its claims.
func ValidateAccessToken(tokenStr string) (*Claims, error) {
	return parseToken(tokenStr, os.Getenv("JWT_ACCESS_SECRET"))
}

// ValidateRefreshToken parses and validates a refresh token, returning its claims.
func ValidateRefreshToken(tokenStr string) (*Claims, error) {
	return parseToken(tokenStr, os.Getenv("JWT_REFRESH_SECRET"))
}

// AccessExpiry returns the access token lifetime based on env config.
func AccessExpiry() time.Duration {
	minutes, _ := strconv.Atoi(os.Getenv("JWT_ACCESS_EXPIRY_MINUTES"))
	if minutes == 0 {
		minutes = 15
	}
	return time.Duration(minutes) * time.Minute
}

// AccessExpirySeconds returns access token TTL in seconds (for client responses).
func AccessExpirySeconds() int64 {
	return int64(AccessExpiry() / time.Second)
}

// RefreshExpiry returns the refresh token expiry duration based on env config.
func RefreshExpiry() time.Duration {
	days, _ := strconv.Atoi(os.Getenv("JWT_REFRESH_EXPIRY_DAYS"))
	if days == 0 {
		days = 7
	}
	return time.Duration(days) * 24 * time.Hour
}

// parseToken is the shared parsing logic for both token kinds.
func signingKey(envName string) ([]byte, error) {
	secret := os.Getenv(envName)
	if secret == "" {
		return nil, errors.New("jwt secret is not configured")
	}
	return []byte(secret), nil
}

func parseToken(tokenStr, secret string) (*Claims, error) {
	if secret == "" {
		return nil, errors.New("jwt secret is not configured")
	}
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}
