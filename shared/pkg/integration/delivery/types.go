package delivery

import (
	"caravan/pkg/models/delivery"
	"caravan/pkg/models/logistics"
	"caravan/pkg/models/users"
	"time"

	"gorm.io/datatypes"
)

// ==================== UNIFIED DELIVERY DTOs ====================

// UnifiedDeliveryRequest represents a delivery request from any business service
type UnifiedDeliveryRequest struct {
	// Request metadata
	RequestID     string `json:"request_id,omitempty"`
	SourceService string `json:"source_service"` // BUSINESS, BUSINESS_CAFE, BUSINESS_PHARMACY, BUSINESS_LOGISTIC, CUSTOMER
	BusinessID    uint   `json:"business_id" binding:"required"`

	// Order reference
	OrderID         *uint  `json:"order_id,omitempty"`
	ExternalOrderID string `json:"external_order_id,omitempty"`
	CustomerID      *uint  `json:"customer_id,omitempty"`

	// Pickup details
	PickupAddress      string      `json:"pickup_address" binding:"required"`
	PickupLatitude     float64     `json:"pickup_latitude" binding:"required"`
	PickupLongitude    float64     `json:"pickup_longitude" binding:"required"`
	PickupContactName  string      `json:"pickup_contact_name,omitempty"`
	PickupContactPhone string      `json:"pickup_contact_phone,omitempty"`
	PickupInstructions string      `json:"pickup_instructions,omitempty"`
	PickupTimeWindow   *TimeWindow `json:"pickup_time_window,omitempty"`

	// Delivery details
	DeliveryAddress      string      `json:"delivery_address" binding:"required"`
	DeliveryLatitude     float64     `json:"delivery_latitude" binding:"required"`
	DeliveryLongitude    float64     `json:"delivery_longitude" binding:"required"`
	DeliveryContactName  string      `json:"delivery_contact_name,omitempty"`
	DeliveryContactPhone string      `json:"delivery_contact_phone,omitempty"`
	DeliveryInstructions string      `json:"delivery_instructions,omitempty"`
	DeliveryTimeWindow   *TimeWindow `json:"delivery_time_window,omitempty"`

	// Package details
	PackageWeight     float64     `json:"package_weight,omitempty"`     // kg
	PackageDimensions *Dimensions `json:"package_dimensions,omitempty"` // cm
	PackageValue      float64     `json:"package_value,omitempty"`      // for insurance
	PackageType       string      `json:"package_type,omitempty"`       // DOCUMENT, PARCEL, FOOD, MEDICINE, FRAGILE, COLD_CHAIN
	IsFragile         bool        `json:"is_fragile,omitempty"`
	RequiresColdChain bool        `json:"requires_cold_chain,omitempty"`
	PackageCount      int         `json:"package_count,omitempty"` // default 1

	// Service options
	ServiceTier          string `json:"service_tier,omitempty"` // STANDARD, EXPRESS, SAME_DAY, SCHEDULED
	IsDoorstepDelivery   bool   `json:"is_doorstep_delivery,omitempty"`
	RequiresSignature    bool   `json:"requires_signature,omitempty"`
	RequiresPhotoProof   bool   `json:"requires_photo_proof,omitempty"`
	RequiresOTP          bool   `json:"requires_otp,omitempty"`
	AllowPartialDelivery bool   `json:"allow_partial_delivery,omitempty"`

	// Pricing
	DeclaredValue    float64 `json:"declared_value,omitempty"`
	PaymentMethod    string  `json:"payment_method,omitempty"` // CASH, CARD, WALLET, COD, ONLINE
	PaymentReference string  `json:"payment_reference,omitempty"`
	IsPrepaid        bool    `json:"is_prepaid,omitempty"`

	// Logistics business (for marketplace)
	LogisticsBusinessID *uint `json:"logistics_business_id,omitempty"`

	// Metadata
	Metadata map[string]interface{} `json:"metadata,omitempty"`

	// Scheduled delivery
	ScheduledFor *time.Time `json:"scheduled_for,omitempty"`
}

// TimeWindow represents a time window for pickup/delivery
type TimeWindow struct {
	Start time.Time `json:"start" binding:"required"`
	End   time.Time `json:"end" binding:"required"`
}

