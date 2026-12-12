package vendors

import (
	"caravan/pkg/models/location"
)

// VendorDeliveryOriginRequest is the payload for setting vendor delivery origin.
type VendorDeliveryOriginRequest struct {
	Latitude  float64 `json:"latitude" form:"latitude" binding:"required"`
	Longitude float64 `json:"longitude" form:"longitude" binding:"required"`
	Address   string  `json:"address,omitempty" form:"address"`
}

// VendorDeliveryZoneCreateRequest is the payload for creating a delivery zone.
type VendorDeliveryZoneCreateRequest struct {
	Name        string              `json:"name" form:"name" binding:"required"`
	Description string              `json:"description,omitempty" form:"description"`
	Polygon     []location.GeoPoint `json:"polygon" form:"polygon" binding:"required"`
	MinOrder    float64             `json:"min_order,omitempty" form:"min_order"`
	MaxDistance float64             `json:"max_distance,omitempty" form:"max_distance"`
	IsActive    *bool               `json:"is_active,omitempty" form:"is_active"`
}

// VendorDeliveryZoneUpdateRequest is the payload for updating a delivery zone.
type VendorDeliveryZoneUpdateRequest struct {
	Name        *string              `json:"name,omitempty" form:"name"`
	Description *string              `json:"description,omitempty" form:"description"`
	Polygon     []location.GeoPoint  `json:"polygon,omitempty" form:"polygon"`
	MinOrder    *float64             `json:"min_order,omitempty" form:"min_order"`
	MaxDistance *float64             `json:"max_distance,omitempty" form:"max_distance"`
	IsActive    *bool                `json:"is_active,omitempty" form:"is_active"`
}

// VendorDeliveryRateCreateRequest is the payload for creating a delivery rate.
type VendorDeliveryRateCreateRequest struct {
	ZoneID      uint    `json:"zone_id" form:"zone_id" binding:"required"`
	Name        string  `json:"name" form:"name" binding:"required"`
	BaseFee     float64 `json:"base_fee" form:"base_fee" binding:"required,gte=0"`
	PerKmFee    float64 `json:"per_km_fee" form:"per_km_fee" binding:"gte=0"`
	PerKgFee    float64 `json:"per_kg_fee" form:"per_kg_fee" binding:"gte=0"`
	MinFee      float64 `json:"min_fee" form:"min_fee" binding:"gte=0"`
	MaxFee      float64 `json:"max_fee,omitempty" form:"max_fee"`
	FreeFrom    float64 `json:"free_from,omitempty" form:"free_from"`
	IsActive    *bool   `json:"is_active,omitempty" form:"is_active"`
}

// VendorDeliveryRateUpdateRequest is the payload for updating a delivery rate.
type VendorDeliveryRateUpdateRequest struct {
	Name        *string  `json:"name,omitempty" form:"name"`
	BaseFee     *float64 `json:"base_fee,omitempty" form:"base_fee"`
	PerKmFee    *float64 `json:"per_km_fee,omitempty" form:"per_km_fee"`
	PerKgFee    *float64 `json:"per_kg_fee,omitempty" form:"per_kg_fee"`
	MinFee      *float64 `json:"min_fee,omitempty" form:"min_fee"`
	MaxFee      *float64 `json:"max_fee,omitempty" form:"max_fee"`
	FreeFrom    *float64 `json:"free_from,omitempty" form:"free_from"`
	IsActive    *bool    `json:"is_active,omitempty" form:"is_active"`
}

// VendorDeliveryCallCreateRequest is the payload for creating a delivery call.
type VendorDeliveryCallCreateRequest struct {
	OrderID            uint    `json:"order_id" form:"order_id" binding:"required"`
	LogisticsBusinessID *uint  `json:"logistics_business_id,omitempty" form:"logistics_business_id"`
	PickupAddress      string  `json:"pickup_address" form:"pickup_address" binding:"required"`
	PickupLatitude     float64 `json:"pickup_latitude" form:"pickup_latitude" binding:"required"`
	PickupLongitude    float64 `json:"pickup_longitude" form:"pickup_longitude" binding:"required"`
	DeliveryAddress    string  `json:"delivery_address" form:"delivery_address" binding:"required"`
	DeliveryLatitude   float64 `json:"delivery_latitude" form:"delivery_latitude" binding:"required"`
	DeliveryLongitude  float64 `json:"delivery_longitude" form:"delivery_longitude" binding:"required"`
	PackageWeight      float64 `json:"package_weight,omitempty" form:"package_weight"`
	PackageValue       float64 `json:"package_value,omitempty" form:"package_value"`
	Notes              string  `json:"notes,omitempty" form:"notes"`
}

