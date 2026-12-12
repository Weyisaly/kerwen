package location

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// GeoPoint represents a single latitude/longitude coordinate.
type GeoPoint struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// Valid reports whether the point is a finite WGS84 coordinate.
func (p GeoPoint) Valid() bool {
	return !math.IsNaN(p.Latitude) && !math.IsNaN(p.Longitude) &&
		!math.IsInf(p.Latitude, 0) && !math.IsInf(p.Longitude, 0) &&
		p.Latitude >= -90 && p.Latitude <= 90 &&
		p.Longitude >= -180 && p.Longitude <= 180
}

// PolygonRing is an ordered sequence of [lng, lat] pairs forming a ring.
type PolygonRing [][]float64

// ZoneBoundary is a GeoJSON Polygon stored as JSONB in the database.
// Coordinates[0] is the outer ring; any further rings are holes.
type ZoneBoundary struct {
	Type        string        `json:"type"` // always "Polygon"
	Coordinates []PolygonRing `json:"coordinates"`
}

// GormDataType tells GORM to store the polygon as one jsonb column.
func (ZoneBoundary) GormDataType() string {
	return "jsonb"
}

func (b ZoneBoundary) Value() (driver.Value, error) {
	if b.Type == "" {
		b.Type = "Polygon"
	}
	return json.Marshal(b)
}

func (b *ZoneBoundary) Scan(value interface{}) error {
	var data []byte
	switch v := value.(type) {
	case nil:
		*b = ZoneBoundary{Type: "Polygon"}
		return nil
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("unsupported zone boundary type %T", value)
	}
	if len(data) == 0 {
		*b = ZoneBoundary{Type: "Polygon"}
		return nil
	}
	var decoded ZoneBoundary
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if decoded.Type == "" {
		decoded.Type = "Polygon"
	}
	*b = decoded
	return nil
}

// OuterRing returns the first (outer) ring of the polygon, or nil.
func (b ZoneBoundary) OuterRing() PolygonRing {
	if len(b.Coordinates) == 0 {
		return nil
	}
	return b.Coordinates[0]
}

// IsEmpty reports whether the boundary has no usable outer ring.
func (b ZoneBoundary) IsEmpty() bool {
	return len(b.OuterRing()) < 4
}

// Validate checks that the boundary is a closed GeoJSON Polygon with valid coordinates.
// An empty boundary is valid and means "no polygon drawn".
func (b ZoneBoundary) Validate() error {
	if len(b.Coordinates) == 0 {
		return nil
	}
	if b.Type != "" && b.Type != "Polygon" {
		return fmt.Errorf("boundary type must be Polygon, got %q", b.Type)
	}
	for i, ring := range b.Coordinates {
		if len(ring) < 4 {
			return fmt.Errorf("ring %d needs at least 4 positions (3 vertices plus closing point)", i)
		}
		for j, pos := range ring {
			if len(pos) < 2 {
				return fmt.Errorf("ring %d position %d needs [longitude, latitude]", i, j)
			}
			if !(GeoPoint{Longitude: pos[0], Latitude: pos[1]}).Valid() {
				return fmt.Errorf("ring %d position %d is outside WGS84 range", i, j)
			}
		}
		first, last := ring[0], ring[len(ring)-1]
		if first[0] != last[0] || first[1] != last[1] {
			return fmt.Errorf("ring %d is not closed", i)
		}
	}
	return nil
}

// Normalize sets the GeoJSON type, closes open rings, and drops malformed positions
// and rings that end up with fewer than 3 vertices.
func (b *ZoneBoundary) Normalize() {
	b.Type = "Polygon"
	rings := b.Coordinates[:0]
	for _, ring := range b.Coordinates {
		clean := make(PolygonRing, 0, len(ring)+1)
		for _, pos := range ring {
			if len(pos) >= 2 && (GeoPoint{Longitude: pos[0], Latitude: pos[1]}).Valid() {
				clean = append(clean, []float64{pos[0], pos[1]})
			}
		}
		if n := len(clean); n > 0 {
			first, last := clean[0], clean[n-1]
			if first[0] != last[0] || first[1] != last[1] {
				clean = append(clean, []float64{first[0], first[1]})
			}
		}
		if len(clean) >= 4 {
			rings = append(rings, clean)
		}
	}
	if len(rings) == 0 {
		b.Coordinates = nil
		return
	}
	b.Coordinates = rings
}

