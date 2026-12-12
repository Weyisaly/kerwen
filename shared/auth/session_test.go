package auth

import (
	"testing"
	"time"
)

func TestGenerateOTPCode(t *testing.T) {
	code, err := GenerateOTPCode()
	if err != nil {
		t.Fatalf("GenerateOTPCode() error: %v", err)
	}
	if len(code) != 6 {
		t.Fatalf("expected 6-digit code, got %q", code)
	}
	for _, ch := range code {
		if ch < '0' || ch > '9' {
			t.Fatalf("expected numeric OTP, got %q", code)
		}
	}
}

func TestTokenRevocation(t *testing.T) {
	before := time.Now().UTC().Add(-1 * time.Second)
	RevokeUserTokens("user", 101)
	if !IsTokenRevoked("user", 101, before) {
		t.Fatalf("expected token issued before revocation to be revoked")
	}
	after := time.Now().UTC().Add(1 * time.Second)
	if IsTokenRevoked("user", 101, after) {
		t.Fatalf("expected token issued after revocation to remain valid")
	}
}
