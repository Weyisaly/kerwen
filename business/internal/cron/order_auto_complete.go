package cron

import (
	"caravan/shared/pkg/models/orders"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobOrderAutoComplete auto-completes delivered orders after N days.
var JobOrderAutoComplete = &Job{
	Name:     "order_auto_complete",
	Interval: 24 * time.Hour,
	Enabled:  true,
	Fn:       runOrderAutoComplete,
}

func runOrderAutoComplete(db *gorm.DB) error {
	autoCompleteDays := 7 // Configurable via env in production

	cutoff := time.Now().UTC().AddDate(0, 0, -autoCompleteDays)

	// Find delivered orders older than cutoff
	var orderList []orders.Order
	if err := db.Where("status = ? AND completed_at IS NOT NULL AND completed_at <= ?",
		orders.StatusDelivered, cutoff).Find(&orderList).Error; err != nil {
		return err
	}

	for i := range orderList {
		o := &orderList[i]

		tx := db.Begin()

		if err := tx.Model(o).Updates(map[string]any{
			"status": orders.StatusCompleted,
		}).Error; err != nil {
			tx.Rollback()
			log.Printf("order_auto_complete: failed to complete order %s: %v", o.Code, err)
			continue
		}

		log.Printf("order_auto_complete: order %s (business %d) auto-completed", o.Code, o.BusinessID)

		if err := tx.Commit().Error; err != nil {
			log.Printf("order_auto_complete: commit failed for order %s: %v", o.Code, err)
			continue
		}
	}

	if len(orderList) > 0 {
		log.Printf("order_auto_complete: %d order(s) auto-completed", len(orderList))
	}
	return nil
}
