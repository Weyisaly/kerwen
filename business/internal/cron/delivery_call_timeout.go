package cron

import (
	"caravan/shared/pkg/models/delivery"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobDeliveryCallTimeout cancels unassigned delivery calls older than N hours.
var JobDeliveryCallTimeout = &Job{
	Name:     "delivery_call_timeout",
	Interval: 15 * time.Minute,
	Enabled:  true,
	Fn:       runDeliveryCallTimeout,
}

func runDeliveryCallTimeout(db *gorm.DB) error {
	timeoutHours := 24 // Configurable via env

	cutoff := time.Now().UTC().Add(-time.Duration(timeoutHours) * time.Hour)

	// Find available calls without a driver, older than cutoff
	var calls []delivery.DeliveryCall
	if err := db.Where("status = ? AND driver_id IS NULL AND created_at <= ?",
		delivery.DeliveryCallStatusAvailable, cutoff).Find(&calls).Error; err != nil {
		return err
	}

	for i := range calls {
		c := &calls[i]

		if err := db.Model(c).Updates(map[string]any{
			"status": delivery.DeliveryCallStatusCancelled,
		}).Error; err != nil {
			log.Printf("delivery_call_timeout: failed to cancel call %s: %v", c.Code, err)
			continue
		}

		log.Printf("delivery_call_timeout: call %s auto-cancelled (no driver assigned)", c.Code)
	}

	if len(calls) > 0 {
		log.Printf("delivery_call_timeout: %d call(s) auto-cancelled", len(calls))
	}
	return nil
}
