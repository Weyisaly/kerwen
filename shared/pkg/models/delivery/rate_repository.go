package delivery

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"caravan/shared/pkg/models/location"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrNoApplicableRate means every fallback level was searched without a match.
	ErrNoApplicableRate = errors.New("no applicable delivery_agent rate")
	// ErrInvalidRateLookup means the lookup input itself is unusable.
	ErrInvalidRateLookup = errors.New("invalid delivery_agent rate lookup")
)

// RateMatchLevel says which fallback level produced a rate.
type RateMatchLevel string

const (
	RateMatchInterZone     RateMatchLevel = "INTER_ZONE"     // origin → destination (or reverse when bidirectional)
	RateMatchIntraLocation RateMatchLevel = "INTRA_LOCATION" // within the origin zone
	RateMatchDefault       RateMatchLevel = "DEFAULT"        // no route: origin_id = 0 and no destination
)

// RateLookup is the input to FindApplicableRate.
type RateLookup struct {
	OriginZoneID uint
	DestZoneID   uint         // 0 = same as origin (intra-location)
	BusinessID   *uint        // nil = platform rates only
	Tier         DeliveryTier // "" = STANDARD
	CategoryID   *uint        // nil = only rates without a category

	// FallbackToStandardTier also accepts STANDARD rates when none exist for Tier.
	FallbackToStandardTier bool
	// BusinessOnly never falls back to platform (BusinessID IS NULL) rates.
	BusinessOnly bool
}

// RateMatch is the winning rate plus how it was found.
type RateMatch struct {
	Rate     *DeliveryRate  `json:"rate"`
	Level    RateMatchLevel `json:"level"`
	Platform bool           `json:"platform"` // true when the rate is a global platform default
	Reversed bool           `json:"reversed"` // matched B→A through IsBidirectional
	// Zones actually searched, after resolving administrative overrides.
	OriginZoneID uint `json:"origin_zone_id"`
	DestZoneID   uint `json:"dest_zone_id"`
}

// RateRepository queries DeliveryRate rows.
type RateRepository struct {
	db *gorm.DB
}

func NewRateRepository(db *gorm.DB) *RateRepository {
	return &RateRepository{db: db}
}

// FindApplicableRate returns the single best active rate for a delivery_agent.
//
// Zones are first mapped to their operational zone (DeliveryZone.OperationalZoneID),
// so an administrative override such as Gurtly prices as its Aşgabat parent.
// Then, for the business scope first and the platform scope second:
//
//  1. Inter-zone: origin → dest, or dest → origin when IsBidirectional (origin ≠ dest only)
//  2. Intra-location: IsWithinLocation, or origin == dest on the rate (origin = dest only)
//  3. Default: a route-less rate (origin_id = 0, no destination)
//
// Within a level: category-specific beats generic, the requested tier beats
// STANDARD, forward beats reversed, then Priority DESC and ID ASC.
//
// Matching uses the generic origin/destination columns, which BeforeSave keeps
// in sync with OriginZoneID/DestZoneID, so legacy rows with only one form match too.
func (r *RateRepository) FindApplicableRate(ctx context.Context, l RateLookup) (*RateMatch, error) {
	if l.OriginZoneID == 0 {
		return nil, fmt.Errorf("%w: origin zone is required", ErrInvalidRateLookup)
	}
	tier := DeliveryTier(strings.ToUpper(strings.TrimSpace(string(l.Tier))))
	if tier == "" {
		tier = TierStandard
	}
	if !tier.Valid() {
		return nil, fmt.Errorf("%w: unknown tier %q", ErrInvalidRateLookup, l.Tier)
	}
	hasBusiness := l.BusinessID != nil && *l.BusinessID > 0
	if l.BusinessOnly && !hasBusiness {
		return nil, fmt.Errorf("%w: BusinessOnly needs a business id", ErrInvalidRateLookup)
	}

	destID := l.DestZoneID
	if destID == 0 {
		destID = l.OriginZoneID
	}
	origin, dest, err := r.operationalZones(ctx, l.OriginZoneID, destID)
	if err != nil {
		return nil, err
	}

	tiers := []DeliveryTier{tier}
	if l.FallbackToStandardTier && tier != TierStandard {
		tiers = append(tiers, TierStandard)
	}

	var scopes []*uint
	if hasBusiness {
		scopes = append(scopes, l.BusinessID)
	}
	if !l.BusinessOnly {
		scopes = append(scopes, nil)
	}

	levels := []RateMatchLevel{RateMatchInterZone, RateMatchDefault}
	if origin == dest {
		levels = []RateMatchLevel{RateMatchIntraLocation, RateMatchDefault}
	}

	for _, businessID := range scopes {
		for _, level := range levels {
			rate, err := r.findAtLevel(ctx, level, businessID, origin, dest, tiers, l.CategoryID)
			if err != nil {
				return nil, err
			}
			if rate != nil {
				return &RateMatch{
					Rate:         rate,
					Level:        level,
					Platform:     businessID == nil,
					Reversed:     level == RateMatchInterZone && rate.OriginID != origin,
					OriginZoneID: origin,
					DestZoneID:   dest,
				}, nil
			}
		}
	}
	return nil, fmt.Errorf("%w: zone %d → %d, tier %s", ErrNoApplicableRate, origin, dest, tier)
}

