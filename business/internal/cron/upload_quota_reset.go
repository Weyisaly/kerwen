package cron

import (
	"caravan/shared/pkg/utils"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobUploadQuotaReset resets daily upload byte counters.
var JobUploadQuotaReset = &Job{
	Name:     "upload_quota_reset",
	Interval: 24 * time.Hour,
	Enabled:  true,
	Fn:       runUploadQuotaReset,
}

func runUploadQuotaReset(db *gorm.DB) error {
	// Reset in-memory daily upload quotas
	utils.ResetUploadQuota()
	log.Printf("upload_quota_reset: daily upload quotas reset")
	return nil
}