// Dimensions represents package dimensions
type Dimensions struct {
	Length float64 `json:"length"` // cm
	Width  float64 `json:"width"`  // cm
	Height float64 `json:"height"` // cm
}

// UnifiedDeliveryResponse represents the response after creating a delivery
type UnifiedDeliveryResponse struct {
	DeliveryID        uint              `json:"delivery_id"`
	Code              string            `json:"code"`
	Status            string            `json:"status"`
	TrackingURL       string            `json:"tracking_url,omitempty"`
	AssignedDriver    *DriverInfo       `json:"assigned_driver,omitempty"`
	EstimatedPickup   *time.Time        `json:"estimated_pickup,omitempty"`
	EstimatedDelivery *time.Time        `json:"estimated_delivery,omitempty"`
	Pricing           *PricingBreakdown `json:"pricing,omitempty"`
	CreatedAt         time.Time         `json:"created_at"`
}

// DriverInfo represents driver information in responses
type DriverInfo struct {
	ID              uint      `json:"id"`
	Name            string    `json:"name"`
	Phone           string    `json:"phone"`
	VehicleType     string    `json:"vehicle_type"`
	VehiclePlate    string    `json:"vehicle_plate"`
	Rating          float64   `json:"rating"`
	CurrentLocation *Location `json:"current_location,omitempty"`
}

type Location struct {
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	UpdatedAt time.Time `json:"updated_at"`
}

// PricingBreakdown represents the pricing breakdown
type PricingBreakdown struct {
	BaseFee      float64            `json:"base_fee"`
	DistanceFee  float64            `json:"distance_fee,omitempty"`
	WeightFee    float64            `json:"weight_fee,omitempty"`
	PackagingFee float64            `json:"packaging_fee,omitempty"`
	DoorstepFee  float64            `json:"doorstep_fee,omitempty"`
	InsuranceFee float64            `json:"insurance_fee,omitempty"`
	Surcharges   float64            `json:"surcharges,omitempty"`
	Discount     float64            `json:"discount,omitempty"`
	Total        float64            `json:"total"`
	Currency     string             `json:"currency"`
	Breakdown    map[string]float64 `json:"breakdown,omitempty"`
}

// ==================== DRIVER DTOs ====================

// DriverStatusUpdate represents a driver status update
type DriverStatusUpdate struct {
	DriverID  uint      `json:"driver_id" binding:"required"`
	Status    string    `json:"status" binding:"required"` // AVAILABLE, ON_DELIVERY, ON_SHIFT, OFFLINE, BUSY
	Latitude  float64   `json:"latitude,omitempty"`
	Longitude float64   `json:"longitude,omitempty"`
	Heading   float64   `json:"heading,omitempty"`
	Speed     float64   `json:"speed,omitempty"`
	Accuracy  float64   `json:"accuracy,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// DriverShiftInfo represents driver shift information
type DriverShiftInfo struct {
	ShiftID      uint      `json:"shift_id"`
	DriverID     uint      `json:"driver_id"`
	StartTime    time.Time `json:"start_time"`
	EndTime      time.Time `json:"end_time"`
	BreakMinutes int       `json:"break_minutes"`
	Status       string    `json:"status"` // SCHEDULED, ACTIVE, COMPLETED, MISSED
	AssignedZone *uint     `json:"assigned_zone,omitempty"`
	VehicleID    *uint     `json:"vehicle_id,omitempty"`
}

// ==================== TRACKING DTOs ====================

// DeliveryTrackingUpdate represents a real-time tracking update
type DeliveryTrackingUpdate struct {
	DeliveryID     uint      `json:"delivery_id" binding:"required"`
	DriverID       uint      `json:"driver_id" binding:"required"`
	Latitude       float64   `json:"latitude" binding:"required"`
	Longitude      float64   `json:"longitude" binding:"required"`
	Speed          float64   `json:"speed,omitempty"`
	Heading        float64   `json:"heading,omitempty"`
	Accuracy       float64   `json:"accuracy,omitempty"`
	Status         string    `json:"status"` // EN_ROUTE_TO_PICKUP, AT_PICKUP, EN_ROUTE_TO_DELIVERY, AT_DELIVERY, DELIVERED
	Timestamp      time.Time `json:"timestamp" binding:"required"`
	BatteryLevel   int       `json:"battery_level,omitempty"`
	SignalStrength int       `json:"signal_strength,omitempty"`
}

// DeliveryStatusEvent represents a delivery status change event
type DeliveryStatusEvent struct {
	DeliveryID uint                   `json:"delivery_id"`
	OldStatus  string                 `json:"old_status"`
	NewStatus  string                 `json:"new_status"`
	DriverID   *uint                  `json:"driver_id,omitempty"`
	Location   *Location              `json:"location,omitempty"`
	Timestamp  time.Time              `json:"timestamp"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
}

