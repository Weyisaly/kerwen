package logistics

import (
	"time"

	"caravan/pkg/models/delivery"
	"caravan/pkg/models/users"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// PricingRuleType defines the type of pricing rule.
type PricingRuleType string

const (
	PricingRuleTypeSurge        PricingRuleType = "SURGE"
	PricingRuleTypeHoliday      PricingRuleType = "HOLIDAY"
	PricingRuleTypeVolume       PricingRuleType = "VOLUME_DISCOUNT"
	PricingRuleTypeLoyalty      PricingRuleType = "LOYALTY"
	PricingRuleTypeTimeWindow   PricingRuleType = "TIME_WINDOW"
	PricingRuleTypeZonePair     PricingRuleType = "ZONE_PAIR"
	PricingRuleTypeVehicleType  PricingRuleType = "VEHICLE_TYPE"
	PricingRuleTypeCustomerTier PricingRuleType = "CUSTOMER_TIER"
)

// PricingRuleStatus defines the status of a pricing rule.
type PricingRuleStatus string

const (
	PricingRuleStatusActive   PricingRuleStatus = "ACTIVE"
	PricingRuleStatusInactive PricingRuleStatus = "INACTIVE"
	PricingRuleStatusDraft    PricingRuleStatus = "DRAFT"
	PricingRuleStatusExpired  PricingRuleStatus = "EXPIRED"
)

// LogisticsPricingRule represents a dynamic pricing rule for logistics business.
type LogisticsPricingRule struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	Name        string `json:"name" form:"name" gorm:"size:120;not null"`
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`

	Type PricingRuleType `json:"type" form:"type" gorm:"size:32;not null;index"`
	Status PricingRuleStatus `json:"status" form:"status" gorm:"size:24;default:'DRAFT';index"`

	Priority int `json:"priority" form:"priority" gorm:"default:0;index"` // Higher priority = applied first

	// Conditions (all optional, AND logic)
	Conditions datatypes.JSONType[PricingRuleConditions] `json:"conditions" gorm:"type:jsonb"`

	// Pricing modification
	Multiplier float64 `json:"multiplier" form:"multiplier" gorm:"type:decimal(5,2);default:1.00"` // 1.0 = base, 1.5 = +50%
	FixedAmount float64 `json:"fixed_amount" form:"fixed_amount" gorm:"type:decimal(14,2);default:0"` // Flat fee addition

	// Validity period
	ValidFrom *time.Time `json:"valid_from,omitempty" form:"valid_from" gorm:"index"`
	ValidTo   *time.Time `json:"valid_to,omitempty" form:"valid_to" gorm:"index"`

	// Recurrence (for time-window rules)
	RecurrenceRule string `json:"recurrence_rule,omitempty" form:"recurrence_rule" gorm:"size:255"` // RRULE format

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relations
	Business *interface{} `json:"-" gorm:"foreignKey:BusinessID;references:ID"`
}

// PricingRuleConditions defines the conditions for a pricing rule.
type PricingRuleConditions struct {
	// Zone conditions
	OriginZoneIDs   []uint `json:"origin_zone_ids,omitempty"`
	DestZoneIDs     []uint `json:"dest_zone_ids,omitempty"`
	ExcludeZoneIDs  []uint `json:"exclude_zone_ids,omitempty"`

	// Time conditions
	DaysOfWeek      []int `json:"days_of_week,omitempty"`      // 0=Sunday, 6=Saturday
	StartHour       *int  `json:"start_hour,omitempty"`        // 0-23
	EndHour         *int  `json:"end_hour,omitempty"`          // 0-23
	Timezone        string `json:"timezone,omitempty"`         // IANA timezone

	// Order conditions
	MinWeightKg     *float64 `json:"min_weight_kg,omitempty"`
	MaxWeightKg     *float64 `json:"max_weight_kg,omitempty"`
	MinDistanceKm   *float64 `json:"min_distance_km,omitempty"`
	MaxDistanceKm   *float64 `json:"max_distance_km,omitempty"`
	MinOrderValue   *float64 `json:"min_order_value,omitempty"`
	MaxOrderValue   *float64 `json:"max_order_value,omitempty"`

	// Vehicle conditions
	VehicleTypeIDs  []uint `json:"vehicle_type_ids,omitempty"`
	RequiredVehicleFeatures []string `json:"required_vehicle_features,omitempty"` // REFRIGERATED, TAIL_LIFT, etc.

	// Customer conditions
	CustomerTierIDs []uint `json:"customer_tier_ids,omitempty"`
	CustomerIDs     []uint `json:"customer_ids,omitempty"`
	NewCustomersOnly bool `json:"new_customers_only,omitempty"`

	// Tier conditions
	TierIDs []uint `json:"tier_ids,omitempty"` // STANDARD, EXPRESS, SAME_DAY, etc.

	// Custom conditions (extensible)
	Custom map[string]any `json:"custom,omitempty"`
}

// TableName returns the table name.
func (LogisticsPricingRule) TableName() string {
	return "logistics_pricing_rules"
}

// IsActive checks if rule is currently active and valid.
func (r *LogisticsPricingRule) IsActive() bool {
	if r.Status != PricingRuleStatusActive {
		return false
	}
	now := time.Now()
	if r.ValidFrom != nil && now.Before(*r.ValidFrom) {
		return false
	}
	if r.ValidTo != nil && now.After(*r.ValidTo) {
		return false
	}
	return true
}

// Matches checks if a delivery call matches the rule conditions.
func (r *LogisticsPricingRule) Matches(call *delivery.DeliveryCall, customer *users.Customer, vehicle *LogisticsVehicle) bool {
	if !r.IsActive() {
		return false
	}

	cond := r.Conditions.Data()
	// Check if conditions struct is empty (no conditions set)
	if cond.OriginZoneIDs == nil && cond.DestZoneIDs == nil && cond.ExcludeZoneIDs == nil &&
		cond.DaysOfWeek == nil && cond.StartHour == nil && cond.EndHour == nil &&
		cond.MinWeightKg == nil && cond.MaxWeightKg == nil &&
		cond.MinDistanceKm == nil && cond.MaxDistanceKm == nil &&
		cond.MinOrderValue == nil && cond.MaxOrderValue == nil &&
		cond.VehicleTypeIDs == nil && len(cond.RequiredVehicleFeatures) == 0 &&
		cond.CustomerTierIDs == nil && cond.CustomerIDs == nil && !cond.NewCustomersOnly &&
		cond.TierIDs == nil && cond.Custom == nil {
		return true // No conditions = matches all
	}

	// Check zone conditions
	if len(cond.OriginZoneIDs) > 0 {
		found := false
		if call.OriginCityID != nil {
			for _, id := range cond.OriginZoneIDs {
				if *call.OriginCityID == id {
					found = true
					break
				}
			}
		}
		if !found {
			return false
		}
	}

	if len(cond.DestZoneIDs) > 0 {
		found := false
		if call.DestCityID != nil {
			for _, id := range cond.DestZoneIDs {
				if *call.DestCityID == id {
					found = true
					break
				}
			}
		}
		if !found {
			return false
		}
	}

	if len(cond.ExcludeZoneIDs) > 0 {
		if call.OriginCityID != nil {
			for _, id := range cond.ExcludeZoneIDs {
				if *call.OriginCityID == id {
					return false
				}
			}
		}
		if call.DestCityID != nil {
			for _, id := range cond.ExcludeZoneIDs {
				if *call.DestCityID == id {
					return false
				}
			}
		}
	}

	// Check time conditions
	if len(cond.DaysOfWeek) > 0 {
		now := time.Now()
		if cond.Timezone != "" {
			if loc, err := time.LoadLocation(cond.Timezone); err == nil {
				now = now.In(loc)
			}
		}
		weekday := int(now.Weekday())
		found := false
		for _, d := range cond.DaysOfWeek {
			if d == weekday {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if cond.StartHour != nil || cond.EndHour != nil {
		now := time.Now()
		if cond.Timezone != "" {
			if loc, err := time.LoadLocation(cond.Timezone); err == nil {
				now = now.In(loc)
			}
		}
		hour := now.Hour()
		if cond.StartHour != nil && hour < *cond.StartHour {
			return false
		}
		if cond.EndHour != nil && hour >= *cond.EndHour {
			return false
		}
	}

	// Check weight conditions
	if cond.MinWeightKg != nil && call.WeightKg < *cond.MinWeightKg {
		return false
	}
	if cond.MaxWeightKg != nil && call.WeightKg > *cond.MaxWeightKg {
		return false
	}

	// Check distance conditions
	if cond.MinDistanceKm != nil && call.DistanceKm < *cond.MinDistanceKm {
		return false
	}
	if cond.MaxDistanceKm != nil && call.DistanceKm > *cond.MaxDistanceKm {
		return false
	}

	// Check vehicle conditions
	if vehicle != nil && len(cond.VehicleTypeIDs) > 0 {
		found := false
		// VehicleType is string, need to map
		_ = vehicle // placeholder
		// Would need vehicle type mapping
		if !found {
			return false
		}
	}

	// Check customer conditions
	if customer != nil {
		if cond.NewCustomersOnly {
			// Would need to check if customer is new
		}
		if len(cond.CustomerIDs) > 0 {
			found := false
			for _, id := range cond.CustomerIDs {
				if customer.ID == id {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}

	// Check tier conditions
	if len(cond.TierIDs) > 0 {
		found := false
		// Would need tier mapping
		if !found {
			return false
		}
	}

	return true
}

// CalculatePrice applies the rule to a base price.
func (r *LogisticsPricingRule) CalculatePrice(basePrice float64) float64 {
	price := basePrice * r.Multiplier
	price += r.FixedAmount
	return price
}