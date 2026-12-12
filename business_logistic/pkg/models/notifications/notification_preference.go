package notifications

import (
	"gorm.io/gorm"
)

// NotificationPreference stores per-user notification toggles (Push, SMS, Email, Promos).
type NotificationPreference struct {
	gorm.Model

	RecipientType RecipientType `json:"recipient_type" form:"recipient_type" gorm:"size:32;not null;uniqueIndex:idx_user_pref"`
	RecipientID   uint          `json:"recipient_id" form:"recipient_id" gorm:"not null;uniqueIndex:idx_user_pref"`

	// Channel toggles
	AllowPush  bool `json:"allow_push" form:"allow_push" gorm:"default:true"`
	AllowSMS   bool `json:"allow_sms" form:"allow_sms" gorm:"default:true"`
	AllowEmail bool `json:"allow_email" form:"allow_email" gorm:"default:true"`

	// Category toggles
	AllowOrderUpdates bool `json:"allow_order_updates" form:"allow_order_updates" gorm:"default:true"`
	AllowPromos       bool `json:"allow_promos" form:"allow_promos" gorm:"default:true"`
	AllowSystemAlerts bool `json:"allow_system_alerts" form:"allow_system_alerts" gorm:"default:true"`
}