func (r *RateRepository) findAtLevel(ctx context.Context, level RateMatchLevel, businessID *uint, origin, dest uint, tiers []DeliveryTier, categoryID *uint) (*DeliveryRate, error) {
	q := r.db.WithContext(ctx).
		Model(&DeliveryRate{}).
		Where("is_active = ?", true).
		Where("tier IN ?", tiers)

	if businessID != nil {
		q = q.Where("business_id = ?", *businessID)
	} else {
		q = q.Where("business_id IS NULL")
	}

	// One parameterized ORDER BY: GORM drops clause.OrderBy expressions once
	// further Order calls are merged in. Boolean keys sort false (preferred) first.
	var order []string
	var orderVars []any
	if categoryID != nil && *categoryID > 0 {
		q = q.Where("(delivery_category_id = ? OR delivery_category_id IS NULL)", *categoryID)
		order = append(order, "delivery_category_id IS NULL")
	} else {
		q = q.Where("delivery_category_id IS NULL")
	}

	switch level {
	case RateMatchInterZone:
		q = q.Where("is_within_location = ?", false).
			Where("origin_type = ? AND destination_type = ?", location.LocationTypeZone, location.LocationTypeZone).
			Where("((origin_id = ? AND destination_id = ?) OR (is_bidirectional = ? AND origin_id = ? AND destination_id = ?))",
				origin, dest, true, dest, origin)
	case RateMatchIntraLocation:
		q = q.Where("origin_type = ? AND origin_id = ?", location.LocationTypeZone, origin).
			Where("(is_within_location = ? OR (destination_type = ? AND destination_id = ?))",
				true, location.LocationTypeZone, origin)
	case RateMatchDefault:
		q = q.Where("origin_id = ? AND destination_id IS NULL AND is_within_location = ?", 0, false)
	}

	if len(tiers) > 1 {
		order = append(order, "tier <> ?")
		orderVars = append(orderVars, tiers[0])
	}
	if level == RateMatchInterZone {
		order = append(order, "origin_id <> ?")
		orderVars = append(orderVars, origin)
	}
	order = append(order, "priority DESC", "id ASC")
	q = q.Order(clause.OrderBy{Expression: clause.Expr{SQL: strings.Join(order, ", "), Vars: orderVars, WithoutParentheses: true}})

	var rates []DeliveryRate
	if err := q.Limit(1).Find(&rates).Error; err != nil {
		return nil, fmt.Errorf("query %s delivery_agent rate: %w", strings.ToLower(string(level)), err)
	}
	if len(rates) == 0 {
		return nil, nil
	}
	return &rates[0], nil
}

