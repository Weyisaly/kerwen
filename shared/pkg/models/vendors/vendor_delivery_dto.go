package vendors

import (
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/location"
	"time"

	"github.com/google/uuid"
)

// ---------------------------------------------------------------
// Delivery Origin DTOs
// ---------------------------------------------------------------

// DeliveryOriginResponse returns the business's origin data used as the
// pickup/dispatch point for all its deliveries. Populated from the
// authenticated BusinessAccount record.
type DeliveryOriginResponse struct {
	BusinessID   uint   `json:"business_id"`
	BusinessName string `json:"business_name"`
	Code         string `json:"code"`
	Login        string `json:"login"`

	// Geographic hierarchy
	CountryID    *uint  `json:"country_id,omitempty"`
	CountryName  string `json:"country_name,omitempty"`
	StateID      *uint  `json:"state_id,omitempty"`
	StateName    string `json:"state_name,omitempty"`
	CityID       *uint  `json:"city_id,omitempty"`
	CityName     string `json:"city_name,omitempty"`
	DistrictID   *uint  `json:"district_id,omitempty"`
	DistrictName string `json:"district_name,omitempty"`
	StreetID     *uint  `json:"street_id,omitempty"`
	StreetName   string `json:"street_name,omitempty"`
	VillageID    *uint  `json:"village_id,omitempty"`
	VillageName  string `json:"village_name,omitempty"`

	// Detailed address
	Address     string `json:"address"`
	AddressLine string `json:"address_line,omitempty"`
	Building    string `json:"building,omitempty"`
	Apartment   string `json:"apartment,omitempty"`
	Floor       string `json:"floor,omitempty"`
	Entrance    string `json:"entrance,omitempty"`
	DoorPhone   string `json:"door_phone,omitempty"`

	// GPS coordinates (courier navigation origin)
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`

	// Contact
	PrimaryPhone string `json:"primary_phone"`
	PhoneNumber  string `json:"phone_number,omitempty"`
	Email        string `json:"email,omitempty"`

	// Delivery capability flags
	IsLogistics        bool `json:"is_logistics"`
	LogisticsAvailable bool `json:"logistics_available"`
	LogisticsFleetSize int  `json:"logistics_fleet_size"`
	IsOpen             bool `json:"is_open"`
	AcceptsOrders      bool `json:"accepts_orders"`
}

// ---------------------------------------------------------------
// Business Delivery Zone DTOs
// ---------------------------------------------------------------

// BusinessDeliveryZoneCreateRequest creates a delivery coverage zone for a business.
type BusinessDeliveryZoneCreateRequest struct {
	DeliveryZoneID *uint  `json:"delivery_zone_id,omitempty" form:"delivery_zone_id"`
	ZoneName       string `json:"zone_name" form:"zone_name" binding:"required"`
	ZoneType       string `json:"zone_type" form:"zone_type" binding:"required"` // PLATFORM_ZONE | RADIUS | POLYGON | DISTRICT_BASED
	CityID         *uint  `json:"city_id,omitempty" form:"city_id"`

	IsPrimary    *bool   `json:"is_primary,omitempty" form:"is_primary"`
	IsActive     *bool   `json:"is_active,omitempty" form:"is_active"`
	BaseFee      float64 `json:"base_fee" form:"base_fee"`
	CurrencyCode string  `json:"currency_code" form:"currency_code"`
	Label        string  `json:"label,omitempty" form:"label"`

	CenterLatitude  float64 `json:"center_latitude" form:"center_latitude"`
	CenterLongitude float64 `json:"center_longitude" form:"center_longitude"`
	RadiusMeters    float64 `json:"radius_meters" form:"radius_meters"`

	BoundaryPoints []location.GeoPoint `json:"boundary_points,omitempty" form:"-"`
}

// BusinessDeliveryZoneUpdateRequest updates a business delivery zone.
type BusinessDeliveryZoneUpdateRequest struct {
	ZoneName        *string             `json:"zone_name,omitempty" form:"zone_name"`
	ZoneType        *string             `json:"zone_type,omitempty" form:"zone_type"`
	CityID          *uint               `json:"city_id,omitempty" form:"city_id"`
	IsPrimary       *bool               `json:"is_primary,omitempty" form:"is_primary"`
	IsActive        *bool               `json:"is_active,omitempty" form:"is_active"`
	BaseFee         *float64            `json:"base_fee,omitempty" form:"base_fee"`
	CurrencyCode    *string             `json:"currency_code,omitempty" form:"currency_code"`
	Label           *string             `json:"label,omitempty" form:"label"`
	CenterLatitude  *float64            `json:"center_latitude,omitempty" form:"center_latitude"`
	CenterLongitude *float64            `json:"center_longitude,omitempty" form:"center_longitude"`
	RadiusMeters    *float64            `json:"radius_meters,omitempty" form:"radius_meters"`
	BoundaryPoints  []location.GeoPoint `json:"boundary_points,omitempty" form:"-"`
}

// BusinessDeliveryZoneResponse is the safe representation of a business delivery zone.
type BusinessDeliveryZoneResponse struct {
	ID             uint   `json:"id"`
	BusinessID     uint   `json:"business_id"`
	DeliveryZoneID *uint  `json:"delivery_zone_id,omitempty"`
	ZoneName       string `json:"zone_name"`
	ZoneType       string `json:"zone_type"`
	CityID         *uint  `json:"city_id,omitempty"`
	CityName       string `json:"city_name,omitempty"`

	IsPrimary    bool    `json:"is_primary"`
	IsActive     bool    `json:"is_active"`
	BaseFee      float64 `json:"base_fee"`
	CurrencyCode string  `json:"currency_code"`
	Label        string  `json:"label,omitempty"`

	CenterLatitude  float64 `json:"center_latitude"`
	CenterLongitude float64 `json:"center_longitude"`
	RadiusMeters    float64 `json:"radius_meters"`

	Boundary       location.ZoneBoundary `json:"boundary"`
	BoundaryPoints []location.GeoPoint   `json:"boundary_points,omitempty"`
	VertexCount    int                   `json:"vertex_count"`

	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// ---------------------------------------------------------------
// Business Delivery Rate DTOs
// ---------------------------------------------------------------

// BusinessDeliveryRateCreateRequest creates a delivery rate for a business.
type BusinessDeliveryRateCreateRequest struct {
	OriginZoneID *uint  `json:"origin_zone_id,omitempty" form:"origin_zone_id"`
	OriginType   string `json:"origin_type" form:"origin_type"` // ZONE, CITY, DISTRICT, etc.
	OriginID     uint   `json:"origin_id" form:"origin_id" binding:"required"`

	DestZoneID      *uint   `json:"dest_zone_id,omitempty" form:"dest_zone_id"`
	DestinationType *string `json:"destination_type,omitempty" form:"destination_type"`
	DestinationID   *uint   `json:"destination_id,omitempty" form:"destination_id"`

	IsWithinLocation *bool  `json:"is_within_location,omitempty" form:"is_within_location"`
	IsBidirectional  *bool  `json:"is_bidirectional,omitempty" form:"is_bidirectional"`
	IsActive         *bool  `json:"is_active,omitempty" form:"is_active"`
	Priority         *int   `json:"priority,omitempty" form:"priority"`
	Tier             string `json:"tier" form:"tier" binding:"required"` // STANDARD, EXPRESS, SAME_DAY, NIGHT, SCHEDULED

	BasePrice      float64 `json:"base_price" form:"base_price" binding:"required,gte=0"`
	DayBasePrice   float64 `json:"day_base_price" form:"day_base_price"`
	NightBasePrice float64 `json:"night_base_price" form:"night_base_price"`
	NightStartHour int     `json:"night_start_hour" form:"night_start_hour"`
	NightEndHour   int     `json:"night_end_hour" form:"night_end_hour"`

	HasDoorstepFee   *bool   `json:"has_doorstep_fee,omitempty" form:"has_doorstep_fee"`
	DoorstepFee      float64 `json:"doorstep_fee" form:"doorstep_fee"`
	HasWeightPricing *bool   `json:"has_weight_pricing,omitempty" form:"has_weight_pricing"`
	PricePerKg       float64 `json:"price_per_kg" form:"price_per_kg"`
	MaxWeightKg      float64 `json:"max_weight_kg" form:"max_weight_kg"`

	MinDeliveryMinutes int `json:"min_delivery_minutes" form:"min_delivery_minutes"`
	MaxDeliveryMinutes int `json:"max_delivery_minutes" form:"max_delivery_minutes"`

	CurrencyCode string `json:"currency_code" form:"currency_code" binding:"required,len=3"`
	Notes        string `json:"notes,omitempty" form:"notes"`
}

// BusinessDeliveryRateUpdateRequest updates a delivery rate.
type BusinessDeliveryRateUpdateRequest struct {
	OriginZoneID       *uint    `json:"origin_zone_id,omitempty" form:"origin_zone_id"`
	OriginType         *string  `json:"origin_type,omitempty" form:"origin_type"`
	OriginID           *uint    `json:"origin_id,omitempty" form:"origin_id"`
	DestZoneID         *uint    `json:"dest_zone_id,omitempty" form:"dest_zone_id"`
	DestinationType    *string  `json:"destination_type,omitempty" form:"destination_type"`
	DestinationID      *uint    `json:"destination_id,omitempty" form:"destination_id"`
	IsWithinLocation   *bool    `json:"is_within_location,omitempty" form:"is_within_location"`
	IsBidirectional    *bool    `json:"is_bidirectional,omitempty" form:"is_bidirectional"`
	IsActive           *bool    `json:"is_active,omitempty" form:"is_active"`
	Priority           *int     `json:"priority,omitempty" form:"priority"`
	Tier               *string  `json:"tier,omitempty" form:"tier"`
	BasePrice          *float64 `json:"base_price,omitempty" form:"base_price"`
	DayBasePrice       *float64 `json:"day_base_price,omitempty" form:"day_base_price"`
	NightBasePrice     *float64 `json:"night_base_price,omitempty" form:"night_base_price"`
	NightStartHour     *int     `json:"night_start_hour,omitempty" form:"night_start_hour"`
	NightEndHour       *int     `json:"night_end_hour,omitempty" form:"night_end_hour"`
	HasDoorstepFee     *bool    `json:"has_doorstep_fee,omitempty" form:"has_doorstep_fee"`
	DoorstepFee        *float64 `json:"doorstep_fee,omitempty" form:"doorstep_fee"`
	HasWeightPricing   *bool    `json:"has_weight_pricing,omitempty" form:"has_weight_pricing"`
	PricePerKg         *float64 `json:"price_per_kg,omitempty" form:"price_per_kg"`
	MaxWeightKg        *float64 `json:"max_weight_kg,omitempty" form:"max_weight_kg"`
	MinDeliveryMinutes *int     `json:"min_delivery_minutes,omitempty" form:"min_delivery_minutes"`
	MaxDeliveryMinutes *int     `json:"max_delivery_minutes,omitempty" form:"max_delivery_minutes"`
	CurrencyCode       *string  `json:"currency_code,omitempty" form:"currency_code"`
	Notes              *string  `json:"notes,omitempty" form:"notes"`
}

// BusinessDeliveryRateResponse is the safe representation of a delivery rate.
type BusinessDeliveryRateResponse struct {
	ID              uint    `json:"id"`
	BusinessID      uint    `json:"business_id"`
	OriginZoneID    *uint   `json:"origin_zone_id,omitempty"`
	OriginType      string  `json:"origin_type"`
	OriginID        uint    `json:"origin_id"`
	DestZoneID      *uint   `json:"dest_zone_id,omitempty"`
	DestinationType *string `json:"destination_type,omitempty"`
	DestinationID   *uint   `json:"destination_id,omitempty"`

	IsWithinLocation bool   `json:"is_within_location"`
	IsBidirectional  bool   `json:"is_bidirectional"`
	IsActive         bool   `json:"is_active"`
	Priority         int    `json:"priority"`
	Tier             string `json:"tier"`

	BasePrice      float64 `json:"base_price"`
	DayBasePrice   float64 `json:"day_base_price"`
	NightBasePrice float64 `json:"night_base_price"`
	NightStartHour int     `json:"night_start_hour"`
	NightEndHour   int     `json:"night_end_hour"`

	HasDoorstepFee   bool    `json:"has_doorstep_fee"`
	DoorstepFee      float64 `json:"doorstep_fee"`
	HasWeightPricing bool    `json:"has_weight_pricing"`
	PricePerKg       float64 `json:"price_per_kg"`
	MaxWeightKg      float64 `json:"max_weight_kg"`

	MinDeliveryMinutes int    `json:"min_delivery_minutes"`
	MaxDeliveryMinutes int    `json:"max_delivery_minutes"`
	CurrencyCode       string `json:"currency_code"`
	Notes              string `json:"notes,omitempty"`

	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// ---------------------------------------------------------------
// Delivery Price Calculation DTOs
// ---------------------------------------------------------------

// DeliveryPriceCalculateRequest is the input for pricing a delivery.
type DeliveryPriceCalculateRequest struct {
	OriginZoneID uint    `json:"origin_zone_id" binding:"required"`
	DestZoneID   uint    `json:"dest_zone_id"`
	WeightKg     float64 `json:"weight_kg" binding:"required,gt=0"`
	DistanceKm   float64 `json:"distance_km"`
	OrderAmount  float64 `json:"order_amount"`
	Night        *bool   `json:"night,omitempty"`
	Packaging    bool    `json:"packaging"`
	PackageCount int     `json:"package_count"`
	Doorstep     bool    `json:"doorstep"`
	Multiplier   float64 `json:"multiplier"`
	Tier         string  `json:"tier"` // STANDARD, EXPRESS, SAME_DAY, NIGHT, SCHEDULED
}

// DeliveryPriceCalculateResponse is the pricing result.
type DeliveryPriceCalculateResponse struct {
	RateID       uint   `json:"rate_id"`
	Level        string `json:"level"` // INTER_ZONE, INTRA_LOCATION, DEFAULT
	Platform     bool   `json:"platform"`
	Reversed     bool   `json:"reversed"`
	OriginZoneID uint   `json:"origin_zone_id"`
	DestZoneID   uint   `json:"dest_zone_id"`

	Base         float64 `json:"base"`
	WeightFee    float64 `json:"weight_fee"`
	DistanceFee  float64 `json:"distance_fee"`
	Delivery     float64 `json:"delivery"`
	PackagingFee float64 `json:"packaging_fee"`
	DoorstepFee  float64 `json:"doorstep_fee"`
	Total        float64 `json:"total"`
	IsNight      bool    `json:"is_night"`
	FreeDelivery bool    `json:"free_delivery"`
	Currency     string  `json:"currency"`
	MinMinutes   int     `json:"min_minutes"`
	MaxMinutes   int     `json:"max_minutes"`
}

// ---------------------------------------------------------------
// Platform Delivery Rate DTOs (platform-only, no business scope)
// ---------------------------------------------------------------

// PlatformDeliveryPriceCalculateRequest calculates delivery price using
// platform rates only (BusinessID IS NULL). No business authentication required.
type PlatformDeliveryPriceCalculateRequest struct {
	OriginZoneID uint    `json:"origin_zone_id" binding:"required"`
	DestZoneID   uint    `json:"dest_zone_id"`
	WeightKg     float64 `json:"weight_kg" binding:"required,gt=0"`
	DistanceKm   float64 `json:"distance_km"`
	OrderAmount  float64 `json:"order_amount"`
	Night        *bool   `json:"night,omitempty"`
	Packaging    bool    `json:"packaging"`
	PackageCount int     `json:"package_count"`
	Doorstep     bool    `json:"doorstep"`
	Multiplier   float64 `json:"multiplier"`
	Tier         string  `json:"tier"` // STANDARD, EXPRESS, SAME_DAY, NIGHT, SCHEDULED
}

// PlatformDeliveryPriceCalculateResponse is the platform pricing result.
// When the platform has no rate for the selected zones, LogisticsRates contains
// prices from IsLogistics=true businesses that cover those zones.
type PlatformDeliveryPriceCalculateResponse struct {
	RateID       uint   `json:"rate_id"`
	Level        string `json:"level"`
	Platform     bool   `json:"platform"` // always true for platform rates
	Reversed     bool   `json:"reversed"`
	OriginZoneID uint   `json:"origin_zone_id"`
	DestZoneID   uint   `json:"dest_zone_id"`

	Base         float64 `json:"base"`
	WeightFee    float64 `json:"weight_fee"`
	DistanceFee  float64 `json:"distance_fee"`
	Delivery     float64 `json:"delivery"`
	PackagingFee float64 `json:"packaging_fee"`
	DoorstepFee  float64 `json:"doorstep_fee"`
	Total        float64 `json:"total"`
	IsNight      bool    `json:"is_night"`
	FreeDelivery bool    `json:"free_delivery"`
	Currency     string  `json:"currency"`
	MinMinutes   int     `json:"min_minutes"`
	MaxMinutes   int     `json:"max_minutes"`

	HasPlatformRate bool                            `json:"has_platform_rate"`
	LogisticsRates  []LogisticsBusinessRateResponse `json:"logistics_rates,omitempty"`
}

// LogisticsBusinessRateResponse is a delivery rate offered by a logistics business,
// extended with calculated prices for the requested shipment.
type LogisticsBusinessRateResponse struct {
	RateID             uint    `json:"rate_id"`
	BusinessID         uint    `json:"business_id"`
	BusinessName       string  `json:"business_name"`
	Tier               string  `json:"tier"`
	OriginZoneID       *uint   `json:"origin_zone_id,omitempty"`
	OriginType         string  `json:"origin_type"`
	OriginID           uint    `json:"origin_id"`
	DestZoneID         *uint   `json:"dest_zone_id,omitempty"`
	DestinationType    *string `json:"destination_type,omitempty"`
	DestinationID      *uint   `json:"destination_id,omitempty"`
	BasePrice          float64 `json:"base_price"`
	DayBasePrice       float64 `json:"day_base_price"`
	NightBasePrice     float64 `json:"night_base_price"`
	CurrencyCode       string  `json:"currency_code"`
	MinDeliveryMinutes int     `json:"min_delivery_minutes"`
	MaxDeliveryMinutes int     `json:"max_delivery_minutes"`
	IsActive           bool    `json:"is_active"`

	// Calculated prices for the requested shipment
	CalculatedBase      float64 `json:"calculated_base"`
	CalculatedDelivery  float64 `json:"calculated_delivery"`
	CalculatedPackaging float64 `json:"calculated_packaging_fee"`
	CalculatedDoorstep  float64 `json:"calculated_doorstep_fee"`
	CalculatedTotal     float64 `json:"calculated_total"`
	CalculatedCurrency  string  `json:"calculated_currency"`
	CalculatedIsNight   bool    `json:"calculated_is_night"`
}

// ---------------------------------------------------------------
// Delivery Call DTOs
// ---------------------------------------------------------------

// DeliveryCallCreateRequest creates a delivery call (dispatch request).
type DeliveryCallCreateRequest struct {
	OrderID        *uint  `json:"order_id,omitempty" form:"order_id"`
	Tier           string `json:"tier" form:"tier" binding:"required"` // STANDARD, EXPRESS, SAME_DAY, NIGHT, SCHEDULED
	DeliveryRateID *uint  `json:"delivery_rate_id,omitempty" form:"delivery_rate_id"`

	// LogisticsBusinessID is required when the caller does not have its own
	// logistics capability (LogisticsAvailable = false). Must reference a
	// business with IsLogistics = true.
	LogisticsBusinessID *uint `json:"logistics_business_id,omitempty" form:"logistics_business_id"`

	// Origin (defaults to business origin if not provided)
	OriginCityID    *uint   `json:"origin_city_id,omitempty" form:"origin_city_id"`
	PickupLatitude  float64 `json:"pickup_latitude" form:"pickup_latitude"`
	PickupLongitude float64 `json:"pickup_longitude" form:"pickup_longitude"`
	Address         string  `json:"address" form:"address" binding:"required"`

	// Destination
	DestCityID    *uint   `json:"dest_city_id,omitempty" form:"dest_city_id"`
	DestLatitude  float64 `json:"dest_latitude" form:"dest_latitude"`
	DestLongitude float64 `json:"dest_longitude" form:"dest_longitude"`
	DestAddress   string  `json:"dest_address" form:"dest_address" binding:"required"`

	// Pricing
	WeightKg           float64 `json:"weight_kg" form:"weight_kg" binding:"required,gt=0"`
	DistanceKm         float64 `json:"distance_km" form:"distance_km"`
	IsNightDelivery    bool    `json:"is_night_delivery" form:"is_night_delivery"`
	HasPackaging       bool    `json:"has_packaging" form:"has_packaging"`
	IsDoorstepDelivery bool    `json:"is_doorstep_delivery" form:"is_doorstep_delivery"`
	DeliveryFee        float64 `json:"delivery_fee" form:"delivery_fee"`
	CurrencyCode       string  `json:"currency_code" form:"currency_code" binding:"required,len=3"`

	// Customer
	CustomerName  string `json:"customer_name" form:"customer_name" binding:"required"`
	CustomerPhone string `json:"customer_phone" form:"customer_phone" binding:"required"`
	CustomerID    *uint  `json:"customer_id,omitempty" form:"customer_id"`

	// Cash & Settlement
	AgentPaidCashAtPickup bool    `json:"agent_paid_cash_at_pickup" form:"agent_paid_cash_at_pickup"`
	TotalCustomerCollect  float64 `json:"total_customer_collect" form:"total_customer_collect"`
	SettlementMethod      string  `json:"settlement_method" form:"settlement_method"`

	// Timing
	ScheduledFor *time.Time `json:"scheduled_for,omitempty" form:"scheduled_for"`

	Description string `json:"description,omitempty" form:"description"`
}

// DeliveryCallUpdateStatusRequest updates a delivery call's status.
type DeliveryCallUpdateStatusRequest struct {
	Status     string `json:"status" binding:"required"` // available, active, in_transit, completed, failed, cancelled
	FailReason string `json:"fail_reason,omitempty" form:"fail_reason"`
	FailNote   string `json:"fail_note,omitempty" form:"fail_note"`
	ProofPhoto string `json:"proof_photo,omitempty" form:"proof_photo"`
}

// DeliveryCallResponse is the safe representation of a delivery call.
type DeliveryCallResponse struct {
	ID                  uint   `json:"id"`
	Code                string `json:"code"`
	OrderID             *uint  `json:"order_id,omitempty"`
	BusinessID          uint   `json:"business_id"`
	Tier                string `json:"tier"`
	DeliveryRateID      *uint  `json:"delivery_rate_id,omitempty"`
	LogisticsBusinessID *uint  `json:"logistics_business_id,omitempty"`

	OriginCityID    *uint   `json:"origin_city_id,omitempty"`
	PickupLatitude  float64 `json:"pickup_latitude"`
	PickupLongitude float64 `json:"pickup_longitude"`
	Address         string  `json:"address"`

	DestCityID    *uint   `json:"dest_city_id,omitempty"`
	DestLatitude  float64 `json:"dest_latitude"`
	DestLongitude float64 `json:"dest_longitude"`
	DestAddress   string  `json:"dest_address"`

	WeightKg           float64 `json:"weight_kg"`
	DistanceKm         float64 `json:"distance_km"`
	IsNightDelivery    bool    `json:"is_night_delivery"`
	HasPackaging       bool    `json:"has_packaging"`
	IsDoorstepDelivery bool    `json:"is_doorstep_delivery"`
	DeliveryFee        float64 `json:"delivery_fee"`
	CurrencyCode       string  `json:"currency_code"`

	DriverID      *uint  `json:"driver_id,omitempty"`
	CustomerID    *uint  `json:"customer_id,omitempty"`
	CustomerName  string `json:"customer_name"`
	CustomerPhone string `json:"customer_phone"`

	AgentPaidCashAtPickup     bool    `json:"agent_paid_cash_at_pickup"`
	TotalCustomerCollect      float64 `json:"total_customer_collect"`
	SettlementMethod          string  `json:"settlement_method"`
	CashCollectedFromCustomer float64 `json:"cash_collected_from_customer"`
	AgentNetEarnings          float64 `json:"agent_net_earnings"`
	PlatformCommission        float64 `json:"platform_commission"`
	SubscriptionType          string  `json:"subscription_type"`

	Status       string     `json:"status"`
	ProofPhoto   string     `json:"proof_photo,omitempty"`
	FailReason   string     `json:"fail_reason,omitempty"`
	FailNote     string     `json:"fail_note,omitempty"`
	ScheduledFor *time.Time `json:"scheduled_for,omitempty"`
	AcceptedAt   *time.Time `json:"accepted_at,omitempty"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`

	Description string `json:"description,omitempty"`

	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// LogisticsBusinessSummary is a compact summary of the logistics business handling a delivery call.
type LogisticsBusinessSummary struct {
	ID            uint    `json:"id"`
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	PhoneNumber   string  `json:"phone_number"`
	Rating        float64 `json:"rating"`
	ReviewCount   int     `json:"review_count"`
	IsAvailable   bool    `json:"is_available"`
	VehicleType   string  `json:"vehicle_type,omitempty"`
	VehicleNumber string  `json:"vehicle_number,omitempty"`
	Latitude      float64 `json:"latitude"`
	Longitude     float64 `json:"longitude"`
}

// ---------------------------------------------------------------
// Logistics Business Delivery Rate DTOs
// ---------------------------------------------------------------

// LogisticsBusinessInfo represents a business account that offers logistics/delivery services.
type LogisticsBusinessInfo struct {
	ID                 uint    `json:"id"`
	Code               string  `json:"code"`
	Login              string  `json:"login"`
	Name               string  `json:"name"`
	Description        string  `json:"description,omitempty"`
	Logo               string  `json:"logo,omitempty"`
	Banner             string  `json:"banner,omitempty"`
	PrimaryPhoneNumber string  `json:"primary_phone_number"`
	Email              string  `json:"email,omitempty"`
	Rating             float64 `json:"rating"`
	ReviewCount        int     `json:"review_count"`
	IsLogistics        bool    `json:"is_logistics"`
	LogisticsAvailable bool    `json:"logistics_available"`
	LogisticsFleetSize int     `json:"logistics_fleet_size"`
	IsOpen             bool    `json:"is_open"`
	CityID             *uint   `json:"city_id,omitempty"`
	CityName           string  `json:"city_name,omitempty"`
	CountryID          *uint   `json:"country_id,omitempty"`
	CountryName        string  `json:"country_name,omitempty"`
	Latitude           float64 `json:"latitude"`
	Longitude          float64 `json:"longitude"`
	Address            string  `json:"address"`
}

// LogisticsBusinessRateListResponse combines a logistics business with its available delivery rates.
type LogisticsBusinessRateListResponse struct {
	Business LogisticsBusinessInfo           `json:"business"`
	Rates    []LogisticsBusinessRateResponse `json:"rates"`
}

// LogisticsDeliveryCallCreateRequest creates a delivery call using a specific logistics business.
type LogisticsDeliveryCallCreateRequest struct {
	// Order being delivered (optional)
	OrderID *uint `json:"order_id,omitempty" form:"order_id"`

	// Logistics business that will handle this delivery
	LogisticsBusinessID uint `json:"logistics_business_id" binding:"required"`

	Tier           string `json:"tier" form:"tier" binding:"required"` // STANDARD, EXPRESS, SAME_DAY, NIGHT, SCHEDULED
	DeliveryRateID *uint  `json:"delivery_rate_id,omitempty" form:"delivery_rate_id"`

	// Origin (defaults to logistics business origin if not provided)
	OriginCityID    *uint   `json:"origin_city_id,omitempty" form:"origin_city_id"`
	PickupLatitude  float64 `json:"pickup_latitude" form:"pickup_latitude"`
	PickupLongitude float64 `json:"pickup_longitude" form:"pickup_longitude"`
	Address         string  `json:"address" form:"address" binding:"required"`

	// Destination
	DestCityID    *uint   `json:"dest_city_id,omitempty" form:"dest_city_id"`
	DestLatitude  float64 `json:"dest_latitude" form:"dest_latitude"`
	DestLongitude float64 `json:"dest_longitude" form:"dest_longitude"`
	DestAddress   string  `json:"dest_address" form:"dest_address" binding:"required"`

	// Pricing
	WeightKg           float64 `json:"weight_kg" form:"weight_kg" binding:"required,gt=0"`
	DistanceKm         float64 `json:"distance_km" form:"distance_km"`
	IsNightDelivery    bool    `json:"is_night_delivery" form:"is_night_delivery"`
	HasPackaging       bool    `json:"has_packaging" form:"has_packaging"`
	IsDoorstepDelivery bool    `json:"is_doorstep_delivery" form:"is_doorstep_delivery"`
	DeliveryFee        float64 `json:"delivery_fee" form:"delivery_fee"`
	CurrencyCode       string  `json:"currency_code" form:"currency_code" binding:"required,len=3"`

	// Customer
	CustomerName  string `json:"customer_name" form:"customer_name" binding:"required"`
	CustomerPhone string `json:"customer_phone" form:"customer_phone" binding:"required"`
	CustomerID    *uint  `json:"customer_id,omitempty" form:"customer_id"`

	// Cash & Settlement
	AgentPaidCashAtPickup bool    `json:"agent_paid_cash_at_pickup" form:"agent_paid_cash_at_pickup"`
	TotalCustomerCollect  float64 `json:"total_customer_collect" form:"total_customer_collect"`
	SettlementMethod      string  `json:"settlement_method" form:"settlement_method"`

	// Timing
	ScheduledFor *time.Time `json:"scheduled_for,omitempty" form:"scheduled_for"`

	Description string `json:"description,omitempty" form:"description"`
}

// ---------------------------------------------------------------
// Helper types
// ---------------------------------------------------------------

// Ensure uuid is referenced to avoid unused import in some builds.
var _ = uuid.Nil

// Ensure delivery types are referenced.
var _ = delivery.DeliveryCall{}
var _ = delivery.DeliveryRate{}
var _ = delivery.DeliveryZone{}

// Ensure location types are referenced.
var _ = location.LocationType("")
