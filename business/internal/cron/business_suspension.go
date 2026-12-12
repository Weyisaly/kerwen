package cron

import (
	"caravan/shared/pkg/models/users"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobBusinessSuspension suspends inactive businesses monthly.
var JobBusinessSuspension = &Job{
	Name:     "business_suspension",
	Interval: 24 * time.Hour * 30, // monthly
	Enabled:  true,
	Fn:       runBusinessSuspension,
}

func runBusinessSuspension(db *gorm.DB) error {
	now := time.Now().UTC()
	inactiveMonths := 6 // Configurable via env

	cutoff := now.AddDate(0, -inactiveMonths, 0)

	// Find businesses with no recent orders and no active subscription
	var businessIDs []uint
	err := db.Table("business_accounts ba").
		Select("ba.id").
		Where("ba.status = ? AND ba.deleted_at IS NULL", "ACTIVE").
		Where("ba.id NOT IN (SELECT DISTINCT business_id FROM orders WHERE created_at > ?)", cutoff).
		Where("ba.id NOT IN (SELECT business_id FROM business_subscriptions WHERE status = ?)", "ACTIVE").
		Pluck("id", &businessIDs).Error
	if err != nil {
		return err
	}

	for _, bizID := range businessIDs {
		if err := db.Model(&users.BusinessAccount{}).
			Where("id = ?", bizID).
			Updates(map[string]any{
				"status": "INACTIVE",
			}).Error; err != nil {
			log.Printf("business_suspension: failed to suspend business %d: %v", bizID, err)
			continue
		}

		log.Printf("business_suspension: business %d suspended due to inactivity", bizID)
	}

	if len(businessIDs) > 0 {
		log.Printf("business_suspension: %d business(es) suspended due to inactivity", len(businessIDs))
	}
	return nil
}
