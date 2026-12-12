package cron

import (
	"caravan/shared/pkg/models/vendors"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobPayoutProcessor auto-processes approved payouts.
var JobPayoutProcessor = &Job{
	Name:     "payout_processor",
	Interval: 24 * time.Hour,
	Enabled:  true,
	Fn:       runPayoutProcessor,
}

func runPayoutProcessor(db *gorm.DB) error {
	now := time.Now().UTC()

	// Find pending payouts older than 24 hours for auto-processing
	var payouts []vendors.VendorPayout
	if err := db.Where("status = ? AND requested_at < ?",
		vendors.VendorPayoutPending, now.Add(-24*time.Hour)).Find(&payouts).Error; err != nil {
		return err
	}

	for i := range payouts {
		p := &payouts[i]

		// Simulate payout processing - in production this would integrate with
		// a payment gateway or bank API
		tx := db.Begin()

		if err := tx.Model(p).Updates(map[string]any{
			"status":       vendors.VendorPayoutProcessing,
			"processed_at": &now,
		}).Error; err != nil {
			tx.Rollback()
			log.Printf("payout_processor: failed to process payout %d: %v", p.ID, err)
			continue
		}

		// Simulate successful transfer (in production, verify with payment provider)
		if err := tx.Model(p).Updates(map[string]any{
			"status":       vendors.VendorPayoutCompleted,
			"completed_at": &now,
		}).Error; err != nil {
			tx.Rollback()
			log.Printf("payout_processor: failed to complete payout %d: %v", p.ID, err)
			continue
		}

		// Move linked earnings to PAID
		if err := tx.Model(&vendors.VendorEarning{}).
			Where("payout_id = ? AND status = ?", p.ID, vendors.VendorEarningPayable).
			Updates(map[string]any{"status": vendors.VendorEarningPaid}).Error; err != nil {
			tx.Rollback()
			log.Printf("payout_processor: failed to update earnings for payout %d: %v", p.ID, err)
			continue
		}

		if err := tx.Commit().Error; err != nil {
			log.Printf("payout_processor: commit failed for payout %d: %v", p.ID, err)
			continue
		}

		log.Printf("payout_processor: payout %d (%.2f %s) completed for business %d",
			p.ID, p.NetAmount, p.CurrencyCode, p.BusinessID)
	}

	if len(payouts) > 0 {
		log.Printf("payout_processor: processed %d payout(s)", len(payouts))
	}
	return nil
}
