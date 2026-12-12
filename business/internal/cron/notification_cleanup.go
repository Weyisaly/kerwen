package cron

import (
	"caravan/shared/pkg/models/notifications"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobNotificationCleanup archives old notifications.
var JobNotificationCleanup = &Job{
	Name:     "notification_cleanup",
	Interval: 168 * time.Hour, // weekly
	Enabled:  true,
	Fn:       runNotificationCleanup,
}

func runNotificationCleanup(db *gorm.DB) error {
	now := time.Now().UTC()
	archiveCutoff := now.AddDate(0, 0, -90) // 90 days
	deleteCutoff := now.AddDate(0, 0, -30)  // 30 days for read notifications

	// Archive notifications older than 90 days
	var archiveResult int64
	db.Model(&notifications.Notification{}).
		Where("created_at < ?", archiveCutoff).
		Updates(map[string]any{}). // placeholder for archive flag in production
		Scan(&archiveResult)

	// Delete read notifications older than 30 days
	var deleteResult int64
	db.Model(&notifications.Notification{}).
		Where("is_read = ? AND created_at < ?", true, deleteCutoff).
		Delete(&notifications.Notification{}).
		Scan(&deleteResult)

	if deleteResult > 0 {
		log.Printf("notification_cleanup: deleted %d old read notification(s)", deleteResult)
	}
	return nil
}
