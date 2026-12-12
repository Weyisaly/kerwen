package vendors

import (
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// VendorSettings stores per-vendor configuration and preferences.
type VendorSettings struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"uniqueIndex;not null"`

	// Public-facing shop info
	ShopTitle       string `json:"shop_title,omitempty" form:"shop_title" gorm:"size:255"`
	ShopDescription string `json:"shop_description,omitempty" form:"shop_description" gorm:"type:text"`
	ShopPolicy      string `json:"shop_policy,omitempty" form:"shop_policy" gorm:"type:text"` // Return / shipping policy

	// Operational flags
	AcceptsOrders      bool   `json:"accepts_orders" form:"accepts_orders" gorm:"default:true"`
	VacationMode       bool   `json:"vacation_mode" form:"vacation_mode" gorm:"default:false"`
	VacationMessage    string `json:"vacation_message,omitempty" form:"vacation_message" gorm:"type:text"`
	AutoAcceptOrders   bool   `json:"auto_accept_orders" form:"auto_accept_orders" gorm:"default:false"`
	AllowCod           bool   `json:"allow_cod" form:"allow_cod" gorm:"default:true"` // Cash on delivery
	AllowOnlinePayment bool   `json:"allow_online_payment" form:"allow_online_payment" gorm:"default:true"`

	// Pricing & commission
	CommissionPercent float64 `json:"commission_percent" form:"commission_percent" gorm:"type:decimal(5,2);default:0.00"` // platform commission %
	PayoutThreshold   float64 `json:"payout_threshold" form:"payout_threshold" gorm:"type:decimal(16,2);default:0.00"`    // min payable amount
	PayoutPeriodDays  int     `json:"payout_period_days" form:"payout_period_days" gorm:"default:7"`                      // days after delivery before payable

	// Notifications preferences
	EmailNotifications bool `json:"email_notifications" form:"email_notifications" gorm:"default:true"`
	PushNotifications  bool `json:"push_notifications" form:"push_notifications" gorm:"default:true"`
	SMSNotifications   bool `json:"sms_notifications" form:"sms_notifications" gorm:"default:false"`
	NotifyNewOrder     bool `json:"notify_new_order" form:"notify_new_order" gorm:"default:true"`
	NotifyLowStock     bool `json:"notify_low_stock" form:"notify_low_stock" gorm:"default:true"`
	NotifyNewReview    bool `json:"notify_new_review" form:"notify_new_review" gorm:"default:true"`

	// Misc JSON payload for extensibility
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}
