package system

import (
	"time"

	"gorm.io/gorm"
)

// ActiveOTP stores one-time verification codes for phone auth and sensitive operations.
type ActiveOTP struct {
	gorm.Model
	PhoneNumber string    `json:"phone_number" gorm:"size:32;index;not null"`
	Code        string    `json:"code" gorm:"size:16;not null"`
	Purpose     string    `json:"purpose" gorm:"size:32;default:'AUTH';index"`   // AUTH, TRANSFER, WITHDRAWAL, LOGIN
	EntityType  string    `json:"entity_type" gorm:"size:32;default:'BUSINESS'"` // BUSINESS, CUSTOMER, ADMIN
	EntityID    *uint     `json:"entity_id,omitempty" gorm:"index"`
	ExpiresAt   time.Time `json:"expires_at" gorm:"index"`
}
