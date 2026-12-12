package delivery_agent

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ShiftStatus defines the status of a delivery agent shift
type ShiftStatus string

const (
	ShiftStatusActive    ShiftStatus = "active"
	ShiftStatusCompleted ShiftStatus = "completed"
	ShiftStatusMissed    ShiftStatus = "missed"
	ShiftStatusCancelled ShiftStatus = "cancelled"
)

// DeliveryAgentShift represents a work shift for a delivery agent
type DeliveryAgentShift struct {
	gorm.Model

	DeliveryAgentID uint `json:"delivery_agent_id" form:"delivery_agent_id" gorm:"index;not null"`

	StartedAt time.Time  `json:"started_at" form:"started_at" gorm:"index;not null"`
	EndedAt   *time.Time `json:"ended_at,omitempty" form:"ended_at" gorm:"index"`

	StartedLat float64 `json:"started_lat" form:"started_lat"`
	StartedLng float64 `json:"started_lng" form:"started_lng"`
	EndedLat   float64 `json:"ended_lat,omitempty" form:"ended_lat"`
	EndedLng   float64 `json:"ended_lng,omitempty" form:"ended_lng"`

	TotalDeliveries int     `json:"total_deliveries" form:"total_deliveries" gorm:"default:0"`
	TotalEarnings   float64 `json:"total_earnings" form:"total_earnings" gorm:"type:decimal(14,2);default:0"`
	TotalDistanceKm float64 `json:"total_distance_km" form:"total_distance_km" gorm:"type:decimal(10,2);default:0"`

	Status       ShiftStatus `json:"status" form:"status" gorm:"size:24;default:'active';index"`
	BreakMinutes int         `json:"break_minutes" form:"break_minutes" gorm:"default:0"`

	Notes string `json:"notes,omitempty" form:"notes" gorm:"size:500"`

	// Relations
	DeliveryAgent *DeliveryAgent `json:"-" gorm:"foreignKey:DeliveryAgentID;references:ID"`
}

// TableName returns the table name
func (DeliveryAgentShift) TableName() string {
	return "delivery_agent_shifts"
}

// DurationMinutes returns the shift duration in minutes
func (s *DeliveryAgentShift) DurationMinutes() int {
	end := s.EndedAt
	if end == nil {
		now := time.Now()
		end = &now
	}
	return int(end.Sub(s.StartedAt).Minutes())
}

// WorkingMinutes returns working minutes excluding break
func (s *DeliveryAgentShift) WorkingMinutes() int {
	return s.DurationMinutes() - s.BreakMinutes
}

// IsActive checks if shift is currently active
func (s *DeliveryAgentShift) IsActive() bool {
	return s.Status == ShiftStatusActive && s.EndedAt == nil
}

// EarningsPerDelivery returns average earnings per delivery
func (s *DeliveryAgentShift) EarningsPerDelivery() float64 {
	if s.TotalDeliveries == 0 {
		return 0
	}
	return s.TotalEarnings / float64(s.TotalDeliveries)
}

// EarningsPerHour returns earnings per hour
func (s *DeliveryAgentShift) EarningsPerHour() float64 {
	workingHours := float64(s.WorkingMinutes()) / 60.0
	if workingHours == 0 {
		return 0
	}
	return s.TotalEarnings / workingHours
}