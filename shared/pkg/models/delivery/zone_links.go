package delivery

import (
	"errors"
	"fmt"
	"strings"

	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"

	"gorm.io/gorm"
)

// ZoneTypePlatformZone marks a link that only references a platform DeliveryZone
// and carries no custom geometry of its own.
const ZoneTypePlatformZone = "PLATFORM_ZONE"

// IsValidLinkZoneType reports whether t is allowed on DeliveryAgentZone / BusinessDeliveryZone.
func IsValidLinkZoneType(t string) bool {
	switch t {
	case ZoneTypePlatformZone, ZoneTypeRadius, ZoneTypePolygon, ZoneTypeDistrictBased:
		return true
	}
	return false
}

// DeliveryAgentZone links a courier to a platform DeliveryZone and/or a
// circular / polygonal operating range drawn on the driver map.
type DeliveryAgentZone struct {
	gorm.Model
	DeliveryAgentID uint                 `json:"delivery_agent_id" form:"delivery_agent_id" gorm:"index;uniqueIndex:idx_agent_delivery_zone"`
	DeliveryAgent   *users.DeliveryAgent `json:"delivery_agent,omitempty" gorm:"foreignKey:DeliveryAgentID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	DeliveryZoneID  *uint                `json:"delivery_zone_id,omitempty" form:"delivery_zone_id" gorm:"index;uniqueIndex:idx_agent_delivery_zone"`
	DeliveryZone    *DeliveryZone        `json:"delivery_zone,omitempty" gorm:"foreignKey:DeliveryZoneID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	IsPrimary       bool                 `json:"is_primary" form:"is_primary" gorm:"index;default:false"`
	IsActive        bool                 `json:"is_active" form:"is_active" gorm:"default:true;index"`

	FromCityID *uint          `json:"from_city_id,omitempty" form:"from_city_id" gorm:"index"`
	FromCity   *location.City `json:"from_city,omitempty" gorm:"foreignKey:FromCityID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	ToCityID   *uint          `json:"to_city_id,omitempty" form:"to_city_id" gorm:"index"`
	ToCity     *location.City `json:"to_city,omitempty" gorm:"foreignKey:ToCityID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Optional operational base fee; tariffs live in DeliveryRate.
	BaseFee      float64            `json:"base_fee" form:"base_fee"`
	CurrencyCode string             `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`
	Currency     *location.Currency `json:"currency,omitempty" gorm:"foreignKey:CurrencyCode;references:Code"`

	// ZoneType: PLATFORM_ZONE | RADIUS | POLYGON | DISTRICT_BASED
	ZoneType string `json:"zone_type" form:"zone_type" gorm:"size:32;default:'RADIUS';index"`
	ZoneName string `json:"zone_name" form:"zone_name" gorm:"size:120"`

	CenterLatitude  float64 `json:"center_latitude" form:"center_latitude"`
	CenterLongitude float64 `json:"center_longitude" form:"center_longitude"`
	RadiusMeters    float64 `json:"radius_meters" form:"radius_meters"`
	Label           string  `json:"label" form:"label" gorm:"size:120"`

	Boundary       location.ZoneBoundary `json:"boundary" gorm:"type:jsonb;default:'{}'"`
	BoundaryPoints []location.GeoPoint   `json:"boundary_points,omitempty" gorm:"-"`
	VertexCount    int                   `json:"vertex_count" gorm:"not null;default:0"`
}

func (z *DeliveryAgentZone) SyncBoundaryFromPoints() {
	z.VertexCount = syncLinkBoundary(z.BoundaryPoints, &z.Boundary, &z.ZoneType)
}

func (z *DeliveryAgentZone) HydrateBoundaryPoints() {
	z.BoundaryPoints = location.PointsFromBoundary(z.Boundary)
	z.VertexCount = len(z.BoundaryPoints)
}

// InferZoneType fills an empty ZoneType from whatever geometry or link was supplied.
func (z *DeliveryAgentZone) InferZoneType() {
	z.ZoneType = inferLinkZoneType(z.ZoneType, z.RadiusMeters, z.Boundary, z.BoundaryPoints, z.DeliveryZoneID)
}

