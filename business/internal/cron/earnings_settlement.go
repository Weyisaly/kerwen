package cron

import (
	"caravan/shared/pkg/models/vendors"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobEarningsSettlement moves pending earnings to payable when payable_at is reached.
var JobEarningsSettlement = &Job{
	Name:     "earnings_settlement",
	Interval: 24 * time.Hour,
	Enabled:  true,
	Fn:       runEarningsSettlement,
}

func runEarningsSettlement(db *gorm.DB) error {
	now := time.Now().UTC()

	// Find pending earnings that are now payable
	var result struct {
		Updated int64
	}

	err := db.Model(&vendors.VendorEarning{}).
		Where("status = ? AND payable_at <= ?", vendors.VendorEarningPending, now).
		Updates(map[string]any{"status": vendors.VendorEarningPayable}).
		Scan(&result).Error
	if err != nil {
		return err
	}

	if result.Updated > 0 {
		log.Printf("earnings_settlement: %d earning(s) moved from PENDING to PAYABLE", result.Updated)
	}
	return nil
}
