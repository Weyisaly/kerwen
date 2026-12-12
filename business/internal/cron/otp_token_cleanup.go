package cron

import (
	"caravan/shared/pkg/models/system"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobOTPTokenCleanup removes expired OTPs and revoked sessions.
var JobOTPTokenCleanup = &Job{
	Name:     "otp_token_cleanup",
	Interval: 1 * time.Hour,
	Enabled:  true,
	Fn:       runOTPTokenCleanup,
}

func runOTPTokenCleanup(db *gorm.DB) error {
	now := time.Now().UTC()

	// Delete expired OTPs
	var otpResult int64
	db.Model(&system.ActiveOTP{}).
		Where("expires_at < ?", now).
		Delete(&system.ActiveOTP{}).
		Scan(&otpResult)

	// Delete revoked OTPs older than 7 days
	revokedCutoff := now.Add(-7 * 24 * time.Hour)
	db.Model(&system.ActiveOTP{}).
		Where("used_at IS NOT NULL AND used_at < ?", revokedCutoff).
		Delete(&system.ActiveOTP{})

	if otpResult > 0 {
		log.Printf("otp_token_cleanup: deleted %d expired OTP(s)", otpResult)
	}
	return nil
}
