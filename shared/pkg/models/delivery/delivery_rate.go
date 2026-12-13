package delivery

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"

	"gorm.io/gorm"
)

type DeliveryTier string

const (
	TierStandard  DeliveryTier = "STANDARD"
	TierExpress   DeliveryTier = "EXPRESS"
	TierSameDay   DeliveryTier = "SAME_DAY"
	TierNight     DeliveryTier = "NIGHT"
	TierScheduled DeliveryTier = "SCHEDULED"
)

func (t DeliveryTier) Valid() bool {
	switch t {
	case TierStandard, TierExpress, TierSameDay, TierNight, TierScheduled:
		return true
	}
	return false
}

const (
	DefaultNightStartHour       = 22
	DefaultNightEndHour         = 7
	DefaultNightPriceMultiplier = 1.4
	DefaultRateCurrency         = "TMT"
)

// ErrOverMaxWeight is returned by Calculate when a parcel exceeds MaxWeightKg.
var ErrOverMaxWeight = errors.New("parcel exceeds the rate's maximum weight")

// DeliveryRate is the single source of delivery_agent pricing. It supports:
//  1. Intra-location delivery_agent (within one city / zone / district)
//  2. Inter-zone / inter-location delivery_agent (e.g. Gökdepe zone → Aşgabat zone)
//  3. Category-specific tariffs
//  4. Day / night rates with a configurable night window
//  5. Packaging and doorstep surcharges
//  6. Weight and distance pricing with free allowances
//  7. Platform defaults (BusinessID nil) or logistics-business overrides
//
// Origin and destination can be given either as explicit zone links
// (OriginZoneID / DestZoneID) or generically (OriginType + OriginID). For ZONE
// types BeforeSave keeps both forms in sync. OriginID 0 means "any origin".
type DeliveryRate struct {
	gorm.Model

	BusinessID *uint                  `json:"business_id,omitempty" form:"business_id" gorm:"index:idx_delivery_rate_lookup;index;index:idx_delivery_rate_route,priority:3,where:is_active = true AND deleted_at IS NULL"`
	Business   *users.BusinessAccount `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	OriginZoneID *uint                 `json:"origin_zone_id,omitempty" form:"origin_zone_id" gorm:"index:idx_delivery_rate_lookup;index"`
	OriginZone   *DeliveryZone         `json:"origin_zone,omitempty" gorm:"foreignKey:OriginZoneID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	OriginType   location.LocationType `json:"origin_type" form:"origin_type" gorm:"type:varchar(32);not null;default:'ZONE';index:idx_delivery_rate_lookup;index"`
	OriginID     uint                  `json:"origin_id" form:"origin_id" gorm:"not null;default:0;index:idx_delivery_rate_lookup;index;index:idx_delivery_rate_route,priority:1,where:is_active = true AND deleted_at IS NULL"`

	DestZoneID      *uint                  `json:"dest_zone_id,omitempty" form:"dest_zone_id" gorm:"index:idx_delivery_rate_lookup;index"`
	DestZone        *DeliveryZone          `json:"dest_zone,omitempty" gorm:"foreignKey:DestZoneID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	DestinationType *location.LocationType `json:"destination_type,omitempty" form:"destination_type" gorm:"type:varchar(32);index:idx_delivery_rate_lookup;index"`
	DestinationID   *uint                  `json:"destination_id,omitempty" form:"destination_id" gorm:"index:idx_delivery_rate_lookup;index;index:idx_delivery_rate_route,priority:2,where:is_active = true AND deleted_at IS NULL"`

	// IsWithinLocation: the rate applies only inside the origin location itself.
	IsWithinLocation bool `json:"is_within_location" form:"is_within_location" gorm:"default:false;index:idx_delivery_rate_lookup;index"`
	// IsBidirectional: A→B also prices B→A (e.g. Aşgabat ↔ Gökdepe).
	IsBidirectional bool         `json:"is_bidirectional" form:"is_bidirectional" gorm:"default:true"`
	IsActive        bool         `json:"is_active" form:"is_active" gorm:"default:true;index"`
	Priority        int          `json:"priority" form:"priority" gorm:"default:0;index"`
	Tier            DeliveryTier `json:"tier" form:"tier" gorm:"type:varchar(32);not null;default:'STANDARD';index:idx_delivery_rate_lookup;index;index:idx_delivery_rate_route,priority:4,where:is_active = true AND deleted_at IS NULL"`

	BasePrice      float64 `json:"base_price" form:"base_price" gorm:"type:decimal(10,2);not null;default:0.00"`
	DayBasePrice   float64 `json:"day_base_price" form:"day_base_price" gorm:"type:decimal(10,2);default:0.00"`     // Gündizki esasy baha
	NightBasePrice float64 `json:"night_base_price" form:"night_base_price" gorm:"type:decimal(10,2);default:0.00"` // Gijeki esasy baha
	NightStartHour int     `json:"night_start_hour" form:"night_start_hour" gorm:"default:22"`                      // Gijeki wagt başlangyjy (22:00)
	NightEndHour   int     `json:"night_end_hour" form:"night_end_hour" gorm:"default:6"`                           // Gijeki wagt gutarşy (06:00)

	HasDoorstepFee bool    `json:"has_doorstep_fee" form:"has_doorstep_fee" gorm:"default:false"`
	DoorstepFee    float64 `json:"doorstep_fee" form:"doorstep_fee" gorm:"type:decimal(10,2);default:0.00"` // Gapysyna eltip bermek tölegi

	HasWeightPricing      bool    `json:"has_weight_pricing" form:"has_weight_pricing" gorm:"default:false"`
	PricePerKg            float64 `json:"price_per_kg,omitempty" form:"price_per_kg" gorm:"type:decimal(10,2);default:0.00"`
	FreeWeightKg          float64 `json:"free_weight_kg,omitempty" form:"free_weight_kg" gorm:"type:decimal(10,2);default:0.00"`
	PricePerKm            float64 `json:"price_per_km,omitempty" form:"price_per_km" gorm:"type:decimal(10,2);default:0.00"`
	FreeDistanceKm        float64 `json:"free_distance_km,omitempty" form:"free_distance_km" gorm:"type:decimal(10,2);default:0.00"`
	MinPrice              float64 `json:"min_price,omitempty" form:"min_price" gorm:"type:decimal(10,2);default:0.00"`
	MaxPrice              float64 `json:"max_price,omitempty" form:"max_price" gorm:"type:decimal(10,2);default:0.00"`
	FreeDeliveryThreshold float64 `json:"free_delivery_threshold,omitempty" form:"free_delivery_threshold" gorm:"type:decimal(14,2);default:0.00"`
	MaxWeightKg           float64 `json:"max_weight_kg,omitempty" form:"max_weight_kg" gorm:"type:decimal(10,2)"`

	MinDeliveryMinutes int `json:"min_delivery_minutes" form:"min_delivery_minutes" gorm:"default:60"`
	MaxDeliveryMinutes int `json:"max_delivery_minutes" form:"max_delivery_minutes" gorm:"default:120"`

	CurrencyCode string             `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`
	Currency     *location.Currency `json:"currency,omitempty" gorm:"foreignKey:CurrencyCode;references:Code"`

	Notes string `json:"notes,omitempty" form:"notes" gorm:"size:255"`
}

// BeforeSave normalizes the rate; it never fails the write. Request handlers
// should call Prepare + Validate first to turn bad input into a 400.
func (r *DeliveryRate) BeforeSave(*gorm.DB) error {
	r.Prepare()
	return nil
}

// Prepare syncs zone links with the generic origin/destination, fills
// day/night prices, night hours, tier and currency defaults.
func (r *DeliveryRate) Prepare() {
	r.syncOrigin()
	r.syncDestination()

	if r.DayBasePrice <= 0 && r.BasePrice > 0 {
		r.DayBasePrice = r.BasePrice
	} else if r.BasePrice <= 0 && r.DayBasePrice > 0 {
		r.BasePrice = r.DayBasePrice
	}
	if r.NightBasePrice <= 0 && r.DayBasePrice > 0 {
		r.NightBasePrice = round2(r.DayBasePrice * DefaultNightPriceMultiplier)
	}

	// An empty window (start == end) means it was never configured.
	if r.NightStartHour == r.NightEndHour {
		r.NightStartHour, r.NightEndHour = DefaultNightStartHour, DefaultNightEndHour
	}

	r.Tier = DeliveryTier(strings.ToUpper(strings.TrimSpace(string(r.Tier))))
	if r.Tier == "" {
		r.Tier = TierStandard
	}
	r.CurrencyCode = strings.ToUpper(strings.TrimSpace(r.CurrencyCode))
	if r.CurrencyCode == "" {
		r.CurrencyCode = DefaultRateCurrency
	}
	r.Notes = strings.TrimSpace(r.Notes)
}

func (r *DeliveryRate) syncOrigin() {
	r.OriginType = location.LocationType(strings.ToUpper(strings.TrimSpace(string(r.OriginType))))
	switch {
	case r.OriginType != "" && r.OriginType != location.LocationTypeZone && r.OriginID > 0:
		// A non-zone generic origin wins over a stale zone link.
		r.OriginZoneID = nil
	case r.OriginZoneID != nil && *r.OriginZoneID > 0:
		r.OriginType = location.LocationTypeZone
		r.OriginID = *r.OriginZoneID
	case (r.OriginType == "" || r.OriginType == location.LocationTypeZone) && r.OriginID > 0:
		r.OriginType = location.LocationTypeZone
		id := r.OriginID
		r.OriginZoneID = &id
	default:
		if r.OriginType == "" {
			r.OriginType = location.LocationTypeZone
		}
		r.OriginZoneID = nil
	}
}

func (r *DeliveryRate) syncDestination() {
	if r.DestinationType != nil {
		t := location.LocationType(strings.ToUpper(strings.TrimSpace(string(*r.DestinationType))))
		r.DestinationType = &t
		if t == "" {
			r.DestinationType = nil
		}
	}
	hasGenericID := r.DestinationID != nil && *r.DestinationID > 0
	switch {
	case r.DestinationType != nil && *r.DestinationType != location.LocationTypeZone && hasGenericID:
		r.DestZoneID = nil
	case r.DestZoneID != nil && *r.DestZoneID > 0:
		t := location.LocationTypeZone
		id := *r.DestZoneID
		r.DestinationType, r.DestinationID = &t, &id
	case (r.DestinationType == nil || *r.DestinationType == location.LocationTypeZone) && hasGenericID:
		t := location.LocationTypeZone
		id := *r.DestinationID
		r.DestinationType, r.DestZoneID = &t, &id
	default:
		r.DestZoneID, r.DestinationType, r.DestinationID = nil, nil, nil
	}
}

// Validate checks a prepared rate for values that would produce wrong quotes.
func (r *DeliveryRate) Validate() error {
	if !r.Tier.Valid() {
		return fmt.Errorf("tier must be one of %s, %s, %s, %s, %s", TierStandard, TierExpress, TierSameDay, TierNight, TierScheduled)
	}
	if !validLocationType(r.OriginType) {
		return fmt.Errorf("origin_type %q is not a known location type", r.OriginType)
	}
	if r.DestinationType != nil && !validLocationType(*r.DestinationType) {
		return fmt.Errorf("destination_type %q is not a known location type", *r.DestinationType)
	}
	if r.IsWithinLocation && r.DestinationType != nil && r.DestinationID != nil &&
		(*r.DestinationType != r.OriginType || *r.DestinationID != r.OriginID) {
		return errors.New("is_within_location rates cannot have a different destination")
	}
	if r.IsWithinLocation && r.OriginID == 0 {
		return errors.New("is_within_location rates need an origin")
	}
	for name, v := range map[string]float64{
		"base_price": r.BasePrice, "day_base_price": r.DayBasePrice, "night_base_price": r.NightBasePrice,
		"doorstep_fee": r.DoorstepFee, "price_per_kg": r.PricePerKg, "max_weight_kg": r.MaxWeightKg,
		"free_weight_kg": r.FreeWeightKg, "price_per_km": r.PricePerKm, "free_distance_km": r.FreeDistanceKm,
		"min_price": r.MinPrice, "max_price": r.MaxPrice, "free_delivery_threshold": r.FreeDeliveryThreshold,
	} {
		if v < 0 {
			return fmt.Errorf("%s cannot be negative", name)
		}
	}
	if r.NightStartHour < 0 || r.NightStartHour > 23 || r.NightEndHour < 0 || r.NightEndHour > 23 {
		return errors.New("night_start_hour and night_end_hour must be between 0 and 23")
	}
	if r.MinDeliveryMinutes < 0 || r.MaxDeliveryMinutes < 0 {
		return errors.New("delivery_agent minutes cannot be negative")
	}
	if r.MaxDeliveryMinutes > 0 && r.MinDeliveryMinutes > r.MaxDeliveryMinutes {
		return errors.New("min_delivery_minutes cannot exceed max_delivery_minutes")
	}
	if r.HasDoorstepFee && r.DoorstepFee <= 0 {
		return errors.New("has_doorstep_fee needs doorstep_fee > 0")
	}
	if r.HasWeightPricing && r.PricePerKg <= 0 {
		return errors.New("has_weight_pricing needs price_per_kg > 0")
	}
	if len(r.CurrencyCode) != 3 {
		return errors.New("currency_code must be a 3-letter code")
	}
	return nil
}

// IsIntraLocation reports whether the rate applies strictly within one location.
func (r *DeliveryRate) IsIntraLocation() bool {
	if r.IsWithinLocation || r.DestinationID == nil || r.DestinationType == nil {
		return true
	}
	return r.OriginType == *r.DestinationType && r.OriginID == *r.DestinationID
}

// IsNightHour reports whether hour (0–23) falls in the night window,
// handling windows that wrap past midnight (22 → 6).
func (r *DeliveryRate) IsNightHour(hour int) bool {
	start, end := r.NightStartHour, r.NightEndHour
	if start == end {
		start, end = DefaultNightStartHour, DefaultNightEndHour
	}
	if start > end {
		return hour >= start || hour < end
	}
	return hour >= start && hour < end
}

// BasePriceFor returns the day or night base price, falling back sensibly when unset.
func (r *DeliveryRate) BasePriceFor(night bool) float64 {
	day := r.DayBasePrice
	if day <= 0 {
		day = r.BasePrice
	}
	if !night {
		return day
	}
	if r.NightBasePrice > 0 {
		return r.NightBasePrice
	}
	return round2(day * DefaultNightPriceMultiplier)
}

// RateQuery describes a shipment to price against a DeliveryRate.
type RateQuery struct {
	WeightKg     float64
	DistanceKm   float64
	OrderAmount  float64   // compared with FreeDeliveryThreshold
	At           time.Time // zero = now; used when Night is nil
	Night        *bool     // forces day/night; overrides At
	Packaging    bool
	PackageCount int // defaults to 1
	Doorstep     bool
	Multiplier   float64 // surge; 0 or 1 = none, applied to the delivery_agent part only
}

// RateBreakdown is the itemized result of Calculate. All amounts are rounded to 2 decimals.
type RateBreakdown struct {
	Base         float64 `json:"base"`
	WeightFee    float64 `json:"weight_fee"`
	DistanceFee  float64 `json:"distance_fee"`
	Delivery     float64 `json:"delivery_agent"` // base + weight + distance, after surge, min price and free threshold
	PackagingFee float64 `json:"packaging_fee"`
	DoorstepFee  float64 `json:"doorstep_fee"`
	Total        float64 `json:"total"`
	IsNight      bool    `json:"is_night"`
	FreeDelivery bool    `json:"free_delivery"`
	Currency     string  `json:"currency"`
	MinMinutes   int     `json:"min_minutes"`
	MaxMinutes   int     `json:"max_minutes"`
}

// Calculate prices q with this rate. The free-delivery_agent threshold waives the
// delivery_agent part only; packaging and doorstep surcharges still apply.
func (r *DeliveryRate) Calculate(q RateQuery) (RateBreakdown, error) {
	if r.MaxWeightKg > 0 && q.WeightKg > r.MaxWeightKg {
		return RateBreakdown{}, fmt.Errorf("%w (%.2f kg > %.2f kg)", ErrOverMaxWeight, q.WeightKg, r.MaxWeightKg)
	}

	night := r.Tier == TierNight
	switch {
	case q.Night != nil:
		night = *q.Night
	case !night:
		at := q.At
		if at.IsZero() {
			at = time.Now()
		}
		night = r.IsNightHour(at.Hour())
	}

	b := RateBreakdown{
		Base:       r.BasePriceFor(night),
		IsNight:    night,
		Currency:   r.CurrencyCode,
		MinMinutes: r.MinDeliveryMinutes,
		MaxMinutes: r.MaxDeliveryMinutes,
	}
	if r.HasWeightPricing && q.WeightKg > r.FreeWeightKg {
		b.WeightFee = round2((q.WeightKg - r.FreeWeightKg) * r.PricePerKg)
	}
	if q.DistanceKm > r.FreeDistanceKm {
		b.DistanceFee = round2((q.DistanceKm - r.FreeDistanceKm) * r.PricePerKm)
	}
	if b.Currency == "" {
		b.Currency = DefaultRateCurrency
	}

	delivery := b.Base + b.WeightFee + b.DistanceFee
	if q.Multiplier > 0 {
		delivery *= q.Multiplier
	}

	freeDelivery := r.FreeDeliveryThreshold > 0 && q.OrderAmount >= r.FreeDeliveryThreshold
	if freeDelivery {
		delivery = 0
	} else {
		if r.MinPrice > 0 && delivery < r.MinPrice {
			delivery = r.MinPrice
		}
		if r.MaxPrice > 0 && delivery > r.MaxPrice {
			delivery = r.MaxPrice
		}
	}
	b.Delivery = round2(delivery)
	b.FreeDelivery = freeDelivery

	if q.Doorstep && r.HasDoorstepFee {
		b.DoorstepFee = round2(r.DoorstepFee)
	}
	b.Total = round2(b.Delivery + b.PackagingFee + b.DoorstepFee)
	return b, nil
}

func validLocationType(t location.LocationType) bool {
	switch t {
	case location.LocationTypeZone, location.LocationTypeStreet, location.LocationTypeVillage,
		location.LocationTypeDistrict, location.LocationTypeCity, location.LocationTypeState,
		location.LocationTypeCountry:
		return true
	}
	return false
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
