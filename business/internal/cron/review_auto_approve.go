package cron

import (
	"caravan/shared/pkg/models/feedback"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobReviewAutoApprove auto-approves reviews after N days if no reports.
var JobReviewAutoApprove = &Job{
	Name:     "review_auto_approve",
	Interval: 24 * time.Hour,
	Enabled:  true,
	Fn:       runReviewAutoApprove,
}

func runReviewAutoApprove(db *gorm.DB) error {
	now := time.Now().UTC()
	autoApproveDays := 7 // Configurable via env

	cutoff := now.AddDate(0, 0, -autoApproveDays)

	// Auto-approve unreviewed reviews with no report reason
	var result int64
	db.Model(&feedback.Review{}).
		Where("is_approved = ? AND is_hidden = ? AND created_at <= ? AND (report_reason = '' OR report_reason IS NULL)",
			false, false, cutoff).
		Updates(map[string]any{"is_approved": true}).
		Scan(&result)

	if result > 0 {
		log.Printf("review_auto_approve: %d review(s) auto-approved", result)
	}
	return nil
}
