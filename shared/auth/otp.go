package auth

import (
	"caravan/shared/pkg/abuse"
	"caravan/shared/pkg/models/system"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"gorm.io/gorm"
)

var (
	ErrOTPRateLimited     = errors.New("too many otp requests, please try again later")
	ErrOTPInvalidOrExpiry = errors.New("invalid or expired otp code")

	otpSendLimiter   = abuse.New()
	otpVerifyLimiter = abuse.New()
)

// OTPRateLimitError wraps ErrOTPRateLimited with a retry-after duration.
type OTPRateLimitError struct {
	RetryAfter time.Duration
}

func (e *OTPRateLimitError) Error() string {
	return ErrOTPRateLimited.Error()
}

func (e *OTPRateLimitError) Unwrap() error {
	return ErrOTPRateLimited
}

// GenerateOTPCode generates a cryptographically random 6-digit numeric OTP code.
func GenerateOTPCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", fmt.Errorf("generate otp: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// SendOTP enforces per-phone rate limiting, invalidates previous OTPs for the same
// phone/purpose/entityType, and persists a new system.ActiveOTP record.
func SendOTP(db *gorm.DB, phone, purpose, entityType string, entityID *uint, ttl time.Duration) (string, error) {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return "", errors.New("phone number is required")
	}
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}

	rateKey := fmt.Sprintf("otp:send:%s:%s:%s", entityType, purpose, phone)
	if allowed, retry := otpSendLimiter.Allow(rateKey, 5, 10*time.Minute); !allowed {
		return "", &OTPRateLimitError{RetryAfter: retry}
	}

	code, err := GenerateOTPCode()
	if err != nil {
		return "", err
	}

	now := time.Now().UTC()
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("phone_number = ? AND purpose = ? AND entity_type = ?", phone, purpose, entityType).
			Delete(&system.ActiveOTP{}).Error; err != nil {
			return err
		}
		record := system.ActiveOTP{
			PhoneNumber: phone,
			Code:        code,
			Purpose:     purpose,
			EntityType:  entityType,
			EntityID:    entityID,
			ExpiresAt:   now.Add(ttl),
		}
		return tx.Create(&record).Error
	})
	if err != nil {
		return "", err
	}
	return code, nil
}

// VerifyOTP enforces per-phone verification rate limiting, checks the latest unexpired
// system.ActiveOTP record using constant-time comparison, and deletes it on success.
func VerifyOTP(db *gorm.DB, phone, code, purpose, entityType string) (*system.ActiveOTP, error) {
	phone = strings.TrimSpace(phone)
	code = strings.TrimSpace(code)
	if phone == "" || code == "" {
		return nil, ErrOTPInvalidOrExpiry
	}

	rateKey := fmt.Sprintf("otp:verify:%s:%s:%s", entityType, purpose, phone)
	if allowed, retry := otpVerifyLimiter.Allow(rateKey, 5, 10*time.Minute); !allowed {
		return nil, &OTPRateLimitError{RetryAfter: retry}
	}

	var record system.ActiveOTP
	err := db.Where(
		"phone_number = ? AND purpose = ? AND entity_type = ? AND expires_at > ?",
		phone, purpose, entityType, time.Now().UTC(),
	).Order("id DESC").First(&record).Error
	if err != nil {
		return nil, ErrOTPInvalidOrExpiry
	}

	if subtle.ConstantTimeCompare([]byte(record.Code), []byte(code)) != 1 {
		return nil, ErrOTPInvalidOrExpiry
	}

	_ = db.Where("phone_number = ? AND purpose = ? AND entity_type = ?", phone, purpose, entityType).
		Delete(&system.ActiveOTP{}).Error

	return &record, nil
}
