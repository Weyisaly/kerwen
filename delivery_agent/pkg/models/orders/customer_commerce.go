package orders

import (
	"time"

	"gorm.io/gorm"
)

// RecentlyViewed tracks catalog views for the home screen.
type RecentlyViewed struct {
	gorm.Model
	CustomerID uint      `json:"customer_id" gorm:"uniqueIndex:idx_recent_view;not null"`
	ProductID  uint      `json:"product_id" gorm:"uniqueIndex:idx_recent_view;not null"`
	ViewedAt   time.Time `json:"viewed_at" gorm:"index"`
}

// SearchHistory stores recent catalog queries.
type SearchHistory struct {
	gorm.Model
	CustomerID uint   `json:"customer_id" gorm:"index;not null"`
	Query      string `json:"query" gorm:"size:180;not null"`
}

// ProductAlert watches stock or price for a SKU.
type ProductAlert struct {
	gorm.Model
	CustomerID     uint       `json:"customer_id" gorm:"uniqueIndex:idx_product_alert;not null"`
	ProductID      uint       `json:"product_id" gorm:"uniqueIndex:idx_product_alert;not null"`
	Kind           string     `json:"kind" gorm:"size:24;uniqueIndex:idx_product_alert;not null"` // STOCK, PRICE_DROP
	TargetPrice    *float64   `json:"target_price,omitempty" gorm:"type:decimal(14,2)"`
	LastNotifiedAt *time.Time `json:"last_notified_at,omitempty"`
	IsActive       bool       `json:"is_active" gorm:"default:true"`
}

// RecurringList is a saved grocery basket that can be reordered.
type RecurringList struct {
	gorm.Model
	CustomerID uint                `json:"customer_id" gorm:"index;not null"`
	BusinessID uint                `json:"business_id" gorm:"index;not null"`
	Title      string              `json:"title" gorm:"size:120;not null"`
	Cadence    string              `json:"cadence" gorm:"size:24;default:'WEEKLY'"` // WEEKLY, BIWEEKLY, MONTHLY
	NextRunAt  *time.Time          `json:"next_run_at,omitempty"`
	IsActive   bool                `json:"is_active" gorm:"default:true"`
	Items      []RecurringListItem `json:"items,omitempty" gorm:"foreignKey:ListID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

// RecurringListItem is one SKU on a recurring list.
type RecurringListItem struct {
	gorm.Model
	ListID    uint    `json:"list_id" gorm:"index;not null"`
	ProductID uint    `json:"product_id" gorm:"index;not null"`
	VariantID *uint   `json:"variant_id,omitempty"`
	Quantity  float64 `json:"quantity" gorm:"type:decimal(12,2);not null;default:1"`
}

// SavedRoute is a reusable A→B parcel template.
type SavedRoute struct {
	gorm.Model
	CustomerID      uint    `json:"customer_id" gorm:"index;not null"`
	Title           string  `json:"title" gorm:"size:120;not null"`
	PickupAddress   string  `json:"pickup_address" gorm:"size:500;not null"`
	PickupLatitude  float64 `json:"pickup_latitude"`
	PickupLongitude float64 `json:"pickup_longitude"`
	DestAddress     string  `json:"dest_address" gorm:"size:500;not null"`
	DestLatitude    float64 `json:"dest_latitude"`
	DestLongitude   float64 `json:"dest_longitude"`
}

// DeliveryStop is an extra pickup/drop on a personal parcel call.
type DeliveryStop struct {
	gorm.Model
	CallID    uint    `json:"call_id" gorm:"index;not null"`
	Sequence  int     `json:"sequence" gorm:"default:0"`
	Kind      string  `json:"kind" gorm:"size:16;not null"` // pickup, dropoff
	Address   string  `json:"address" gorm:"size:500;not null"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Note      string  `json:"note,omitempty" gorm:"size:255"`
}

// OrderClaim is a missing-item / partial-refund request.
type OrderClaim struct {
	gorm.Model
	CustomerID    uint       `json:"customer_id" gorm:"index;not null"`
	OrderID       uint       `json:"order_id" gorm:"index;not null"`
	Kind          string     `json:"kind" gorm:"size:32;not null"` // MISSING_ITEM, DAMAGED, WRONG_ITEM, OTHER
	Note          string     `json:"note,omitempty" gorm:"size:500"`
	Amount        float64    `json:"amount" gorm:"type:decimal(14,2);default:0"`
	Status        string     `json:"status" gorm:"size:24;default:'OPEN';index"` // OPEN, APPROVED, REJECTED
	PhotoURL      string     `json:"photo_url,omitempty" gorm:"size:500"`
	MerchantReply string     `json:"merchant_reply,omitempty" gorm:"size:500"`
	ResolvedAt    *time.Time `json:"resolved_at,omitempty"`
}

// CustomerReport flags a shop or courier.
type CustomerReport struct {
	gorm.Model
	CustomerID uint   `json:"customer_id" gorm:"index;not null"`
	TargetType string `json:"target_type" gorm:"size:24;not null"` // BUSINESS, DRIVER
	TargetID   uint   `json:"target_id" gorm:"index;not null"`
	OrderID    *uint  `json:"order_id,omitempty"`
	CallID     *uint  `json:"call_id,omitempty"`
	Reason     string `json:"reason" gorm:"size:64;not null"`
	Note       string `json:"note,omitempty" gorm:"size:500"`
	Status     string `json:"status" gorm:"size:24;default:'OPEN';index"`
}