// Location represents a geographic location
type Location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Address   string  `json:"address,omitempty"`
	Accuracy  float64 `json:"accuracy,omitempty"`
}

// ==================== PROOF OF DELIVERY DTOs ====================

// ProofOfDeliveryRequest represents a proof of delivery submission
type ProofOfDeliveryRequest struct {
	DeliveryID    uint    `json:"delivery_id" binding:"required"`
	Type          string  `json:"type" binding:"required"` // PICKUP_PHOTO, DROPOFF_PHOTO, SIGNATURE, OTP, BARCODE, QR_CODE, CUSTOMER_SELFIE, ID_CARD
	URL           string  `json:"url,omitempty"`           // For photos
	Latitude      float64 `json:"latitude" binding:"required"`
	Longitude     float64 `json:"longitude" binding:"required"`
	Accuracy      float64 `json:"accuracy,omitempty"`
	OTPCode       string  `json:"otp_code,omitempty"`
	BarcodeValue  string  `json:"barcode_value,omitempty"`
	SignatureData string  `json:"signature_data,omitempty"`
	SignerName    string  `json:"signer_name,omitempty"`
	Notes         string  `json:"notes,omitempty"`
	CapturedBy    string  `json:"captured_by"` // DRIVER, CUSTOMER, SYSTEM
}

// ProofOfDeliveryResponse represents a proof of delivery response
type ProofOfDeliveryResponse struct {
	ProofID    uint      `json:"proof_id"`
	DeliveryID uint      `json:"delivery_id"`
	Type       string    `json:"type"`
	URL        string    `json:"url,omitempty"`
	Verified   bool      `json:"verified"`
	CapturedAt time.Time `json:"captured_at"`
	CapturedBy string    `json:"captured_by"`
}

// ==================== SETTLEMENT DTOs ====================

// SettlementSummary represents a settlement summary
type SettlementSummary struct {
	BusinessID      uint       `json:"business_id"`
	DriverID        uint       `json:"driver_id"`
	PeriodStart     time.Time  `json:"period_start"`
	PeriodEnd       time.Time  `json:"period_end"`
	TotalDeliveries int        `json:"total_deliveries"`
	Completed       int        `json:"completed"`
	Failed          int        `json:"failed"`
	TotalDistanceKm float64    `json:"total_distance_km"`
	TotalEarnings   float64    `json:"total_earnings"`
	PlatformFee     float64    `json:"platform_fee"`
	NetPayout       float64    `json:"net_payout"`
	Status          string     `json:"status"`
	PaidAt          *time.Time `json:"paid_at,omitempty"`
}

// SettlementDetail represents detailed settlement information
type SettlementDetail struct {
	SettlementSummary
	Deliveries  []DeliverySettlementItem `json:"deliveries"`
	Adjustments []AdjustmentItem         `json:"adjustments"`
	Payouts     []PayoutItem             `json:"payouts"`
}

type DeliverySettlementItem struct {
	DeliveryID   uint      `json:"delivery_id"`
	DeliveryCode string    `json:"delivery_code"`
	CompletedAt  time.Time `json:"completed_at"`
	DeliveryFee  float64   `json:"delivery_fee"`
	Commission   float64   `json:"commission"`
	NetEarnings  float64   `json:"net_earnings"`
	DistanceKm   float64   `json:"distance_km"`
	WeightKg     float64   `json:"weight_kg"`
}

