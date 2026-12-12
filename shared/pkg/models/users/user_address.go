package users

import (
	"caravan/shared/pkg/models/location"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// AddressType represents predefined address labels.
type AddressType string

const (
	AddressTypeHome  AddressType = "HOME"  // Öýüm
	AddressTypeWork  AddressType = "WORK"  // Işim / Ofis
	AddressTypeOther AddressType = "OTHER" // Başga
)

// UserAddress represents a customer's saved physical location with GPS coordinates.
type UserAddress struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	// Owner linkage
	CustomerID uint      `json:"customer_id" form:"customer_id" gorm:"index;not null"`
	Customer   *Customer `json:"customer,omitempty" gorm:"foreignKey:CustomerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	Title       string      `json:"title" form:"title" gorm:"size:120;not null"`                    // e.g. "Öýüm", "Işim", "Ejemleriň öýi"
	AddressType AddressType `json:"address_type" form:"address_type" gorm:"size:32;default:'HOME'"` // HOME, WORK, OTHER

	// Recipient info
	RecipientName  string `json:"recipient_name,omitempty" form:"recipient_name" gorm:"size:120"`
	RecipientPhone string `json:"recipient_phone,omitempty" form:"recipient_phone" gorm:"size:32"`

	// Geographic hierarchy
	CountryID  *uint              `json:"country_id,omitempty" form:"country_id" gorm:"index"`
	Country    *location.Country  `json:"country,omitempty" gorm:"foreignKey:CountryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	StateID    *uint              `json:"state_id,omitempty" form:"state_id" gorm:"index"`
	State      *location.State    `json:"state,omitempty" gorm:"foreignKey:StateID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	CityID     *uint              `json:"city_id,omitempty" form:"city_id" gorm:"index"`
	City       *location.City     `json:"city,omitempty" gorm:"foreignKey:CityID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	DistrictID *uint              `json:"district_id,omitempty" form:"district_id" gorm:"index"`
	District   *location.District `json:"district,omitempty" gorm:"foreignKey:DistrictID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	StreetID   *uint              `json:"street_id,omitempty" form:"street_id" gorm:"index"`
	Street     *location.Street   `json:"street,omitempty" gorm:"foreignKey:StreetID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	VillageID  *uint              `json:"village_id,omitempty" form:"village_id" gorm:"index"` // Geňeşlik / Oba
	Village    *location.Village  `json:"village,omitempty" gorm:"foreignKey:VillageID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Detailed address components
	AddressLine string `json:"address_line" form:"address_line" gorm:"size:500;not null"` // e.g. "Magtymguly şaýoly, 45-nji jaý"
	Building    string `json:"building,omitempty" form:"building" gorm:"size:32"`         // Jaý / Dom / Bina
	Apartment   string `json:"apartment,omitempty" form:"apartment" gorm:"size:32"`       // Kwartira / Öý belgisi
	Floor       string `json:"floor,omitempty" form:"floor" gorm:"size:16"`               // Gat
	Entrance    string `json:"entrance,omitempty" form:"entrance" gorm:"size:16"`         // Podyezd
	DoorPhone   string `json:"door_phone,omitempty" form:"door_phone" gorm:"size:32"`     // Domofon

	// Precise GPS Coordinates for Courier Navigation & Geo routing
	Latitude  float64 `json:"latitude" form:"latitude" gorm:"not null"`
	Longitude float64 `json:"longitude" form:"longitude" gorm:"not null"`

	IsDefault bool `json:"is_default" form:"is_default" gorm:"default:false;index"`
	IsActive  bool `json:"is_active" form:"is_active" gorm:"default:true;index"`
}

func (a *UserAddress) BeforeCreate(tx *gorm.DB) error {
	if a.Code == "" {
		a.Code = uuid.New().String()
	}
	return nil
}
