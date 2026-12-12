package cron

import (
	"caravan/shared/pkg/models/users"
	"log"
	"time"

	"gorm.io/gorm"
)

// JobDeliveryAgentShift auto-ends shifts that exceed max duration.
var JobDeliveryAgentShift = &Job{
	Name:     "delivery_agent_shift",
	Interval: 30 * time.Minute,
	Enabled:  true,
	Fn:       runDeliveryAgentShift,
}

func runDeliveryAgentShift(db *gorm.DB) error {
	now := time.Now().UTC()
	maxShiftHours := 12 // Configurable via env

	cutoff := now.Add(-time.Duration(maxShiftHours) * time.Hour)

	// Find agents on shift longer than max duration
	var agents []users.DeliveryAgent
	if err := db.Where("is_on_shift = ? AND last_shift_start IS NOT NULL AND last_shift_start <= ?",
		true, cutoff).Find(&agents).Error; err != nil {
		return err
	}

	for i := range agents {
		a := &agents[i]

		if err := db.Model(a).Updates(map[string]any{
			"is_on_shift":    false,
			"last_shift_end": &now,
		}).Error; err != nil {
			log.Printf("delivery_agent_shift: failed to end shift for agent %d: %v", a.ID, err)
			continue
		}

		log.Printf("delivery_agent_shift: agent %d (%s) shift auto-ended after %d hours",
			a.ID, a.Name, maxShiftHours)
	}

	if len(agents) > 0 {
		log.Printf("delivery_agent_shift: %d agent shift(s) auto-ended", len(agents))
	}
	return nil
}
