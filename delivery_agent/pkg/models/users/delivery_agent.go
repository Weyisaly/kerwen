package users

import (
	"caravan/pkg/models/delivery_agent"
	"caravan/pkg/models/location"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type DeliveryAgent struct {
	gorm.Model
	Code                string            `json:"code" form:"code" gorm:"uniqueIndex;size:36"`
	Login               string            `json:"login" form:"login" gorm:"uniqueIndex;not null"`
	Password            string            `json:"-" form:"password"`
	UserRole            string            `json:"user_role" form:"user_role" gorm:"default:'delivery_agent'"`
	Name                string            `json:"name" form:"name"`
	Email               string            `json:"email" form:"email" gorm:"size:120"`
	PhoneNumber         string            `json:"phone_number" form:"phone_number"`
	Avatar              string            `json:"avatar" form:"avatar"`
	IDCardImage         string            `json:"id_card_image,omitempty" form:"id_card_image" gorm:"size:500"`
	DrivingLicenseImage string            `json:"driving_license_image,omitempty" form:"driving_license_image" gorm:"size:500"`
	LicenseImage        string            `json:"license_image,omitempty" form:"license_image" gorm:"size:500"`
	VehicleImage        string            `json:"vehicle_image,omitempty" form:"vehicle_image" gorm:"size:500"`
	VehicleType         string            `json:"vehicle_type" form:"vehicle_type"` // car, motorcycle, bicycle, scooter, on_foot
	VehicleNumber       string            `json:"vehicle_number" form:"vehicle_number"`
	VehicleModel        string            `json:"vehicle_model" form:"vehicle_model" gorm:"size:80"`
	VehicleColor        string            `json:"vehicle_color" form:"vehicle_color" gorm:"size:40"`
	Status              string            `json:"status" form:"status"` // active, offline, busy, suspended, inactive
	IsAvailable         bool              `json:"is_available" form:"is_available" gorm:"default:true;index"`
	Rating              float64           `json:"rating" form:"rating"`
	ReviewCount         int               `json:"review_count" form:"review_count"`
	Longitude           float64           `json:"longitude" form:"longitude"`
	Latitude            float64           `json:"latitude" form:"latitude"`
	BusinessID          *uint             `json:"business_id,omitempty" form:"business_id" gorm:"index"`
	Business            *BusinessAccount  `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	CountryID           *uint             `json:"country_id" form:"country_id"`
	Country             *location.Country `json:"country,omitempty" gorm:"foreignKey:CountryID;references:ID"`
	CityID              *uint             `json:"city_id" form:"city_id"`
	City                *location.City    `json:"city,omitempty" gorm:"foreignKey:CityID;references:ID"`
	PushToken           string            `json:"push_token" form:"push_token"`
	Balance             float64           `json:"balance" form:"balance" gorm:"-"`

	// Individual Courier Subscription & Compensation
	SubscriptionType     string  `json:"subscription_type" form:"subscription_type" gorm:"size:32;default:'COMMISSION';index"` // COMMISSION, MONTHLY, SALARY
	ActiveSubscriptionID *uint   `json:"active_subscription_id,omitempty" form:"active_subscription_id" gorm:"index"`
	CommissionPercent    float64 `json:"commission_percent" form:"commission_percent" gorm:"type:decimal(5,2);default:0.00"`
	SalaryAmount         float64 `json:"salary_amount" form:"salary_amount" gorm:"type:decimal(14,2);default:0.00"`
	SalaryCurrency       string  `json:"salary_currency" form:"salary_currency" gorm:"size:3;default:'TMT'"`

	IDCardExpiresAt    *time.Time `json:"id_card_expires_at,omitempty" form:"id_card_expires_at"`
	LicenseExpiresAt   *time.Time `json:"license_expires_at,omitempty" form:"license_expires_at"`
	LastChecklistAt    *time.Time `json:"last_checklist_at,omitempty"`
	ChecklistPhoto     string     `json:"checklist_photo,omitempty" gorm:"size:500"`

	// Relations for new models
	Shifts       []DeliveryAgentShift       `json:"-" gorm:"foreignKey:DeliveryAgentID;references:ID"`
	Earnings     []DeliveryAgentEarnings    `json:"-" gorm:"foreignKey:DeliveryAgentID;references:ID"`
	Payouts      []DeliveryAgentPayout      `json:"-" gorm:"foreignKey:DeliveryAgentID;references:ID"`
	Vehicle      *DeliveryAgentVehicle      `json:"-" gorm:"foreignKey:DeliveryAgentID;references:ID"`
	Documents    []DeliveryAgentDocument    `json:"-" gorm:"foreignKey:DeliveryAgentID;references:ID"`
	PayoutAccount *DeliveryAgentPayoutAccount `json:"-" gorm:"foreignKey:DeliveryAgentID;references:ID"`
	Checklists   []DeliveryAgentChecklist   `json:"-" gorm:"foreignKey:DeliveryAgentID;references:ID"`
	Referrals    []DeliveryAgentReferral    `json:"-" gorm:"foreignKey:ReferrerID;references:ID"`
	Ratings      []DeliveryAgentRating      `json:"-" gorm:"foreignKey:DeliveryAgentID;references:ID"`
}

// BeforeCreate hook for DeliveryAgent model to generate a short unique code.
func (d *DeliveryAgent) BeforeCreate(tx *gorm.DB) error {
	if d.Code == "" {
		d.Code = uuid.New().String()
	}
	return nil
}
