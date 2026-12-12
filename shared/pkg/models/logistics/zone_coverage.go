package logistics

import (
	"fmt"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ZoneCoverageRole defines the role of a driver in a zone.
type ZoneCoverageRole string

const (
	ZoneCoverageRolePrimary   ZoneCoverageRole = "PRIMARY"
	ZoneCoverageRoleBackup    ZoneCoverageRole = "BACKUP"
	ZoneCoverageRoleOnDemand  ZoneCoverageRole = "ON_DEMAND"
	ZoneCoverageRoleExclusive ZoneCoverageRole = "EXCLUSIVE"
)

// ZoneCoverageStatus defines the status of a zone coverage assignment.
type ZoneCoverageStatus string

const (
	ZoneCoverageStatusActive    ZoneCoverageStatus = "ACTIVE"
	ZoneCoverageStatusInactive  ZoneCoverageStatus = "INACTIVE"
	ZoneCoverageStatusPending   ZoneCoverageStatus = "PENDING"
	ZoneCoverageStatusSuspended ZoneCoverageStatus = "SUSPENDED"
)

// DeliveryZoneCoverage represents a driver's coverage assignment for a delivery zone.
type DeliveryZoneCoverage struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	DriverID uint `json:"driver_id" form:"driver_id" gorm:"index;not null"`
	ZoneID   uint `json:"zone_id" form:"zone_id" gorm:"index;not null"`

	Role   ZoneCoverageRole   `json:"role" form:"role" gorm:"size:24;default:'ON_DEMAND';index"`
	Status ZoneCoverageStatus `json:"status" form:"status" gorm:"size:24;default:'PENDING';index"`

	// Capacity limits
	MaxConcurrentDeliveries int `json:"max_concurrent_deliveries" form:"max_concurrent_deliveries" gorm:"default:5"`
	CurrentDeliveries       int `json:"current_deliveries" gorm:"default:0"`

	// Priority for dispatch (higher = preferred)
	Priority int `json:"priority" form:"priority" gorm:"default:0"`

	// Availability schedule
	AvailabilitySchedule datatypes.JSONType[WeeklySchedule] `json:"availability_schedule" gorm:"type:jsonb"`

	// Performance metrics (updated periodically)
	AvgResponseTimeMinutes float64 `json:"avg_response_time_minutes" gorm:"type:decimal(8,2);default:0"`
	CompletionRate         float64 `json:"completion_rate" gorm:"type:decimal(5,2);default:0"` // 0-100
	AvgRating              float64 `json:"avg_rating" gorm:"type:decimal(3,2);default:0"`

	// Validity
	ValidFrom *time.Time `json:"valid_from,omitempty" form:"valid_from" gorm:"index"`
	ValidTo   *time.Time `json:"valid_to,omitempty" form:"valid_to" gorm:"index"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relations
	Driver *interface{} `json:"-" gorm:"foreignKey:DriverID;references:ID"`
	Zone   *interface{} `json:"-" gorm:"foreignKey:ZoneID;references:ID"`
}

// WeeklySchedule defines driver availability for each day of the week.
type WeeklySchedule map[string]DaySchedule // Keys: "monday", "tuesday", etc.

type DaySchedule struct {
	Enabled       bool          `json:"enabled"`
	StartTime     string        `json:"start_time"` // HH:MM format
	EndTime       string        `json:"end_time"`   // HH:MM format
	Breaks        []BreakPeriod `json:"breaks,omitempty"`
	MaxDeliveries int           `json:"max_deliveries,omitempty"` // Override for specific day
}

type BreakPeriod struct {
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Reason    string `json:"reason,omitempty"`
}

// TableName returns the table name.
func (DeliveryZoneCoverage) TableName() string {
	return "delivery_zone_coverages"
}

// IsActive checks if coverage is currently active and valid.
func (c *DeliveryZoneCoverage) IsActive() bool {
	if c.Status != ZoneCoverageStatusActive {
		return false
	}
	now := time.Now()
	if c.ValidFrom != nil && now.Before(*c.ValidFrom) {
		return false
	}
	if c.ValidTo != nil && now.After(*c.ValidTo) {
		return false
	}
	return true
}

// IsAvailableNow checks if driver is available in this zone right now.
func (c *DeliveryZoneCoverage) IsAvailableNow(timezone string) bool {
	if !c.IsActive() {
		return false
	}

	if c.CurrentDeliveries >= c.MaxConcurrentDeliveries {
		return false
	}

	scheduleData := c.AvailabilitySchedule.Data()
	if scheduleData == nil {
		return true // No schedule = always available
	}

	now := time.Now()
	if timezone != "" {
		if loc, err := time.LoadLocation(timezone); err == nil {
			now = now.In(loc)
		}
	}

	weekday := now.Weekday().String()
	daySchedule, ok := scheduleData[weekday]
	if !ok || !daySchedule.Enabled {
		return false
	}

	// Check if current time is within schedule
	currentMinutes := now.Hour()*60 + now.Minute()
	startMinutes := parseTimeToMinutes(daySchedule.StartTime)
	endMinutes := parseTimeToMinutes(daySchedule.EndTime)

	if currentMinutes < startMinutes || currentMinutes >= endMinutes {
		return false
	}

	// Check breaks
	for _, br := range daySchedule.Breaks {
		breakStart := parseTimeToMinutes(br.StartTime)
		breakEnd := parseTimeToMinutes(br.EndTime)
		if currentMinutes >= breakStart && currentMinutes < breakEnd {
			return false
		}
	}

	return true
}

// CanAcceptDelivery checks if driver can accept a new delivery.
func (c *DeliveryZoneCoverage) CanAcceptDelivery() bool {
	return c.IsActive() && c.CurrentDeliveries < c.MaxConcurrentDeliveries
}

// IncrementDeliveries increments the current delivery count.
func (c *DeliveryZoneCoverage) IncrementDeliveries() {
	c.CurrentDeliveries++
}

// DecrementDeliveries decrements the current delivery count.
func (c *DeliveryZoneCoverage) DecrementDeliveries() {
	if c.CurrentDeliveries > 0 {
		c.CurrentDeliveries--
	}
}

// UpdatePerformanceMetrics updates performance metrics after a delivery.
func (c *DeliveryZoneCoverage) UpdatePerformanceMetrics(completed bool, responseTimeMinutes float64, rating *float64) {
	if completed {
		// Update completion rate (simple moving average)
		c.CompletionRate = (c.CompletionRate * 0.9) + 10
	} else {
		c.CompletionRate = c.CompletionRate * 0.9
	}

	if responseTimeMinutes > 0 {
		if c.AvgResponseTimeMinutes == 0 {
			c.AvgResponseTimeMinutes = responseTimeMinutes
		} else {
			c.AvgResponseTimeMinutes = (c.AvgResponseTimeMinutes * 0.8) + (responseTimeMinutes * 0.2)
		}
	}

	if rating != nil {
		if c.AvgRating == 0 {
			c.AvgRating = *rating
		} else {
			c.AvgRating = (c.AvgRating * 0.9) + (*rating * 0.1)
		}
	}
}

func parseTimeToMinutes(timeStr string) int {
	// Parse HH:MM format
	h := 0
	m := 0
	if len(timeStr) >= 5 {
		if _, err := fmt.Sscanf(timeStr, "%d:%d", &h, &m); err == nil {
			return h*60 + m
		}
	}
	return 0
}