// operationalZones maps both zones to the zone used for pricing and dispatch.
func (r *RateRepository) operationalZones(ctx context.Context, originID, destID uint) (uint, uint, error) {
	ids := []uint{originID}
	if destID != originID {
		ids = append(ids, destID)
	}
	var zones []DeliveryZone
	if err := r.db.WithContext(ctx).
		Select("id", "is_administrative_override", "override_parent_zone_id").
		Where("id IN ?", ids).
		Find(&zones).Error; err != nil {
		return 0, 0, fmt.Errorf("load delivery_agent zones: %w", err)
	}
	resolved := make(map[uint]uint, len(zones))
	for i := range zones {
		resolved[zones[i].ID] = zones[i].OperationalZoneID()
	}
	origin, ok := resolved[originID]
	if !ok {
		return 0, 0, fmt.Errorf("%w: origin zone %d not found", ErrInvalidRateLookup, originID)
	}
	dest, ok := resolved[destID]
	if !ok {
		return 0, 0, fmt.Errorf("%w: destination zone %d not found", ErrInvalidRateLookup, destID)
	}
	return origin, dest, nil
}

// ListRouteRates returns every active rate that could price origin → dest for a
// scope, best first within each level. Useful for admin tooling to see shadowed rules.
func (r *RateRepository) ListRouteRates(ctx context.Context, l RateLookup) ([]RateMatch, error) {
	if l.OriginZoneID == 0 {
		return nil, fmt.Errorf("%w: origin zone is required", ErrInvalidRateLookup)
	}
	destID := l.DestZoneID
	if destID == 0 {
		destID = l.OriginZoneID
	}
	origin, dest, err := r.operationalZones(ctx, l.OriginZoneID, destID)
	if err != nil {
		return nil, err
	}

	q := r.db.WithContext(ctx).Model(&DeliveryRate{}).
		Where("is_active = ?", true).
		Where("origin_type = ?", location.LocationTypeZone)
	if origin == dest {
		q = q.Where(`(
			(origin_id = ? AND (is_within_location = ? OR destination_id = ?)) OR
			(origin_id = 0 AND destination_id IS NULL AND is_within_location = ?)
		)`, origin, true, origin, false)
	} else {
		q = q.Where(`(
			(is_within_location = ? AND origin_id = ? AND destination_id = ?) OR
			(is_within_location = ? AND is_bidirectional = ? AND origin_id = ? AND destination_id = ?) OR
			(origin_id = 0 AND destination_id IS NULL AND is_within_location = ?)
		)`, false, origin, dest, false, true, dest, origin, false)
	}
	if l.BusinessID != nil && *l.BusinessID > 0 {
		if l.BusinessOnly {
			q = q.Where("business_id = ?", *l.BusinessID)
		} else {
			q = q.Where("(business_id = ? OR business_id IS NULL)", *l.BusinessID)
		}
	} else {
		q = q.Where("business_id IS NULL")
	}

	var rates []DeliveryRate
	if err := q.Order("business_id IS NULL").Order("priority DESC").Order("id ASC").Find(&rates).Error; err != nil {
		return nil, fmt.Errorf("list route rates: %w", err)
	}
	out := make([]RateMatch, 0, len(rates))
	for i := range rates {
		rate := &rates[i]
		level := RateMatchDefault
		switch {
		case rate.OriginID != 0 && rate.IsIntraLocation():
			level = RateMatchIntraLocation
		case rate.OriginID != 0:
			level = RateMatchInterZone
		}
		out = append(out, RateMatch{
			Rate:         rate,
			Level:        level,
			Platform:     rate.BusinessID == nil,
			Reversed:     level == RateMatchInterZone && rate.OriginID != origin,
			OriginZoneID: origin,
			DestZoneID:   dest,
		})
	}
	return out, nil
}
