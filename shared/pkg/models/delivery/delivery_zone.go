package delivery

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"caravan/shared/pkg/models/location"

	"gorm.io/gorm"
)

// Platform / admin delivery_agent zone geometry kinds.
const (
	ZoneTypePolygon       = "POLYGON"
	ZoneTypeRadius        = "RADIUS"
	ZoneTypeStreetBased   = "STREET_BASED"
	ZoneTypeDistrictBased = "DISTRICT_BASED"
	ZoneTypeVillageBased  = "VILLAGE_BASED"
)

// DeliveryZone is a platform (admin) geofence. It describes WHERE delivery_agent
// happens only — every price, fee and currency lives in DeliveryRate, which
// references zones via OriginZoneID / DestZoneID.
//
// Freeform map-drawn POLYGON zones store an unlimited ordered vertex list in
// Boundary (GeoJSON Polygon, coordinates as [lng, lat]), not snapped to roads.
//
// Administrative override: a zone whose territory belongs administratively to
// one area but is served operationally as part of another (e.g. Gurtly sits in
// Büzmeýin district yet is dispatched and priced as an Aşgabat city zone) sets
// IsAdministrativeOverride and points OverrideParentZoneID at the operational
// zone. CityID / DistrictID / VillageID keep the administrative truth.
type DeliveryZone struct {
	gorm.Model
	ZoneName string `json:"zone_name" form:"zone_name" gorm:"size:120;index"`
	// ZoneType: POLYGON | RADIUS | STREET_BASED | DISTRICT_BASED | VILLAGE_BASED
	ZoneType string `json:"zone_type" form:"zone_type" gorm:"size:32;default:'POLYGON';index"`

	CityID     *uint              `json:"city_id,omitempty" form:"city_id" gorm:"index"`
	City       *location.City     `json:"city,omitempty" gorm:"foreignKey:CityID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	DistrictID *uint              `json:"district_id,omitempty" form:"district_id" gorm:"index"`
	District   *location.District `json:"district,omitempty" gorm:"foreignKey:DistrictID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	VillageID  *uint              `json:"village_id,omitempty" form:"village_id" gorm:"index"`
	Village    *location.Village  `json:"village,omitempty" gorm:"foreignKey:VillageID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	// Required by STREET_BASED zones.
	StreetID *uint            `json:"street_id,omitempty" form:"street_id" gorm:"index"`
	Street   *location.Street `json:"street,omitempty" gorm:"foreignKey:StreetID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	IsAdministrativeOverride bool          `json:"is_administrative_override" form:"is_administrative_override" gorm:"not null;default:false;index"`
	OverrideParentZoneID     *uint         `json:"override_parent_zone_id,omitempty" form:"override_parent_zone_id" gorm:"index"`
	OverrideParentZone       *DeliveryZone `json:"override_parent_zone,omitempty" gorm:"foreignKey:OverrideParentZoneID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	IsDeliveryAvailable bool `json:"is_delivery_available" form:"is_delivery_available" gorm:"default:true;index"`
	IsActive            bool `json:"is_active" form:"is_active" gorm:"default:true;index"`

	Boundary       location.ZoneBoundary `json:"boundary" gorm:"type:jsonb;default:'{}'"`
	BoundaryPoints []location.GeoPoint   `json:"boundary_points,omitempty" gorm:"-"`
	VertexCount    int                   `json:"vertex_count" gorm:"not null;default:0"`

	// Circular zone (ZoneType == RADIUS).
	CenterLatitude  float64 `json:"center_latitude" form:"center_latitude"`
	CenterLongitude float64 `json:"center_longitude" form:"center_longitude"`
	RadiusMeters    float64 `json:"radius_meters" form:"radius_meters"`
}

// IsValidZoneType reports whether t is one of the DeliveryZone geometry kinds.
func IsValidZoneType(t string) bool {
	switch t {
	case ZoneTypePolygon, ZoneTypeRadius, ZoneTypeStreetBased, ZoneTypeDistrictBased, ZoneTypeVillageBased:
		return true
	}
	return false
}

// SyncBoundaryFromPoints converts BoundaryPoints into the GeoJSON Boundary.
// Fewer than 3 valid points leaves the stored Boundary untouched, so partial
// updates that omit boundary_points never erase a drawn polygon.
func (z *DeliveryZone) SyncBoundaryFromPoints() {
	if len(z.BoundaryPoints) >= 3 {
		if b, err := location.BuildBoundary(z.BoundaryPoints); err == nil {
			z.Boundary = b
			if z.ZoneType == "" {
				z.ZoneType = ZoneTypePolygon
			}
		}
	}
	z.VertexCount = len(location.PointsFromBoundary(z.Boundary))
}

// HydrateBoundaryPoints fills BoundaryPoints from Boundary for API responses.
func (z *DeliveryZone) HydrateBoundaryPoints() {
	z.BoundaryPoints = location.PointsFromBoundary(z.Boundary)
	z.VertexCount = len(z.BoundaryPoints)
}

// OperationalZoneID is the zone used for dispatch and DeliveryRate lookup:
// the override parent when this zone is an administrative override.
func (z *DeliveryZone) OperationalZoneID() uint {
	if z.IsAdministrativeOverride && z.OverrideParentZoneID != nil && *z.OverrideParentZoneID != 0 {
		return *z.OverrideParentZoneID
	}
	return z.ID
}

// Contains reports whether lat/lng falls inside this zone's geometry.
// Only POLYGON and RADIUS zones carry geometry; others return false.
func (z *DeliveryZone) Contains(lat, lng float64) bool {
	switch z.ZoneType {
	case ZoneTypeRadius:
		return z.RadiusMeters > 0 && haversineMeters(lat, lng, z.CenterLatitude, z.CenterLongitude) <= z.RadiusMeters
	case ZoneTypePolygon:
		return z.Boundary.Contains(lat, lng)
	}
	return false
}

// Validate checks the geometry and references required by ZoneType.
// It is meant for request handlers so bad input becomes a 400, not a DB error.
func (z *DeliveryZone) Validate() error {
	if strings.TrimSpace(z.ZoneName) == "" {
		return errors.New("zone_name is required")
	}
	if !IsValidZoneType(z.ZoneType) {
		return fmt.Errorf("zone_type must be one of %s, %s, %s, %s, %s",
			ZoneTypePolygon, ZoneTypeRadius, ZoneTypeStreetBased, ZoneTypeDistrictBased, ZoneTypeVillageBased)
	}
	if err := z.Boundary.Validate(); err != nil {
		return fmt.Errorf("boundary: %w", err)
	}
	switch z.ZoneType {
	case ZoneTypePolygon:
		if z.Boundary.IsEmpty() {
			return errors.New("POLYGON zones need boundary or boundary_points with at least 3 points")
		}
	case ZoneTypeRadius:
		if z.RadiusMeters <= 0 {
			return errors.New("RADIUS zones need radius_meters > 0")
		}
		if !(location.GeoPoint{Latitude: z.CenterLatitude, Longitude: z.CenterLongitude}).Valid() ||
			(z.CenterLatitude == 0 && z.CenterLongitude == 0) {
			return errors.New("RADIUS zones need a valid center_latitude and center_longitude")
		}
	case ZoneTypeStreetBased:
		if z.StreetID == nil || *z.StreetID == 0 {
			return errors.New("STREET_BASED zones need street_id")
		}
	case ZoneTypeDistrictBased:
		if z.DistrictID == nil || *z.DistrictID == 0 {
			return errors.New("DISTRICT_BASED zones need district_id")
		}
	case ZoneTypeVillageBased:
		if z.VillageID == nil || *z.VillageID == 0 {
			return errors.New("VILLAGE_BASED zones need village_id")
		}
	}
	if z.IsAdministrativeOverride {
		if z.OverrideParentZoneID == nil || *z.OverrideParentZoneID == 0 {
			return errors.New("administrative override zones need override_parent_zone_id")
		}
		if z.ID != 0 && *z.OverrideParentZoneID == z.ID {
			return errors.New("a zone cannot override to itself")
		}
	}
	return nil
}

// BeforeSave keeps derived fields consistent without failing the write.
func (z *DeliveryZone) BeforeSave(*gorm.DB) error {
	z.ZoneName = strings.TrimSpace(z.ZoneName)
	if z.ZoneType == "" {
		z.ZoneType = ZoneTypePolygon
	}
	z.Boundary.Normalize()
	z.SyncBoundaryFromPoints()
	if !z.IsAdministrativeOverride {
		z.OverrideParentZoneID = nil
	}
	return nil
}

func haversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusM = 6371000.0
	toRad := math.Pi / 180
	dLat := (lat2 - lat1) * toRad
	dLng := (lng2 - lng1) * toRad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*toRad)*math.Cos(lat2*toRad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthRadiusM * math.Asin(math.Sqrt(a))
}
