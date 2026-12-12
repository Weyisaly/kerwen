package location

import (
	"gorm.io/gorm"
)

// Currency represents a supported currency (ISO 4217).
type Currency struct {
	gorm.Model
	Code          string `json:"code"           form:"code"           gorm:"size:3;not null;uniqueIndex:uq_currencies_code_active,where:deleted_at IS NULL"`
	Name          string `json:"name"           form:"name"           gorm:"size:80;not null"`
	Symbol        string `json:"symbol"         form:"symbol"         gorm:"size:8"`
	DecimalPlaces int    `json:"decimal_places" form:"decimal_places" gorm:"default:2"`
	IsActive      bool   `json:"is_active"      form:"is_active"      gorm:"default:true;index"`
}

func (c *Currency) AfterSave(tx *gorm.DB) error {
	InvalidateFXCache()
	return nil
}

func (c *Currency) AfterDelete(tx *gorm.DB) error {
	InvalidateFXCache()
	return nil
}

// Country represents a country with optional currency and boundary.
type Country struct {
	gorm.Model
	Name      string `json:"name" form:"name" gorm:"not null"`
	Code      string `json:"code" form:"code" gorm:"size:2;not null;uniqueIndex:uq_countries_code_active,where:deleted_at IS NULL"`
	PhoneCode string `json:"phone_code" form:"phone_code" gorm:"size:12"`
	// CurrencyCode is the ISO 4217 code of this country's primary currency.
	// It references Currency.Code — kept as a natural key (not surrogate ID)
	// so JSON payloads and API filters stay human-readable ("TMT", "USD", …).
	CurrencyCode   string       `json:"currency_code" form:"currency_code" gorm:"size:3;index"`
	Currency       *Currency    `json:"currency,omitempty" gorm:"foreignKey:CurrencyCode;references:Code;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	IsActive       bool         `json:"is_active" form:"is_active" gorm:"index;default:true"`
	Boundary       ZoneBoundary `json:"boundary" gorm:"type:jsonb;default:'{}'"`
	BoundaryPoints []GeoPoint   `json:"boundary_points,omitempty" gorm:"-"`
}

// State represents a province / oblast within a country.
type State struct {
	gorm.Model
	Name           string       `json:"name" form:"name" gorm:"size:120;not null;index"`
	Code           string       `json:"code" form:"code" gorm:"size:16;index"`
	CountryID      uint         `json:"country_id" form:"country_id" gorm:"index;not null"`
	Country        *Country     `json:"country,omitempty" gorm:"foreignKey:CountryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`
	IsActive       bool         `json:"is_active" form:"is_active" gorm:"index;default:true"`
	Boundary       ZoneBoundary `json:"boundary" gorm:"type:jsonb;default:'{}'"`
	BoundaryPoints []GeoPoint   `json:"boundary_points,omitempty" gorm:"-"`
}

// City represents a city within a country, optionally within a state.
type City struct {
	gorm.Model
	// Deprecated: name_tm form field is deprecated; handlers accept name with name_tm fallback during transition.
	Name      string   `json:"name" form:"name" gorm:"not null"`
	CountryID uint     `json:"country_id" form:"country_id" gorm:"index;not null"`
	Country   *Country `json:"country,omitempty" gorm:"foreignKey:CountryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`
	// Optional oblast / province — nil until admin assigns a State.
	StateID        *uint        `json:"state_id,omitempty" form:"state_id" gorm:"index"`
	State          *State       `json:"state,omitempty" gorm:"foreignKey:StateID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	PostalCode     string       `json:"postal_code,omitempty" form:"postal_code" gorm:"size:24"`
	IsActive       bool         `json:"is_active" form:"is_active" gorm:"index;default:true"`
	Boundary       ZoneBoundary `json:"boundary" gorm:"type:jsonb;default:'{}'"`
	BoundaryPoints []GeoPoint   `json:"boundary_points,omitempty" gorm:"-"`
}

// District represents an administrative district within a state or city.
type District struct {
	gorm.Model
	Name           string       `json:"name" form:"name" gorm:"size:120;not null;index"`
	StateID        *uint        `json:"state_id,omitempty" form:"state_id" gorm:"index"`
	State          *State       `json:"state,omitempty" gorm:"foreignKey:StateID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	CityID         *uint        `json:"city_id,omitempty" form:"city_id" gorm:"index"`
	City           *City        `json:"city,omitempty" gorm:"foreignKey:CityID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	IsActive       bool         `json:"is_active" form:"is_active" gorm:"index;default:true"`
	Boundary       ZoneBoundary `json:"boundary" gorm:"type:jsonb;default:'{}'"`
	BoundaryPoints []GeoPoint   `json:"boundary_points,omitempty" gorm:"-"`
}

// Village kinds.
const (
	VillageTypeGeneshlik  = "GENESHLIK"  // Geňeşlik: rural council grouping several settlements
	VillageTypeVillage    = "VILLAGE"    // Oba / village
	VillageTypeSettlement = "SETTLEMENT" // Şäherçe / small settlement
)

// Village is a sub-district unit (geňeşlik) or rural settlement within a District.
// Name is unique per district among rows that are not soft-deleted.
type Village struct {
	gorm.Model
	Name           string       `json:"name" form:"name" gorm:"size:120;not null;index;uniqueIndex:idx_village_district_name,where:deleted_at IS NULL"`
	Code           string       `json:"code,omitempty" form:"code" gorm:"size:16;index"`
	Type           string       `json:"type" form:"type" gorm:"size:16;not null;default:'VILLAGE';index"`
	DistrictID     uint         `json:"district_id" form:"district_id" gorm:"not null;index;uniqueIndex:idx_village_district_name,where:deleted_at IS NULL"`
	District       *District    `json:"district,omitempty" gorm:"foreignKey:DistrictID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`
	PostalCode     string       `json:"postal_code,omitempty" form:"postal_code" gorm:"size:24"`
	Latitude       float64      `json:"latitude" form:"latitude"`
	Longitude      float64      `json:"longitude" form:"longitude"`
	IsActive       bool         `json:"is_active" form:"is_active" gorm:"index;default:true"`
	Boundary       ZoneBoundary `json:"boundary" gorm:"type:jsonb;default:'{}'"`
	BoundaryPoints []GeoPoint   `json:"boundary_points,omitempty" gorm:"-"`
}

