package cron

import (
	"caravan/shared/pkg/models/subscriptions"
	"caravan/shared/pkg/models/users"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobSubscriptionExpiry checks daily for expired subscriptions and marks them.
var JobSubscriptionExpiry = &Job{
	Name:     "subscription_expiry",
	Interval: 24 * time.Hour,
	Enabled:  true,
	Fn:       runSubscriptionExpiry,
}

func runSubscriptionExpiry(db *gorm.DB) error {
	now := time.Now().UTC()

	// Find active/trial subscriptions that have expired
	var expired []subscriptions.BusinessSubscription
	if err := db.Where("status IN ? AND end_date < ?",
		[]subscriptions.SubscriptionStatus{
			subscriptions.StatusActive,
			subscriptions.StatusTrial,
		}, now).Find(&expired).Error; err != nil {
		return err
	}

	for i := range expired {
		s := &expired[i]
		tx := db.Begin()

		// Mark subscription as expired
		if err := tx.Model(s).Updates(map[string]any{
			"status":     subscriptions.StatusExpired,
			"auto_renew": false,
		}).Error; err != nil {
			tx.Rollback()
			log.Printf("subscription_expiry: failed to update subscription %d: %v", s.ID, err)
			continue
		}

		// Suspend linked business account if not already suspended/blocked
		if err := tx.Model(&users.BusinessAccount{}).
			Where("id = ? AND status NOT IN ?", s.BusinessID,
				[]users.BusinessStatus{
					users.BusinessStatusSuspended,
					users.BusinessStatusBlocked,
					users.BusinessStatusInactive,
				}).
			Updates(map[string]any{
				"status": users.BusinessStatusSuspended,
			}).Error; err != nil {
			tx.Rollback()
			log.Printf("subscription_expiry: failed to suspend business %d: %v", s.BusinessID, err)
			continue
		}

		if err := tx.Commit().Error; err != nil {
			log.Printf("subscription_expiry: commit failed for subscription %d: %v", s.ID, err)
			continue
		}

		log.Printf("subscription_expiry: subscription %d (business %d) marked EXPIRED", s.ID, s.BusinessID)
	}

	if len(expired) > 0 {
		log.Printf("subscription_expiry: processed %d expired subscription(s)", len(expired))
	}
	return nil
}
