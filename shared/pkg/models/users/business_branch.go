package users

import (
	"caravan/shared/pkg/models/location"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// BusinessBranch represents a physical shop, restaurant branch, warehouse, or pickup location.
type BusinessBranch struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	// Parent business account
	BusinessID uint             `json:"business_id" form:"business_id" gorm:"index;not null"`
	Business   *BusinessAccount `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	Name         string `json:"name" form:"name" gorm:"size:120;not null;index"` // e.g. "Merkezi Filial", "Berkarar SDM"
	Description  string `json:"description,omitempty" form:"description" gorm:"size:500"`
	IsMainBranch bool   `json:"is_main_branch" form:"is_main_branch" gorm:"default:false;index"`

	// Contact details
	Phone string `json:"phone,omitempty" form:"phone" gorm:"size:32"`
	Email string `json:"email,omitempty" form:"email" gorm:"size:120"`

	// Geographic location & Address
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

	Address   string  `json:"address" form:"address" gorm:"size:500"`
	Latitude  float64 `json:"latitude" form:"latitude"`
	Longitude float64 `json:"longitude" form:"longitude"`

	// Operating / Service Capabilities
	HasDelivery bool `json:"has_delivery" form:"has_delivery" gorm:"default:true"`
	HasPickup   bool `json:"has_pickup" form:"has_pickup" gorm:"default:true"`    // Müşderi özi baryp alýar
	HasDineIn   bool `json:"has_dine_in" form:"has_dine_in" gorm:"default:false"` // Naharhana içinde oturmak

	// Working schedule (e.g. {"monday": {"open": "08:00", "close": "22:00"}, ...})
	WorkingHours datatypes.JSONType[map[string]any] `json:"working_hours,omitempty" gorm:"type:jsonb"`
	IsOpen       bool                               `json:"is_open" form:"is_open" gorm:"default:true;index"`
	IsBusy       bool                               `json:"is_busy" form:"is_busy" gorm:"default:false"`
	IsActive     bool                               `json:"is_active" form:"is_active" gorm:"default:true;index"`

	// Employees assigned to this branch
	Employees []BusinessEmployee `json:"employees,omitempty" gorm:"foreignKey:BranchID"`
	Balance   float64            `json:"balance" form:"balance" gorm:"-"`
}

func (b *BusinessBranch) BeforeCreate(tx *gorm.DB) error {
	if b.Code == "" {
		b.Code = uuid.New().String()
	}
	return nil
}
