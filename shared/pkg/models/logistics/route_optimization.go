package logistics

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// OptimizationStatus defines the status of a route optimization job.
type OptimizationStatus string

const (
	OptimizationStatusPending   OptimizationStatus = "PENDING"
	OptimizationStatusRunning   OptimizationStatus = "RUNNING"
	OptimizationStatusCompleted OptimizationStatus = "COMPLETED"
	OptimizationStatusFailed    OptimizationStatus = "FAILED"
	OptimizationStatusCancelled OptimizationStatus = "CANCELLED"
)

// OptimizationAlgorithm defines the algorithm used for route optimization.
type OptimizationAlgorithm string

const (
	OptimizationAlgorithmNearestNeighbor OptimizationAlgorithm = "NEAREST_NEIGHBOR"
	OptimizationAlgorithmGenetic         OptimizationAlgorithm = "GENETIC"
	OptimizationAlgorithmAntColony       OptimizationAlgorithm = "ANT_COLONY"
	OptimizationAlgorithmOrTools         OptimizationAlgorithm = "OR_TOOLS"
	OptimizationAlgorithmCustom          OptimizationAlgorithm = "CUSTOM"
)

// RouteOptimizationJob represents a route optimization request and result.
type RouteOptimizationJob struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	DriverID  *uint `json:"driver_id,omitempty" form:"driver_id" gorm:"index"`
	VehicleID *uint `json:"vehicle_id,omitempty" form:"vehicle_id" gorm:"index"`

	Name string `json:"name" form:"name" gorm:"size:120"`

	Algorithm OptimizationAlgorithm `json:"algorithm" form:"algorithm" gorm:"size:32;default:'NEAREST_NEIGHBOR'"`
	Status    OptimizationStatus    `json:"status" form:"status" gorm:"size:24;default:'PENDING';index"`

	// Input parameters
	DeliveryIDs  []uint  `json:"delivery_ids" gorm:"type:jsonb"` // DeliveryCall IDs to optimize
	DepotLat     float64 `json:"depot_lat" gorm:"type:decimal(10,8)"`
	DepotLng     float64 `json:"depot_lng" gorm:"type:decimal(11,8)"`
	DepotAddress string  `json:"depot_address" gorm:"size:255"`

	// Constraints
	MaxDistanceKm     *float64 `json:"max_distance_km,omitempty" gorm:"type:decimal(10,2)"`
	MaxDurationMin    *int     `json:"max_duration_min,omitempty"`
	MaxWeightKg       *float64 `json:"max_weight_kg,omitempty" gorm:"type:decimal(10,2)"`
	TimeWindows       bool     `json:"time_windows" gorm:"default:false"`
	VehicleCapacityKg *float64 `json:"vehicle_capacity_kg,omitempty" gorm:"type:decimal(10,2)"`
	VehicleCapacityM3 *float64 `json:"vehicle_capacity_m3,omitempty" gorm:"type:decimal(10,2)"`

	// Optimization parameters
	MaxIterations    int    `json:"max_iterations" gorm:"default:1000"`
	TimeLimitSeconds int    `json:"time_limit_seconds" gorm:"default:30"`
	OptimizeFor      string `json:"optimize_for" gorm:"size:32;default:'DISTANCE'"` // DISTANCE, TIME, COST

	// Results
	OptimizedRoute   *datatypes.JSONType[OptimizedRouteResult] `json:"optimized_route,omitempty" gorm:"type:jsonb"`
	TotalDistanceKm  float64                                   `json:"total_distance_km" gorm:"type:decimal(10,2);default:0"`
	TotalDurationMin int                                       `json:"total_duration_min" gorm:"default:0"`
	TotalCost        float64                                   `json:"total_cost" gorm:"type:decimal(14,2);default:0"`
	DeliveriesCount  int                                       `json:"deliveries_count" gorm:"default:0"`
	UnassignedCount  int                                       `json:"unassigned_count" gorm:"default:0"`

	// Execution info
	StartedAt    *time.Time `json:"started_at,omitempty"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	ErrorMessage string     `json:"error_message,omitempty" gorm:"size:500"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relations
	Driver  *interface{} `json:"-" gorm:"foreignKey:DriverID;references:ID"`
	Vehicle *interface{} `json:"-" gorm:"foreignKey:VehicleID;references:ID"`
}