type AdjustmentItem struct {
	Type        string    `json:"type"` // BONUS, PENALTY, TIP, FUEL, OTHER
	Description string    `json:"description"`
	Amount      float64   `json:"amount"`
	ReferenceID *uint     `json:"reference_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type PayoutItem struct {
	PayoutID    uint       `json:"payout_id"`
	RequestedAt time.Time  `json:"requested_at"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
	Amount      float64    `json:"amount"`
	Status      string     `json:"status"` // PENDING, PROCESSING, PAID, FAILED
	Method      string     `json:"method"`
	Reference   string     `json:"reference,omitempty"`
}

// ==================== ZONE COVERAGE DTOs ====================

// ZoneCoverageAssignment represents a zone coverage assignment
type ZoneCoverageAssignment struct {
	CoverageID              uint                   `json:"coverage_id"`
	DriverID                uint                   `json:"driver_id"`
	ZoneID                  uint                   `json:"zone_id"`
	Role                    string                 `json:"role"`   // PRIMARY, BACKUP, ON_DEMAND, EXCLUSIVE
	Status                  string                 `json:"status"` // ACTIVE, INACTIVE, PENDING
	MaxConcurrentDeliveries int                    `json:"max_concurrent_deliveries"`
	Priority                int                    `json:"priority"`
	AvailabilitySchedule    map[string]interface{} `json:"availability_schedule,omitempty"`
	CurrentLoad             int                    `json:"current_load"`
	AvgResponseTimeMin      float64                `json:"avg_response_time_min"`
	CompletionRate          float64                `json:"completion_rate"`
	AvgRating               float64                `json:"avg_rating"`
}

// ZoneCoverageStats represents zone coverage statistics
type ZoneCoverageStats struct {
	TotalCoverages    int                `json:"total_coverages"`
	ActiveCoverages   int                `json:"active_coverages"`
	TotalDrivers      int                `json:"total_drivers"`
	TotalZones        int                `json:"total_zones"`
	ByRole            map[string]int     `json:"by_role"`
	ByStatus          map[string]int     `json:"by_status"`
	DriverUtilization map[string]float64 `json:"driver_utilization,omitempty"`
}

// ==================== PRICING DTOs ====================

// PricingRuleRequest represents a pricing rule creation/update request
type PricingRuleRequest struct {
	Name           string                 `json:"name" binding:"required"`
	Description    string                 `json:"description,omitempty"`
	Type           string                 `json:"type" binding:"required"` // SURGE, HOLIDAY, VOLUME_DISCOUNT, LOYALTY, TIME_WINDOW, ZONE_PAIR, VEHICLE_TYPE, CUSTOMER_TIER
	Status         string                 `json:"status,omitempty"`        // DRAFT, ACTIVE, INACTIVE
	Priority       int                    `json:"priority,omitempty"`
	Multiplier     float64                `json:"multiplier" binding:"required,gt=0"`
	FixedAmount    float64                `json:"fixed_amount,omitempty"`
	ValidFrom      *time.Time             `json:"valid_from,omitempty"`
	ValidTo        *time.Time             `json:"valid_to,omitempty"`
	RecurrenceRule string                 `json:"recurrence_rule,omitempty"` // RRULE format
	Conditions     map[string]interface{} `json:"conditions,omitempty"`      // Zone, time, weight, customer tier conditions
}

// PricingCalculationRequest represents a price calculation request
type PricingCalculationRequest struct {
	BasePrice  float64 `json:"base_price" binding:"required,gt=0"`
	WeightKg   float64 `json:"weight_kg,omitempty"`
	DistanceKm float64 `json:"distance_km,omitempty"`
	OrderValue float64 `json:"order_value,omitempty"`
	ZoneID     *uint   `json:"zone_id,omitempty"`
	DriverID   *uint   `json:"driver_id,omitempty"`
	VehicleID  *uint   `json:"vehicle_id,omitempty"`
	CustomerID *uint   `json:"customer_id,omitempty"`
	Timestamp  string  `json:"timestamp,omitempty"` // RFC3339
}

// PricingCalculationResponse represents a price calculation response
type PricingCalculationResponse struct {
	BasePrice    float64              `json:"base_price"`
	FinalPrice   float64              `json:"final_price"`
	TotalChange  float64              `json:"total_change"`
	MatchedRules []MatchedPricingRule `json:"matched_rules"`
	RulesApplied int                  `json:"rules_applied"`
}

