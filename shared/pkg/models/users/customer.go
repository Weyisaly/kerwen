package users

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Customer represents an end-user / client who browses products, places orders, and requests deliveries.
type Customer struct {
	gorm.Model

	Code      string     `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`
	Phone     string     `json:"phone" form:"phone" gorm:"size:32;uniqueIndex;not null"`
	Password  string     `json:"-" form:"password"`
	Email     string     `json:"email,omitempty" form:"email" gorm:"size:120;index"`
	FirstName string     `json:"first_name" form:"first_name" gorm:"size:120"`
	LastName  string     `json:"last_name,omitempty" form:"last_name" gorm:"size:120"`
	Avatar    string     `json:"avatar,omitempty" form:"avatar" gorm:"size:500"`
	BirthDate *time.Time `json:"birth_date,omitempty" form:"birth_date"`
	Gender    string     `json:"gender,omitempty" form:"gender" gorm:"size:16"` // MALE, FEMALE

	IsActive     bool    `json:"is_active" form:"is_active" gorm:"default:true;index"`
	IsVerified   bool    `json:"is_verified" form:"is_verified" gorm:"default:false;index"`
	PushToken    string  `json:"push_token,omitempty" form:"push_token"`
	Language     string  `json:"language,omitempty" form:"language" gorm:"size:8;default:'tk'"`
	CityID       *uint   `json:"city_id,omitempty" form:"city_id" gorm:"index"`
	ReferralCode string  `json:"referral_code,omitempty" form:"referral_code" gorm:"size:16;uniqueIndex"`
	ReferredByID *uint   `json:"referred_by_id,omitempty" form:"referred_by_id" gorm:"index"`
	Balance      float64 `json:"balance" form:"balance" gorm:"-"`

	// Saved addresses
	Addresses []UserAddress `json:"addresses,omitempty" gorm:"foreignKey:CustomerID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

func (c *Customer) BeforeCreate(tx *gorm.DB) error {
	if c.Code == "" {
		c.Code = uuid.New().String()
	}
	if c.ReferralCode == "" {
		c.ReferralCode = strings.ToUpper(uuid.New().String()[:8])
	}
	return nil
}

// FullName returns the customer's full name.
func (c *Customer) FullName() string {
	if c.LastName != "" {
		return c.FirstName + " " + c.LastName
	}
	return c.FirstName
}
