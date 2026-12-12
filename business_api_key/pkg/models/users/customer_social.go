package users

import (
	"time"

	"gorm.io/gorm"
)

// CustomerDevice is a logged-in phone/session for logout-all and push.
type CustomerDevice struct {
	gorm.Model
	CustomerID      uint       `json:"customer_id" gorm:"index;not null"`
	DeviceName      string     `json:"device_name" gorm:"size:120"`
	PushToken       string     `json:"push_token,omitempty" gorm:"size:255"`
	RefreshHash     string     `json:"-" gorm:"size:64;index"`
	LastSeenAt      time.Time  `json:"last_seen_at"`
	RevokedAt       *time.Time `json:"revoked_at,omitempty"`
}

// FamilyMember lets another customer share this account's addresses.
type FamilyMember struct {
	gorm.Model
	OwnerID          uint   `json:"owner_id" gorm:"index;not null"`
	MemberCustomerID *uint  `json:"member_customer_id,omitempty" gorm:"index"`
	Name             string `json:"name" gorm:"size:120;not null"`
	Phone            string `json:"phone" gorm:"size:32;index;not null"`
	CanOrder         bool   `json:"can_order" gorm:"default:true"`
}

// SharedAddress grants a family member access to one saved address.
type SharedAddress struct {
	gorm.Model
	OwnerID    uint `json:"owner_id" gorm:"uniqueIndex:idx_shared_addr;not null"`
	MemberID   uint `json:"member_id" gorm:"uniqueIndex:idx_shared_addr;not null"`
	AddressID  uint `json:"address_id" gorm:"uniqueIndex:idx_shared_addr;not null"`
}