type MatchedPricingRule struct {
	RuleID      uint    `json:"rule_id"`
	RuleName    string  `json:"rule_name"`
	RuleType    string  `json:"rule_type"`
	Multiplier  float64 `json:"multiplier"`
	FixedAmount float64 `json:"fixed_amount"`
	PriceBefore float64 `json:"price_before"`
	PriceAfter  float64 `json:"price_after"`
}

// ==================== ROUTE OPTIMIZATION DTOs ====================

// RouteOptimizationRequest represents a route optimization request
type RouteOptimizationRequest struct {
	DeliveryIDs       []uint   `json:"delivery_ids" binding:"required,min=2"`
	DriverID          *uint    `json:"driver_id,omitempty"`
	VehicleID         *uint    `json:"vehicle_id,omitempty"`
	DepotLat          float64  `json:"depot_lat" binding:"required"`
	DepotLng          float64  `json:"depot_lng" binding:"required"`
	DepotAddress      string   `json:"depot_address,omitempty"`
	Algorithm         string   `json:"algorithm,omitempty"` // NEAREST_NEIGHBOR, GENETIC, ANT_COLONY, OR_TOOLS
	MaxDistanceKm     *float64 `json:"max_distance_km,omitempty"`
	MaxDurationMin    *int     `json:"max_duration_min,omitempty"`
	TimeWindows       bool     `json:"time_windows,omitempty"`
	VehicleCapacityKg *float64 `json:"vehicle_capacity_kg,omitempty"`
	VehicleCapacityM3 *float64 `json:"vehicle_capacity_m3,omitempty"`
	OptimizeFor       string   `json:"optimize_for,omitempty"` // DISTANCE, TIME, COST
	TimeLimitSeconds  int      `json:"time_limit_seconds,omitempty"`
}

// OptimizedRouteResponse represents an optimized route response
type OptimizedRouteResponse struct {
	JobID            uint         `json:"job_id"`
	Status           string       `json:"status"`
	Route            *RouteResult `json:"route,omitempty"`
	TotalDistanceKm  float64      `json:"total_distance_km"`
	TotalDurationMin int          `json:"total_duration_min"`
	DeliveriesCount  int          `json:"deliveries_count"`
	UnassignedCount  int          `json:"unassigned_count"`
	CreatedAt        time.Time    `json:"created_at"`
	CompletedAt      *time.Time   `json:"completed_at,omitempty"`
}

type RouteResult struct {
	Stops              []RouteStop `json:"stops"`
	Polyline           string      `json:"polyline"`
	TotalDistanceKm    float64     `json:"total_distance_km"`
	TotalDurationMin   int         `json:"total_duration_min"`
	TotalCost          float64     `json:"total_cost"`
	VehicleUtilization float64     `json:"vehicle_utilization"`
	Timestamp          time.Time   `json:"timestamp"`
}