// OptimizedRouteResult represents the result of route optimization.
type OptimizedRouteResult struct {
	Stops              []OptimizedStop `json:"stops"`
	Polyline           string          `json:"polyline"` // Encoded Google polyline
	EstimationMethod   string          `json:"estimation_method,omitempty"`
	AssumedSpeedKmh    float64         `json:"assumed_speed_kmh,omitempty"`
	TotalDistanceKm    float64         `json:"total_distance_km"`
	TotalDurationMin   int             `json:"total_duration_min"`
	TotalCost          float64         `json:"total_cost"`
	VehicleUtilization float64         `json:"vehicle_utilization"` // 0-1
	Timestamp          time.Time       `json:"timestamp"`
}

type OptimizedStop struct {
	DeliveryID              uint       `json:"delivery_id"`
	Sequence                int        `json:"sequence"`
	Address                 string     `json:"address"`
	Lat                     float64    `json:"lat"`
	Lng                     float64    `json:"lng"`
	ETA                     time.Time  `json:"eta"`
	ArrivalTime             time.Time  `json:"arrival_time"`
	DepartureTime           time.Time  `json:"departure_time"`
	WaitTimeMin             int        `json:"wait_time_min"`
	DistanceFromPreviousKm  float64    `json:"distance_from_previous_km"`
	DurationFromPreviousMin int        `json:"duration_from_previous_min"`
	TimeWindowStart         *time.Time `json:"time_window_start,omitempty"`
	TimeWindowEnd           *time.Time `json:"time_window_end,omitempty"`
	WeightKg                float64    `json:"weight_kg"`
	IsPickup                bool       `json:"is_pickup"`
	Notes                   string     `json:"notes,omitempty"`
}

// RouteOptimizationRequest represents the input for route optimization API.
type RouteOptimizationRequest struct {
	DeliveryIDs       []uint                `json:"delivery_ids" binding:"required,min=2"`
	DriverID          *uint                 `json:"driver_id,omitempty"`
	VehicleID         *uint                 `json:"vehicle_id,omitempty"`
	DepotLat          float64               `json:"depot_lat" binding:"required"`
	DepotLng          float64               `json:"depot_lng" binding:"required"`
	DepotAddress      string                `json:"depot_address,omitempty"`
	Algorithm         OptimizationAlgorithm `json:"algorithm,omitempty"`
	MaxDistanceKm     *float64              `json:"max_distance_km,omitempty"`
	MaxDurationMin    *int                  `json:"max_duration_min,omitempty"`
	TimeWindows       bool                  `json:"time_windows,omitempty"`
	VehicleCapacityKg *float64              `json:"vehicle_capacity_kg,omitempty"`
	VehicleCapacityM3 *float64              `json:"vehicle_capacity_m3,omitempty"`
	OptimizeFor       string                `json:"optimize_for,omitempty"` // DISTANCE, TIME, COST
	TimeLimitSeconds  int                   `json:"time_limit_seconds,omitempty"`
}

// RouteOptimizationResponse represents the API response.
type RouteOptimizationResponse struct {
	JobID   uint                  `json:"job_id"`
	Status  OptimizationStatus    `json:"status"`
	Route   *OptimizedRouteResult `json:"route,omitempty"`
	Message string                `json:"message,omitempty"`
}

// TableName returns the table name.
func (RouteOptimizationJob) TableName() string {
	return "route_optimization_jobs"
}

// IsCompleted checks if optimization job is completed.
func (j *RouteOptimizationJob) IsCompleted() bool {
	return j.Status == OptimizationStatusCompleted || j.Status == OptimizationStatusFailed || j.Status == OptimizationStatusCancelled
}

// DurationSeconds returns the job duration in seconds.
func (j *RouteOptimizationJob) DurationSeconds() int {
	if j.StartedAt == nil {
		return 0
	}
	end := j.CompletedAt
	if end == nil {
		end = &time.Time{}
		*end = time.Now()
	}
	return int(end.Sub(*j.StartedAt).Seconds())
}