// Street represents a street within a city, optionally linked to a district by name.
type Street struct {
	gorm.Model
	Name           string       `json:"name" form:"name" gorm:"size:120;not null;index"`
	CityID         uint         `json:"city_id" form:"city_id" gorm:"index;not null"`
	City           *City        `json:"city,omitempty" gorm:"foreignKey:CityID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`
	DistrictName   string       `json:"district_name,omitempty" form:"district_name" gorm:"size:120"`
	IsActive       bool         `json:"is_active" form:"is_active" gorm:"index;default:true"`
	Latitude       float64      `json:"latitude" form:"latitude"`
	Longitude      float64      `json:"longitude" form:"longitude"`
	Boundary       ZoneBoundary `json:"boundary" gorm:"type:jsonb;default:'{}'"`
	BoundaryPoints []GeoPoint   `json:"boundary_points,omitempty" gorm:"-"`
}

// Location is a named place inside a city.
type Location struct {
	gorm.Model
	Name           string       `json:"name" form:"name" gorm:"not null"`
	CityID         uint         `json:"city_id" form:"city_id" gorm:"index;not null"`
	City           *City        `json:"city,omitempty" gorm:"foreignKey:CityID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`
	LocationName   string       `json:"location_name,omitempty" form:"location_name" gorm:"size:120"`
	IsActive       bool         `json:"is_active" form:"is_active" gorm:"index;default:true"`
	Latitude       float64      `json:"latitude" form:"latitude"`
	Longitude      float64      `json:"longitude" form:"longitude"`
	Boundary       ZoneBoundary `json:"boundary" gorm:"type:jsonb;default:'{}'"`
	BoundaryPoints []GeoPoint   `json:"boundary_points,omitempty" gorm:"-"`
}

// ---------- Boundary sync/hydrate helpers ----------
//
// SyncBoundary converts BoundaryPoints (map vertices) into the stored GeoJSON Boundary.
// Fewer than 3 valid points leaves the stored boundary unchanged, so a request that
// omits boundary_points does not erase an existing polygon.
// HydrateBoundary fills BoundaryPoints from Boundary for API responses.
// Every model also syncs and normalizes in BeforeSave, so Create/Save persist the
// drawn points and raw GeoJSON from clients is stored closed and in range.

func syncBoundary(points []GeoPoint, boundary *ZoneBoundary) {
	if b, err := BuildBoundary(points); err == nil {
		*boundary = b
	}
	boundary.Normalize()
}

func (c *Country) SyncBoundary()    { syncBoundary(c.BoundaryPoints, &c.Boundary) }
func (c *Country) HydrateBoundary() { c.BoundaryPoints = PointsFromBoundary(c.Boundary) }
func (c *Country) BeforeSave(*gorm.DB) error {
	c.SyncBoundary()
	return nil
}

func (s *State) SyncBoundary()    { syncBoundary(s.BoundaryPoints, &s.Boundary) }
func (s *State) HydrateBoundary() { s.BoundaryPoints = PointsFromBoundary(s.Boundary) }
func (s *State) BeforeSave(*gorm.DB) error {
	s.SyncBoundary()
	return nil
}

func (c *City) SyncBoundary()    { syncBoundary(c.BoundaryPoints, &c.Boundary) }
func (c *City) HydrateBoundary() { c.BoundaryPoints = PointsFromBoundary(c.Boundary) }
func (c *City) BeforeSave(*gorm.DB) error {
	c.SyncBoundary()
	return nil
}

func (d *District) SyncBoundary()    { syncBoundary(d.BoundaryPoints, &d.Boundary) }
func (d *District) HydrateBoundary() { d.BoundaryPoints = PointsFromBoundary(d.Boundary) }
func (d *District) BeforeSave(*gorm.DB) error {
	d.SyncBoundary()
	return nil
}

func (v *Village) SyncBoundary()    { syncBoundary(v.BoundaryPoints, &v.Boundary) }
func (v *Village) HydrateBoundary() { v.BoundaryPoints = PointsFromBoundary(v.Boundary) }
func (v *Village) BeforeSave(*gorm.DB) error {
	v.SyncBoundary()
	if v.Type == "" {
		v.Type = VillageTypeVillage
	}
	return nil
}

func (s *Street) SyncBoundary()    { syncBoundary(s.BoundaryPoints, &s.Boundary) }
func (s *Street) HydrateBoundary() { s.BoundaryPoints = PointsFromBoundary(s.Boundary) }
func (s *Street) BeforeSave(*gorm.DB) error {
	s.SyncBoundary()
	return nil
}

func (s *Location) SyncBoundary()    { syncBoundary(s.BoundaryPoints, &s.Boundary) }
func (s *Location) HydrateBoundary() { s.BoundaryPoints = PointsFromBoundary(s.Boundary) }
func (s *Location) BeforeSave(*gorm.DB) error {
	s.SyncBoundary()
	return nil
}
