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
	archiveResult := db.Model(&notifications.Notification{}).
		Where("created_at < ? AND is_archived = ?", archiveCutoff, false).
		Update("is_archived", true)
	if archiveResult.Error != nil {
		return archiveResult.Error
	}

	// Delete read notifications older than 30 days
	deleteResult := db.Model(&notifications.Notification{}).
		Where("is_read = ? AND created_at < ?", true, deleteCutoff).
		Delete(&notifications.Notification{})
	if deleteResult.Error != nil {
		return deleteResult.Error
	}

	if deleteResult.RowsAffected > 0 || archiveResult.RowsAffected > 0 {
		log.Printf("notification_cleanup: archived %d and deleted %d old notification(s)", archiveResult.RowsAffected, deleteResult.RowsAffected)
	}
	return nil
}