// VendorDeliveryCallStatusUpdateRequest is the payload for updating a delivery call status.
type VendorDeliveryCallStatusUpdateRequest struct {
	Status       string `json:"status" form:"status" binding:"required"`
	TrackingCode string                      `json:"tracking_code,omitempty" form:"tracking_code"`
	Notes        string                      `json:"notes,omitempty" form:"notes"`
}

// VendorLogisticsDeliveryCallCreateRequest is the payload for logistics business creating a delivery call.
type VendorLogisticsDeliveryCallCreateRequest struct {
	LogisticsBusinessID uint    `json:"logistics_business_id" form:"logistics_business_id" binding:"required"`
	OrderID             uint    `json:"order_id" form:"order_id" binding:"required"`
	PickupAddress       string  `json:"pickup_address" form:"pickup_address" binding:"required"`
	PickupLatitude      float64 `json:"pickup_latitude" form:"pickup_latitude" binding:"required"`
	PickupLongitude     float64 `json:"pickup_longitude" form:"pickup_longitude" binding:"required"`
	DeliveryAddress     string  `json:"delivery_address" form:"delivery_address" binding:"required"`
	DeliveryLatitude    float64 `json:"delivery_latitude" form:"delivery_latitude" binding:"required"`
	DeliveryLongitude   float64 `json:"delivery_longitude" form:"delivery_longitude" binding:"required"`
	PackageWeight       float64 `json:"package_weight,omitempty" form:"package_weight"`
	PackageValue        float64 `json:"package_value,omitempty" form:"package_value"`
	Notes               string  `json:"notes,omitempty" form:"notes"`
}

// VendorLogisticsBusinessRate represents a logistics business rate for vendor.
type VendorLogisticsBusinessRate struct {
	BusinessID   uint    `json:"business_id"`
	BusinessName string  `json:"business_name"`
	BaseFee      float64 `json:"base_fee"`
	PerKmFee     float64 `json:"per_km_fee"`
	PerKgFee     float64 `json:"per_kg_fee"`
	MinFee       float64 `json:"min_fee"`
	MaxFee       float64 `json:"max_fee"`
	FreeFrom     float64 `json:"free_from"`
	IsActive     bool    `json:"is_active"`
}

// VendorDeliveryPriceCalculateRequest is the payload for calculating delivery price.
type VendorDeliveryPriceCalculateRequest struct {
	PickupLatitude   float64 `json:"pickup_latitude" form:"pickup_latitude" binding:"required"`
	PickupLongitude  float64 `json:"pickup_longitude" form:"pickup_longitude" binding:"required"`
	DeliveryLatitude float64 `json:"delivery_latitude" form:"delivery_latitude" binding:"required"`
	DeliveryLongitude float64 `json:"delivery_longitude" form:"delivery_longitude" binding:"required"`
	PackageWeight    float64 `json:"package_weight,omitempty" form:"package_weight"`
	PackageValue     float64 `json:"package_value,omitempty" form:"package_value"`
	ZoneID           *uint   `json:"zone_id,omitempty" form:"zone_id"`
	LogisticsBusinessID *uint `json:"logistics_business_id,omitempty" form:"logistics_business_id"`
}

// VendorDeliveryPriceCalculateResponse is the response for delivery price calculation.
type VendorDeliveryPriceCalculateResponse struct {
	EstimatedFee     float64 `json:"estimated_fee"`
	CurrencyCode     string  `json:"currency_code"`
	DistanceKm       float64 `json:"distance_km"`
	ZoneName         string  `json:"zone_name,omitempty"`
	LogisticsName    string  `json:"logistics_name,omitempty"`
	Breakdown        map[string]float64 `json:"breakdown,omitempty"`
}