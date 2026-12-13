package delivery

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"gorm.io/gorm"
)

var ErrNoDeliveryCoverage = errors.New("no active delivery zone or rate covers this route")

// CalculateBusinessQuote resolves the route zones and applies the business rate.
func CalculateBusinessQuote(db *gorm.DB, businessID uint, pickupLat, pickupLng, deliveryLat, deliveryLng, weightKg, orderAmount float64, destinationZoneID *uint) (*RateMatch, RateBreakdown, float64, string, error) {
	if businessID == 0 || !validCoordinate(pickupLat, pickupLng) || !validCoordinate(deliveryLat, deliveryLng) || weightKg < 0 || orderAmount < 0 {
		return nil, RateBreakdown{}, 0, "", errors.New("invalid business, coordinates, weight, or order amount")
	}
	var zones []DeliveryZone
	if err := db.Where("is_active = ? AND is_delivery_available = ?", true, true).Order("id ASC").Find(&zones).Error; err != nil {
		return nil, RateBreakdown{}, 0, "", err
	}
	var origin, destination *DeliveryZone
	for i := range zones {
		if origin == nil && zones[i].Contains(pickupLat, pickupLng) {
			origin = &zones[i]
		}
		if destinationZoneID != nil && zones[i].ID == *destinationZoneID {
			destination = &zones[i]
		} else if destination == nil && zones[i].Contains(deliveryLat, deliveryLng) {
			destination = &zones[i]
		}
	}
	if destinationZoneID != nil && destination == nil {
		return nil, RateBreakdown{}, 0, "", fmt.Errorf("destination zone %d is unavailable", *destinationZoneID)
	}
	if origin == nil || destination == nil {
		return nil, RateBreakdown{}, 0, "", ErrNoDeliveryCoverage
	}
	originID, destinationID := origin.OperationalZoneID(), destination.OperationalZoneID()
	business := businessID
	match, err := NewRateRepository(db).FindApplicableRate(context.Background(), RateLookup{
		OriginZoneID: originID, DestZoneID: destinationID, BusinessID: &business,
		Tier: TierStandard, FallbackToStandardTier: true, BusinessOnly: true,
	})
	if err != nil {
		return nil, RateBreakdown{}, 0, destination.ZoneName, err
	}
	distance := haversineKm(pickupLat, pickupLng, deliveryLat, deliveryLng)
	breakdown, err := match.Rate.Calculate(RateQuery{WeightKg: weightKg, DistanceKm: distance, OrderAmount: orderAmount, At: time.Now().UTC(), PackageCount: 1})
	if err != nil {
		return nil, RateBreakdown{}, 0, destination.ZoneName, err
	}
	return match, breakdown, distance, destination.ZoneName, nil
}

func validCoordinate(lat, lng float64) bool {
	return !math.IsNaN(lat) && !math.IsNaN(lng) && !math.IsInf(lat, 0) && !math.IsInf(lng, 0) && lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180 && (lat != 0 || lng != 0)
}

func haversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusKm = 6371.0088
	toRadians := math.Pi / 180
	dLat, dLng := (lat2-lat1)*toRadians, (lng2-lng1)*toRadians
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*toRadians)*math.Cos(lat2*toRadians)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return earthRadiusKm * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
