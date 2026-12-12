package logistics

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// RouteStatus defines the status of a delivery route.
type RouteStatus string

const (
	RouteStatusPlanned   RouteStatus = "PLANNED"
	RouteStatusActive    RouteStatus = "ACTIVE"
	RouteStatusCompleted RouteStatus = "COMPLETED"
	RouteStatusCancelled RouteStatus = "CANCELLED"
)

// RouteStopStatus defines the status of a route stop.
type RouteStopStatus string

const (
	RouteStopStatusPending   RouteStopStatus = "PENDING"
	RouteStopStatusArrived   RouteStopStatus = "ARRIVED"
	RouteStopStatusCompleted RouteStopStatus = "COMPLETED"
	RouteStopStatusSkipped   RouteStopStatus = "SKIPPED"
	RouteStopStatusFailed    RouteStopStatus = "FAILED"
)

// RouteStop represents a single stop in a delivery route.
type RouteStop struct {
	OrderID  uint            `json:"order_id" gorm:"not null;index"`
	Sequence int             `json:"sequence" gorm:"not null"`
	Address  string          `json:"address" gorm:"size:255;not null"`
	Lat      float64         `json:"lat" gorm:"type:decimal(10,8);not null"`
	Lng      float64         `json:"lng" gorm:"type:decimal(11,8);not null"`
	ETA      *time.Time      `json:"eta,omitempty" gorm:"index"`
	Status   RouteStopStatus `json:"status" gorm:"size:24;default:'PENDING';not null;index"`

	ArrivedAt     *time.Time `json:"arrived_at,omitempty"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
	ProofRequired bool       `json:"proof_required" gorm:"default:true"`
	Notes         string     `json:"notes,omitempty" gorm:"size:500"`

	// Customer info for quick access
	CustomerName  string `json:"customer_name,omitempty" gorm:"size:120"`
	CustomerPhone string `json:"customer_phone,omitempty" gorm:"size:40"`

	// Package info
	PackageCount int     `json:"package_count" gorm:"default:1"`
	WeightKg     float64 `json:"weight_kg" gorm:"type:decimal(8,2)"`
	IsFragile    bool    `json:"is_fragile" gorm:"default:false"`
	IsColdChain  bool    `json:"is_cold_chain" gorm:"default:false"`
}

// DeliveryRoute represents an optimized delivery route with multiple stops.
type DeliveryRoute struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	DriverID  *uint `json:"driver_id,omitempty" form:"driver_id" gorm:"index"`
	VehicleID *uint `json:"vehicle_id,omitempty" form:"vehicle_id" gorm:"index"`

	Name string `json:"name" form:"name" gorm:"size:120;not null"`

	Stops     datatypes.JSONType[[]RouteStop] `json:"stops" gorm:"type:jsonb"`
	StopCount int                             `json:"stop_count" gorm:"default:0"`

	Polyline             string  `json:"polyline,omitempty" gorm:"type:text"` // Encoded Google polyline
	TotalDistanceKm      float64 `json:"total_distance_km" gorm:"type:decimal(10,2);default:0"`
	EstimatedDurationMin int     `json:"estimated_duration_min" gorm:"default:0"`

	Status RouteStatus `json:"status" form:"status" gorm:"size:24;default:'PLANNED';index"`

	StartedAt   *time.Time `json:"started_at,omitempty" gorm:"index"`
	CompletedAt *time.Time `json:"completed_at,omitempty" gorm:"index"`

	// Actuals (filled during execution)
	ActualDistanceKm  float64 `json:"actual_distance_km" gorm:"type:decimal(10,2);default:0"`
	ActualDurationMin int     `json:"actual_duration_min" gorm:"default:0"`

	TotalWeightKg float64 `json:"total_weight_kg" gorm:"type:decimal(10,2);default:0"`
	TotalEarnings float64 `json:"total_earnings" gorm:"type:decimal(14,2);default:0"`

	Notes string `json:"notes,omitempty" form:"notes" gorm:"size:500"`

	// Relations
	Driver  *interface{} `json:"-" gorm:"foreignKey:DriverID;references:ID"`
	Vehicle *interface{} `json:"-" gorm:"foreignKey:VehicleID;references:ID"`
}

// TableName returns the table name for the DeliveryRoute model.
func (DeliveryRoute) TableName() string {
	return "delivery_routes"
}

// CompletedStops returns the number of completed stops.
func (r *DeliveryRoute) CompletedStops() int {
	stops := r.Stops.Data()
	if stops == nil {
		return 0
	}
	count := 0
	for _, stop := range stops {
		if stop.Status == RouteStopStatusCompleted {
			count++
		}
	}
	return count
}

// PendingStops returns the number of pending stops.
func (r *DeliveryRoute) PendingStops() int {
	stops := r.Stops.Data()
	if stops == nil {
		return 0
	}
	count := 0
	for _, stop := range stops {
		if stop.Status == RouteStopStatusPending {
			count++
		}
	}
	return count
}

// ProgressPercent returns the route completion percentage.
func (r *DeliveryRoute) ProgressPercent() float64 {
	if r.StopCount == 0 {
		return 0
	}
	return float64(r.CompletedStops()) / float64(r.StopCount) * 100
}

// IsActive checks if route is currently being executed.
func (r *DeliveryRoute) IsActive() bool {
	return r.Status == RouteStatusActive && r.StartedAt != nil && !r.StartedAt.IsZero()
}

// NextStop returns the next pending stop in sequence.
func (r *DeliveryRoute) NextStop() *RouteStop {
	stops := r.Stops.Data()
	if stops == nil {
		return nil
	}
	for i := range stops {
		if stops[i].Status == RouteStopStatusPending {
			return &stops[i]
		}
	}
	return nil
}

// TotalWeight returns the total weight of all stops.
func (r *DeliveryRoute) TotalWeight() float64 {
	stops := r.Stops.Data()
	if stops == nil {
		return 0
	}
	total := 0.0
	for _, stop := range stops {
		total += stop.WeightKg
	}
	return total
}
