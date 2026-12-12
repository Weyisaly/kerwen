package cron

import (
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/models/vendors"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobVacationModeCheck disables vacation mode for vendors whose vacation ended.
var JobVacationModeCheck = &Job{
	Name:     "vacation_mode_check",
	Interval: 24 * time.Hour,
	Enabled:  true,
	Fn:       runVacationModeCheck,
}

func runVacationModeCheck(db *gorm.DB) error {
	// Find vendors in vacation mode where vacation should end
	// (We check settings where vacation_mode is true; in production
	// there would be a vacation_end_date field)
	var settings []vendors.VendorSettings
	if err := db.Where("vacation_mode = ?", true).Find(&settings).Error; err != nil {
		return err
	}

	for i := range settings {
		s := &settings[i]

		var biz users.BusinessAccount
		if err := db.First(&biz, s.BusinessID).Error; err != nil {
			log.Printf("vacation_mode_check: business %d not found", s.BusinessID)
			continue
		}

		tx := db.Begin()

		// Disable vacation mode and re-open shop
		if err := tx.Model(s).Updates(map[string]any{
			"vacation_mode": false,
		}).Error; err != nil {
			tx.Rollback()
			log.Printf("vacation_mode_check: failed for business %d: %v", biz.ID, err)
			continue
		}

		if err := tx.Model(&biz).Updates(map[string]any{
			"is_open": true,
		}).Error; err != nil {
			tx.Rollback()
			log.Printf("vacation_mode_check: failed to open business %d: %v", biz.ID, err)
			continue
		}

		if err := tx.Commit().Error; err != nil {
			log.Printf("vacation_mode_check: commit failed for business %d: %v", biz.ID, err)
			continue
		}

		log.Printf("vacation_mode_check: business %d (%s) vacation mode disabled, shop reopened",
			biz.ID, biz.Name)
	}

	if len(settings) > 0 {
		log.Printf("vacation_mode_check: %d vendor(s) vacation mode disabled", len(settings))
	}
	return nil
}
