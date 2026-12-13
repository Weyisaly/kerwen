package utils

import (
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/location"
	"math"

	"gorm.io/gorm"
)

const earthRadiusKm = 6371.0

// HaversineDistanceKm computes the great-circle distance between two coordinates in kilometers.
func HaversineDistanceKm(lat1, lon1, lat2, lon2 float64) float64 {
	dLat := (lat2 - lat1) * (math.Pi / 180.0)
	dLon := (lon2 - lon1) * (math.Pi / 180.0)

	rLat1 := lat1 * (math.Pi / 180.0)
	rLat2 := lat2 * (math.Pi / 180.0)

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Sin(dLon/2)*math.Sin(dLon/2)*math.Cos(rLat1)*math.Cos(rLat2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return earthRadiusKm * c
}

// CalculateDistance is a compatibility alias returning kilometers.
func CalculateDistance(lat1, lon1, lat2, lon2 float64) float64 {
	return HaversineDistanceKm(lat1, lon1, lat2, lon2)
}

// CalculateBearing returns the initial bearing between two points in degrees.
func CalculateBearing(lat1, lon1, lat2, lon2 float64) float64 {
	phi1, phi2 := lat1*math.Pi/180, lat2*math.Pi/180
	deltaLambda := (lon2 - lon1) * math.Pi / 180
	y := math.Sin(deltaLambda) * math.Cos(phi2)
	x := math.Cos(phi1)*math.Sin(phi2) - math.Sin(phi1)*math.Cos(phi2)*math.Cos(deltaLambda)
	bearing := math.Atan2(y, x) * 180 / math.Pi
	return math.Mod(bearing+360, 360)
}

// PointInPolygon tests if a [lon, lat] coordinate lies inside a PolygonRing using Ray-Casting.
func PointInPolygon(lat, lon float64, ring location.PolygonRing) bool {
	if len(ring) < 3 {
		return false
	}
	inside := false
	j := len(ring) - 1
	for i := 0; i < len(ring); i++ {
		xi, yi := ring[i][0], ring[i][1] // ring[i][0] is longitude, ring[i][1] is latitude
		xj, yj := ring[j][0], ring[j][1]

		intersect := ((yi > lat) != (yj > lat)) &&
			(lon < (xj-xi)*(lat-yi)/(yj-yi)+xi)
		if intersect {
			inside = !inside
		}
		j = i
	}
	return inside
}

// IsPointInRadius checks if a coordinate is within radiusMeters from center.
func IsPointInRadius(lat, lon, centerLat, centerLon, radiusMeters float64) bool {
	distKm := HaversineDistanceKm(lat, lon, centerLat, centerLon)
	return distKm*1000.0 <= radiusMeters
}

// FindMatchingDeliveryZone searches all active delivery_agent zones and finds the best match for the given lat/lon.
// Priority order:
// 1. Map-drawn POLYGON zones (exact ray-casting inside polygon boundary)
// 2. RADIUS zones (within CenterLat/CenterLon + RadiusMeters)
// 3. Fallback to City-wide zone if cityID is provided
func FindMatchingDeliveryZone(db *gorm.DB, lat, lon float64, cityID *uint) *delivery.DeliveryZone {
	if lat == 0 && lon == 0 {
		if cityID != nil {
			var fallback delivery.DeliveryZone
			if err := db.Where("city_id = ? AND is_active = ? AND is_delivery_available = ?", *cityID, true, true).
				First(&fallback).Error; err == nil {
				return &fallback
			}
		}
		return nil
	}

	var zones []delivery.DeliveryZone
	query := db.Where("is_active = ? AND is_delivery_available = ?", true, true).
		Preload("City").
		Preload("Street").
		Preload("District").
		Preload("Village")

	if cityID != nil && *cityID > 0 {
		query = query.Where("city_id IS NULL OR city_id = ?", *cityID)
	}

	if err := query.Find(&zones).Error; err != nil || len(zones) == 0 {
		return nil
	}

	// 1. Check POLYGON zones first (highest specificity)
	for i := range zones {
		if zones[i].ZoneType == delivery.ZoneTypePolygon {
			ring := zones[i].Boundary.OuterRing()
			if len(ring) >= 3 && PointInPolygon(lat, lon, ring) {
				return &zones[i]
			}
		}
	}

	// 2. Check RADIUS zones
	var closestRadiusZone *delivery.DeliveryZone
	var minRadiusDist float64 = math.MaxFloat64

	for i := range zones {
		if zones[i].ZoneType == delivery.ZoneTypeRadius && zones[i].RadiusMeters > 0 {
			distMeters := HaversineDistanceKm(lat, lon, zones[i].CenterLatitude, zones[i].CenterLongitude) * 1000.0
			if distMeters <= zones[i].RadiusMeters && distMeters < minRadiusDist {
				closestRadiusZone = &zones[i]
				minRadiusDist = distMeters
			}
		}
	}
	if closestRadiusZone != nil {
		return closestRadiusZone
	}

	// 3. If cityID is provided, check if any zone matches this city
	if cityID != nil && *cityID > 0 {
		for i := range zones {
			if zones[i].CityID != nil && *zones[i].CityID == *cityID {
				return &zones[i]
			}
		}
	}

	// 4. Return first active zone if only one exists
	if len(zones) == 1 {
		return &zones[0]
	}

	return nil
}
