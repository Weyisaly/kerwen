package notifications

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// NotificationChannel represents the delivery_agent channel/medium.
type NotificationChannel string

const (
	ChannelPush      NotificationChannel = "PUSH"       // Mobile push notification (FCM, APNs)
	ChannelInApp     NotificationChannel = "IN_APP"     // In-App Notification Center / Inbox
	ChannelSMS       NotificationChannel = "SMS"        // SMS Gateway
	ChannelEmail     NotificationChannel = "EMAIL"      // Email
	ChannelWebSocket NotificationChannel = "WEB_SOCKET" // Real-time UI pop-ups / sounds
)

// RecipientType identifies the target audience / user realm.
type RecipientType string

const (
	RecipientCustomer  RecipientType = "CUSTOMER"  // End-user / Customer
	RecipientBusiness  RecipientType = "BUSINESS"  // Business Account / Merchant owner
	RecipientEmployee  RecipientType = "EMPLOYEE"  // Branch Employee / Cashier / Waiter
	RecipientDriver    RecipientType = "DRIVER"    // Delivery Agent / Courier
	RecipientAdmin     RecipientType = "ADMIN"     // Platform Administrator
	RecipientBroadcast RecipientType = "BROADCAST" // Sent to all users / mass broadcast
)

// NotificationCategory classifies the event purpose.
type NotificationCategory string

const (
	CategoryOrderStatus    NotificationCategory = "ORDER_STATUS"    // Order confirmed, cooking, on the way, delivered
	CategoryDeliveryCall   NotificationCategory = "DELIVERY_CALL"   // Courier new call, accepted, arrived
	CategoryPromoMarketing NotificationCategory = "PROMO_MARKETING" // Discounts, campaigns, sales
	CategoryBillingPayment NotificationCategory = "BILLING_PAYMENT" // Payment received, subscription expiry alert
	CategorySystemAlert    NotificationCategory = "SYSTEM_ALERT"    // Security, password change, important notice
	CategoryChatMessage    NotificationCategory = "CHAT_MESSAGE"    // New chat / support message
	CategoryReviewPrompt   NotificationCategory = "REVIEW_PROMPT"   // Rate your recent order / product
)

// Notification represents an individual notification delivered across any channel.
type Notification struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	// Target audience
	RecipientType RecipientType `json:"recipient_type" form:"recipient_type" gorm:"size:32;not null;index"` // CUSTOMER, BUSINESS, DRIVER, etc.
	RecipientID   *uint         `json:"recipient_id,omitempty" form:"recipient_id" gorm:"index"`            // User/Business/Driver ID (nil if BROADCAST)

	// Channel & Category
	Channel  NotificationChannel  `json:"channel" form:"channel" gorm:"size:32;not null;default:'PUSH';index"`           // PUSH, IN_APP, SMS, EMAIL
	Category NotificationCategory `json:"category" form:"category" gorm:"size:32;not null;default:'SYSTEM_ALERT';index"` // ORDER_STATUS, PROMO, etc.

	// Message content
	Title    string `json:"title" form:"title" gorm:"size:255;not null"`
	Subtitle string `json:"subtitle,omitempty" form:"subtitle" gorm:"size:255"`
	Body     string `json:"body" form:"body" gorm:"type:text;not null"`
	ImageURL string `json:"image_url,omitempty" form:"image_url" gorm:"size:500"`
	Image    string `json:"image,omitempty" form:"image" gorm:"size:500"`
	IconURL  string `json:"icon_url,omitempty" form:"icon_url" gorm:"size:500"`
	Icon     string `json:"icon,omitempty" form:"icon" gorm:"size:500"`
	Sound    string `json:"sound,omitempty" form:"sound" gorm:"size:64;default:'default'"` // Custom push sound

	// Action & Deep-linking
	ActionType string                             `json:"action_type,omitempty" form:"action_type" gorm:"size:64"` // OPEN_ORDER, OPEN_PRODUCT, OPEN_URL, DEEP_LINK
	ActionData datatypes.JSONType[map[string]any] `json:"action_data,omitempty" gorm:"type:jsonb"`                 // e.g. {"order_id": 45, "product_id": 12, "url": "..."}

	// Status & Delivery tracking
	IsRead       bool       `json:"is_read" form:"is_read" gorm:"default:false;index"`
	ReadAt       *time.Time `json:"read_at,omitempty" form:"read_at"`
	IsArchived   bool       `json:"is_archived" form:"is_archived" gorm:"default:false;index"`
	IsSent       bool       `json:"is_sent" form:"is_sent" gorm:"default:false;index"`
	SentAt       *time.Time `json:"sent_at,omitempty" form:"sent_at"`
	ScheduledAt  *time.Time `json:"scheduled_at,omitempty" form:"scheduled_at" gorm:"index"`
	FailedReason string     `json:"failed_reason,omitempty" form:"failed_reason" gorm:"size:500"`
}

func (n *Notification) BeforeCreate(tx *gorm.DB) error {
	if n.Code == "" {
		n.Code = uuid.New().String()
	}
	return nil
}

// MarkAsRead updates the notification read state.
func (n *Notification) MarkAsRead() {
	now := time.Now()
	n.IsRead = true
	n.ReadAt = &now
}