// ContainsPoint reports whether lat/lng is inside this link's own radius or polygon.
// Platform-zone membership is decided by the caller via DeliveryZoneID.
func (z *DeliveryAgentZone) ContainsPoint(lat, lng float64) bool {
	return linkContains(z.ZoneType, z.Boundary, z.CenterLatitude, z.CenterLongitude, z.RadiusMeters, lat, lng)
}

func (z *DeliveryAgentZone) Validate() error {
	return validateLink(z.ZoneType, z.DeliveryZoneID, z.Boundary, z.CenterLatitude, z.CenterLongitude, z.RadiusMeters, z.CurrencyCode, z.BaseFee)
}

// Prepare trims input, normalizes the boundary, infers ZoneType and syncs
// BoundaryPoints. Call it before Validate; BeforeSave runs it too.
func (z *DeliveryAgentZone) Prepare() {
	z.ZoneName, z.Label = strings.TrimSpace(z.ZoneName), strings.TrimSpace(z.Label)
	z.CurrencyCode = normalizeCurrency(z.CurrencyCode)
	z.Boundary.Normalize()
	z.InferZoneType()
	z.SyncBoundaryFromPoints()
}

func (z *DeliveryAgentZone) BeforeSave(*gorm.DB) error {
	z.Prepare()
	return nil
}

