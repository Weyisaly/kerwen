package logistics

import (
	"time"

	"gorm.io/gorm"
)

// ShiftStatus defines the status of a driver shift.
type ShiftStatus string

const (
	ShiftStatusScheduled ShiftStatus = "SCHEDULED"
	ShiftStatusActive    ShiftStatus = "ACTIVE"
	ShiftStatusCompleted ShiftStatus = "COMPLETED"
	ShiftStatusMissed    ShiftStatus = "MISSED"
	ShiftStatusCancelled ShiftStatus = "CANCELLED"
)

// DriverShift represents a work shift for a delivery driver.
type DriverShift struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	DriverID  uint  `json:"driver_id" form:"driver_id" gorm:"index;not null"`
	VehicleID *uint `json:"vehicle_id,omitempty" form:"vehicle_id" gorm:"index"`
	ZoneID    *uint `json:"zone_id,omitempty" form:"zone_id" gorm:"index"`

	StartTime    time.Time `json:"start_time" form:"start_time" gorm:"index;not null"`
	EndTime      time.Time `json:"end_time" form:"end_time" gorm:"index;not null"`
	BreakMinutes int       `json:"break_minutes" form:"break_minutes" gorm:"default:60"`

	Status ShiftStatus `json:"status" form:"status" gorm:"size:24;default:'SCHEDULED';index"`

	AssignedDeliveries  int `json:"assigned_deliveries" form:"assigned_deliveries" gorm:"default:0"`
	CompletedDeliveries int `json:"completed_deliveries" form:"completed_deliveries" gorm:"default:0"`
	FailedDeliveries    int `json:"failed_deliveries" form:"failed_deliveries" gorm:"default:0"`

	OvertimeMinutes int `json:"overtime_minutes" form:"overtime_minutes" gorm:"default:0"`

	TotalDistanceKm float64 `json:"total_distance_km" form:"total_distance_km" gorm:"type:decimal(10,2);default:0"`
	TotalEarnings   float64 `json:"total_earnings" form:"total_earnings" gorm:"type:decimal(14,2);default:0"`

	StartLatitude  float64 `json:"start_latitude,omitempty" form:"start_latitude"`
	StartLongitude float64 `json:"start_longitude,omitempty" form:"start_longitude"`
	StartAddress   string  `json:"start_address,omitempty" form:"start_address" gorm:"size:255"`

	EndLatitude  float64 `json:"end_latitude,omitempty" form:"end_latitude"`
	EndLongitude float64 `json:"end_longitude,omitempty" form:"end_longitude"`
	EndAddress   string  `json:"end_address,omitempty" form:"end_address" gorm:"size:255"`

	Notes string `json:"notes,omitempty" form:"notes" gorm:"size:500"`

	// Relations (for preloading)
	Driver  *interface{} `json:"-" gorm:"foreignKey:DriverID;references:ID"`
	Vehicle *interface{} `json:"-" gorm:"foreignKey:VehicleID;references:ID"`
	Zone    *interface{} `json:"-" gorm:"foreignKey:ZoneID;references:ID"`
}

// TableName returns the table name for the DriverShift model.
func (DriverShift) TableName() string {
	return "driver_shifts"
}

// DurationMinutes returns the total shift duration in minutes.
func (s *DriverShift) DurationMinutes() int {
	return int(s.EndTime.Sub(s.StartTime).Minutes())
}

// WorkingMinutes returns the working minutes excluding break.
func (s *DriverShift) WorkingMinutes() int {
	return s.DurationMinutes() - s.BreakMinutes
}

// IsActive checks if shift is currently active.
func (s *DriverShift) IsActive() bool {
	now := time.Now()
	return s.Status == ShiftStatusActive && now.After(s.StartTime) && now.Before(s.EndTime)
}

// IsOvertime checks if shift has overtime.
func (s *DriverShift) IsOvertime() bool {
	// Assuming standard 8-hour shift = 480 minutes
	standardMinutes := 480
	return s.WorkingMinutes() > standardMinutes
}

// CompletionRate returns the delivery completion rate percentage.
func (s *DriverShift) CompletionRate() float64 {
	if s.AssignedDeliveries == 0 {
		return 0
	}
	return float64(s.CompletedDeliveries) / float64(s.AssignedDeliveries) * 100
}

// EarningsPerDelivery returns average earnings per delivery.
func (s *DriverShift) EarningsPerDelivery() float64 {
	if s.CompletedDeliveries == 0 {
		return 0
	}
	return s.TotalEarnings / float64(s.CompletedDeliveries)
}

// EarningsPerKm returns earnings per kilometer.
func (s *DriverShift) EarningsPerKm() float64 {
	if s.TotalDistanceKm == 0 {
		return 0
	}
	return s.TotalEarnings / s.TotalDistanceKm
}