// Contains reports whether lat/lng is inside the outer ring and outside every hole.
func (b ZoneBoundary) Contains(lat, lng float64) bool {
	if b.IsEmpty() {
		return false
	}
	if !ringContains(b.Coordinates[0], lat, lng) {
		return false
	}
	for _, hole := range b.Coordinates[1:] {
		if ringContains(hole, lat, lng) {
			return false
		}
	}
	return true
}

// Bounds returns the bounding box of the outer ring. ok is false for an empty boundary.
func (b ZoneBoundary) Bounds() (minLat, minLng, maxLat, maxLng float64, ok bool) {
	ring := b.OuterRing()
	for _, pos := range ring {
		if len(pos) < 2 {
			continue
		}
		lng, lat := pos[0], pos[1]
		if !ok {
			minLat, maxLat, minLng, maxLng, ok = lat, lat, lng, lng, true
			continue
		}
		minLat = math.Min(minLat, lat)
		maxLat = math.Max(maxLat, lat)
		minLng = math.Min(minLng, lng)
		maxLng = math.Max(maxLng, lng)
	}
	return minLat, minLng, maxLat, maxLng, ok
}

func ringContains(ring PolygonRing, lat, lng float64) bool {
	if len(ring) < 3 {
		return false
	}
	inside := false
	j := len(ring) - 1
	for i := range ring {
		if len(ring[i]) < 2 || len(ring[j]) < 2 {
			j = i
			continue
		}
		xi, yi := ring[i][0], ring[i][1]
		xj, yj := ring[j][0], ring[j][1]
		if (yi > lat) != (yj > lat) && lng < (xj-xi)*(lat-yi)/(yj-yi)+xi {
			inside = !inside
		}
		j = i
	}
	return inside
}

// ErrBoundaryTooFewPoints is returned when fewer than 3 distinct valid vertices remain.
var ErrBoundaryTooFewPoints = errors.New("boundary needs at least 3 distinct valid points")

// BoundaryFromPoints builds a closed GeoJSON Polygon from an unlimited lat/lng list.
// Vertices are freeform map coordinates — not snapped to roads. Invalid coordinates
// and consecutive duplicates are dropped; fewer than 3 remaining vertices yields an empty boundary.
func BoundaryFromPoints(points []GeoPoint) ZoneBoundary {
	b, _ := BuildBoundary(points)
	return b
}

// BuildBoundary is BoundaryFromPoints with an error when the points cannot form a polygon.
func BuildBoundary(points []GeoPoint) (ZoneBoundary, error) {
	ring := make(PolygonRing, 0, len(points)+1)
	for _, p := range points {
		if !p.Valid() {
			continue
		}
		if n := len(ring); n > 0 && ring[n-1][0] == p.Longitude && ring[n-1][1] == p.Latitude {
			continue
		}
		ring = append(ring, []float64{p.Longitude, p.Latitude})
	}
	if n := len(ring); n > 1 && ring[0][0] == ring[n-1][0] && ring[0][1] == ring[n-1][1] {
		ring = ring[:n-1]
	}
	if len(ring) < 3 {
		return ZoneBoundary{Type: "Polygon"}, ErrBoundaryTooFewPoints
	}
	// Close the ring for GeoJSON validity.
	ring = append(ring, []float64{ring[0][0], ring[0][1]})
	return ZoneBoundary{Type: "Polygon", Coordinates: []PolygonRing{ring}}, nil
}

// PointsFromBoundary extracts lat/lng points from a GeoJSON polygon (excluding closing duplicate).
func PointsFromBoundary(b ZoneBoundary) []GeoPoint {
	ring := b.OuterRing()
	if len(ring) == 0 {
		return nil
	}
	n := len(ring)
	if n >= 2 && len(ring[0]) >= 2 && len(ring[n-1]) >= 2 &&
		ring[0][0] == ring[n-1][0] && ring[0][1] == ring[n-1][1] {
		n--
	}
	out := make([]GeoPoint, 0, n)
	for i := 0; i < n; i++ {
		if len(ring[i]) < 2 {
			continue
		}
		out = append(out, GeoPoint{Longitude: ring[i][0], Latitude: ring[i][1]})
	}
	return out
}

// LocationType distinguishes the geographic granularity in polymorphic references.
type LocationType string

const (
	LocationTypeZone     LocationType = "ZONE"
	LocationTypeStreet   LocationType = "STREET"
	LocationTypeVillage  LocationType = "VILLAGE"
	LocationTypeDistrict LocationType = "DISTRICT"
	LocationTypeCity     LocationType = "CITY"
	LocationTypeState    LocationType = "STATE"
	LocationTypeCountry  LocationType = "COUNTRY"
)