// BusinessDeliveryZone links a logistics BusinessAccount to a platform
// DeliveryZone and/or a custom circular / polygonal coverage area.
// Tariffs (day/night, packaging, doorstep, per-km, ...) live in DeliveryRate;
// BaseFee is only an optional operational fallback.
type BusinessDeliveryZone struct {
	gorm.Model
	BusinessID uint                   `json:"business_id" form:"business_id" gorm:"not null;index;uniqueIndex:idx_biz_delivery_zone"`
	Business   *users.BusinessAccount `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	DeliveryZoneID *uint         `json:"delivery_zone_id,omitempty" form:"delivery_zone_id" gorm:"index;uniqueIndex:idx_biz_delivery_zone"`
	DeliveryZone   *DeliveryZone `json:"delivery_zone,omitempty" gorm:"foreignKey:DeliveryZoneID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	IsPrimary bool           `json:"is_primary" form:"is_primary" gorm:"index;default:false"`
	IsActive  bool           `json:"is_active" form:"is_active" gorm:"default:true;index"`
	CityID    *uint          `json:"city_id,omitempty" form:"city_id" gorm:"index"`
	City      *location.City `json:"city,omitempty" gorm:"foreignKey:CityID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	BaseFee      float64            `json:"base_fee" form:"base_fee"`
	CurrencyCode string             `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`
	Currency     *location.Currency `json:"currency,omitempty" gorm:"foreignKey:CurrencyCode;references:Code"`

	// ZoneType: PLATFORM_ZONE | RADIUS | POLYGON | DISTRICT_BASED
	ZoneType string `json:"zone_type" form:"zone_type" gorm:"size:32;default:'PLATFORM_ZONE';index"`
	ZoneName string `json:"zone_name" form:"zone_name" gorm:"size:120"`

	CenterLatitude  float64 `json:"center_latitude" form:"center_latitude"`
	CenterLongitude float64 `json:"center_longitude" form:"center_longitude"`
	RadiusMeters    float64 `json:"radius_meters" form:"radius_meters"`
	Label           string  `json:"label" form:"label" gorm:"size:120"`

	Boundary       location.ZoneBoundary `json:"boundary" gorm:"type:jsonb;default:'{}'"`
	BoundaryPoints []location.GeoPoint   `json:"boundary_points,omitempty" gorm:"-"`
	VertexCount    int                   `json:"vertex_count" gorm:"not null;default:0"`
}

func (z *BusinessDeliveryZone) SyncBoundaryFromPoints() {
	z.VertexCount = syncLinkBoundary(z.BoundaryPoints, &z.Boundary, &z.ZoneType)
}

func (z *BusinessDeliveryZone) HydrateBoundaryPoints() {
	z.BoundaryPoints = location.PointsFromBoundary(z.Boundary)
	z.VertexCount = len(z.BoundaryPoints)
}

// InferZoneType fills an empty ZoneType from whatever geometry or link was supplied.
func (z *BusinessDeliveryZone) InferZoneType() {
	z.ZoneType = inferLinkZoneType(z.ZoneType, z.RadiusMeters, z.Boundary, z.BoundaryPoints, z.DeliveryZoneID)
}

// ContainsPoint reports whether lat/lng is inside this link's own radius or polygon.
// Platform-zone membership is decided by the caller via DeliveryZoneID.
func (z *BusinessDeliveryZone) ContainsPoint(lat, lng float64) bool {
	return linkContains(z.ZoneType, z.Boundary, z.CenterLatitude, z.CenterLongitude, z.RadiusMeters, lat, lng)
}

func (z *BusinessDeliveryZone) Validate() error {
	return validateLink(z.ZoneType, z.DeliveryZoneID, z.Boundary, z.CenterLatitude, z.CenterLongitude, z.RadiusMeters, z.CurrencyCode, z.BaseFee)
}

// Prepare trims input, normalizes the boundary, infers ZoneType and syncs
// BoundaryPoints. Call it before Validate; BeforeSave runs it too.
func (z *BusinessDeliveryZone) Prepare() {
	z.ZoneName, z.Label = strings.TrimSpace(z.ZoneName), strings.TrimSpace(z.Label)
	z.CurrencyCode = normalizeCurrency(z.CurrencyCode)
	z.Boundary.Normalize()
	z.InferZoneType()
	z.SyncBoundaryFromPoints()
}

func (z *BusinessDeliveryZone) BeforeSave(*gorm.DB) error {
	z.Prepare()
	return nil
}

// syncLinkBoundary replaces boundary only when points form a polygon, so partial
// updates without boundary_points keep the stored shape. Returns the vertex count.
func syncLinkBoundary(points []location.GeoPoint, boundary *location.ZoneBoundary, zoneType *string) int {
	if len(points) >= 3 {
		if b, err := location.BuildBoundary(points); err == nil {
			*boundary = b
			if *zoneType == "" {
				*zoneType = ZoneTypePolygon
			}
		}
	}
	return len(location.PointsFromBoundary(*boundary))
}

func inferLinkZoneType(current string, radius float64, boundary location.ZoneBoundary, points []location.GeoPoint, zoneID *uint) string {
	switch {
	case current != "":
		return strings.ToUpper(strings.TrimSpace(current))
	case radius > 0:
		return ZoneTypeRadius
	case !boundary.IsEmpty() || len(points) >= 3:
		return ZoneTypePolygon
	case zoneID != nil && *zoneID != 0:
		return ZoneTypePlatformZone
	}
	return ""
}

func linkContains(zoneType string, boundary location.ZoneBoundary, centerLat, centerLng, radius, lat, lng float64) bool {
	switch zoneType {
	case ZoneTypeRadius:
		return radius > 0 && haversineMeters(lat, lng, centerLat, centerLng) <= radius
	case ZoneTypePolygon:
		return boundary.Contains(lat, lng)
	}
	return false
}

func validateLink(zoneType string, zoneID *uint, boundary location.ZoneBoundary, centerLat, centerLng, radius float64, currency string, baseFee float64) error {
	if !IsValidLinkZoneType(zoneType) {
		return fmt.Errorf("zone_type must be one of %s, %s, %s, %s",
			ZoneTypePlatformZone, ZoneTypeRadius, ZoneTypePolygon, ZoneTypeDistrictBased)
	}
	if err := boundary.Validate(); err != nil {
		return fmt.Errorf("boundary: %w", err)
	}
	if baseFee < 0 {
		return errors.New("base_fee cannot be negative")
	}
	if c := strings.TrimSpace(currency); c != "" && len(c) != 3 {
		return errors.New("currency_code must be a 3-letter code")
	}
	hasZone := zoneID != nil && *zoneID != 0
	switch zoneType {
	case ZoneTypePlatformZone, ZoneTypeDistrictBased:
		if !hasZone {
			return fmt.Errorf("%s links need delivery_zone_id", zoneType)
		}
	case ZoneTypeRadius:
		if radius <= 0 {
			return errors.New("RADIUS links need radius_meters > 0")
		}
		if !(location.GeoPoint{Latitude: centerLat, Longitude: centerLng}).Valid() || (centerLat == 0 && centerLng == 0) {
			return errors.New("RADIUS links need a valid center_latitude and center_longitude")
		}
	case ZoneTypePolygon:
		if boundary.IsEmpty() {
			return errors.New("POLYGON links need boundary or boundary_points with at least 3 points")
		}
	}
	return nil
}

func normalizeCurrency(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return "TMT"
	}
	return code
}
