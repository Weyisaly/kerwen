package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

// HashPassword hashes a plain-text password with bcrypt.
// The hashed value is what gets stored in the database — never the plain text.
func HashPassword(plain string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(plain), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// CheckPassword compares a plain-text password against a bcrypt hash.
// Returns true only when they match.
func CheckPassword(plain, hashed string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hashed), []byte(plain))
	return err == nil
}

var (
	dummyOnce sync.Once
	dummyHash string
)

// CheckPasswordOrDummy spends the same bcrypt comparison when the account is
// missing, so a login failure does not reveal whether the account exists.
func CheckPasswordOrDummy(plain, hashed string, found bool) bool {
	dummyOnce.Do(func() {
		sum, err := bcrypt.GenerateFromPassword([]byte("caravan-uniform-check"), bcryptCost)
		if err != nil {
			dummyHash = "$2a$12$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ012"
			return
		}
		dummyHash = string(sum)
	})
	target := hashed
	if !found || !strings.HasPrefix(hashed, "$2") {
		target = dummyHash
		found = false
	}
	ok := bcrypt.CompareHashAndPassword([]byte(target), []byte(plain)) == nil
	return found && ok
}

// HashToken produces a SHA-256 hex digest of a raw token string.
// Used to store refresh tokens and reset tokens in the database without
// exposing the raw value — if the DB is compromised, tokens cannot be reused.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// GenerateSecureToken creates a cryptographically random 32-byte hex token.
// Used for password reset tokens.
func GenerateSecureToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