type RouteStop struct {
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

// ==================== ANALYTICS DTOs ====================

// AnalyticsOverview represents the analytics dashboard overview
type AnalyticsOverview struct {
	Period struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"period"`

	// Delivery metrics
	TotalOrders     int64   `json:"total_orders"`
	CompletedOrders int64   `json:"completed_orders"`
	FailedOrders    int64   `json:"failed_orders"`
	CancelledOrders int64   `json:"cancelled_orders"`
	CompletionRate  float64 `json:"completion_rate"`
	FailureRate     float64 `json:"failure_rate"`

	// Financial metrics
	TotalRevenue    float64 `json:"total_revenue"`
	TotalCommission float64 `json:"total_commission"`
	NetRevenue      float64 `json:"net_revenue"`
	AvgOrderValue   float64 `json:"avg_order_value"`
	NetMargin       float64 `json:"net_margin"`

	// Operational metrics
	AvgDeliveryTimeMin float64 `json:"avg_delivery_time_min"`
	AvgDistanceKm      float64 `json:"avg_distance_km"`

	// Customer metrics
	UniqueCustomers int64   `json:"unique_customers"`
	NewCustomers    int64   `json:"new_customers"`
	RepeatCustomers int64   `json:"repeat_customers"`
	RetentionRate   float64 `json:"retention_rate"`

	// Fleet metrics
	ActiveDrivers  int64 `json:"active_drivers"`
	ActiveVehicles int64 `json:"active_vehicles"`
}

// TimeSeriesData represents time-series analytics data
type TimeSeriesData struct {
	Period string  `json:"period"`
	Value  float64 `json:"value"`
	Count  int64   `json:"count,omitempty"`
}

// TopEntity represents a top-performing entity
type TopEntity struct {
	ID          uint                   `json:"id"`
	Name        string                 `json:"name"`
	MetricValue float64                `json:"metric_value"`
	Count       int64                  `json:"count,omitempty"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
}

// ==================== EXPORT DTOs ====================

// ExportRequest represents an export request
type ExportRequest struct {
	Format     string                 `json:"format"`      // CSV, JSON
	EntityType string                 `json:"entity_type"` // DELIVERIES, DRIVERS, SETTLEMENTS, FLEET, PROOFS
	From       string                 `json:"from"`        // YYYY-MM-DD
	To         string                 `json:"to"`          // YYYY-MM-DD
	Filters    map[string]interface{} `json:"filters,omitempty"`
	Fields     []string               `json:"fields,omitempty"` // Specific fields to export
}

// ==================== WEBHOOK DTOs ====================

// WebhookSubscriptionRequest represents a webhook subscription request
type WebhookSubscriptionRequest struct {
	URL    string   `json:"url" binding:"required,url"`
	Events []string `json:"events" binding:"required,min=1"`
	Secret string   `json:"secret,omitempty"`
}

// WebhookSubscriptionResponse represents a webhook subscription response
type WebhookSubscriptionResponse struct {
	ID            uint       `json:"id"`
	URL           string     `json:"url"`
	Events        []string   `json:"events"`
	IsActive      bool       `json:"is_active"`
	CreatedAt     time.Time  `json:"created_at"`
	LastTriggered *time.Time `json:"last_triggered,omitempty"`
	FailureCount  int        `json:"failure_count"`
}

// WebhookTestRequest represents a webhook test request
type WebhookTestRequest struct {
	EventType string                 `json:"event_type" binding:"required"`
	Payload   map[string]interface{} `json:"payload,omitempty"`
}

// ==================== HELPER FUNCTIONS ====================

// ToUnifiedDeliveryRequest converts a vendor delivery request to unified format
func ToUnifiedDeliveryRequest(sourceService string, businessID uint, req interface{}) UnifiedDeliveryRequest {
	// This would be implemented based on the specific source service request format
	return UnifiedDeliveryRequest{
		SourceService: sourceService,
		BusinessID:    businessID,
	}
}

// ToDeliveryCall converts unified request to delivery.DeliveryCall
func (r *UnifiedDeliveryRequest) ToDeliveryCall() *delivery.DeliveryCall {
	call := &delivery.DeliveryCall{
		BusinessID:      &r.BusinessID,
		PickupLatitude:  r.PickupLatitude,
		PickupLongitude: r.PickupLongitude,
		Address:         r.PickupAddress,
		DestLatitude:    r.DeliveryLatitude,
		DestLongitude:   r.DeliveryLongitude,
		DestAddress:     r.DeliveryAddress,
		WeightKg:        r.PackageWeight,
		DeliveryFee:     r.PackageValue,
		CurrencyCode:    "TMT",
		Status:          delivery.DeliveryCallStatusAvailable,
		Description:     r.PickupInstructions,
		CustomerName:    r.PickupContactName,
		CustomerPhone:   r.PickupContactPhone,
	}

	if r.ScheduledFor != nil {
		call.ScheduledFor = r.ScheduledFor
	}

	return call
}

// ToUnifiedResponse converts delivery.DeliveryCall to unified response
func ToUnifiedResponse(call *delivery.DeliveryCall) UnifiedDeliveryResponse {
	return UnifiedDeliveryResponse{
		DeliveryID: call.ID,
		Code:       call.Code,
		Status:     call.Status,
		CreatedAt:  call.CreatedAt,
	}
}
