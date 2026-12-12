package users

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// LoyaltyProgram is the merchant stamp-card policy (customers still hold LoyaltyCard rows).
type LoyaltyProgram struct {
	gorm.Model
	BusinessID      uint    `json:"business_id" gorm:"uniqueIndex;not null"`
	Threshold       int     `json:"threshold" gorm:"default:6"`
	RewardAmount    float64 `json:"reward_amount" gorm:"type:decimal(14,2);default:10"`
	RewardProductID *uint   `json:"reward_product_id,omitempty"`
	Title           string  `json:"title" gorm:"size:120"`
	IsActive        bool    `json:"is_active" gorm:"default:true"`
}

// PreferredLogistics pins a 3PL the shop wants checkout to prefer.
type PreferredLogistics struct {
	gorm.Model
	BusinessID          uint `json:"business_id" gorm:"uniqueIndex:idx_pref_logistics;not null"`
	LogisticsBusinessID uint `json:"logistics_business_id" gorm:"uniqueIndex:idx_pref_logistics;not null"`
	SortOrder           int  `json:"sort_order" gorm:"default:0"`
	IsActive            bool `json:"is_active" gorm:"default:true"`
}

// SupportTicketReply continues a merchant support thread (in-app, not SMS/call).
type SupportTicketReply struct {
	gorm.Model
	TicketID   uint   `json:"ticket_id" gorm:"index;not null"`
	AuthorType string `json:"author_type" gorm:"size:24;not null"` // BUSINESS, ADMIN
	AuthorID   uint   `json:"author_id" gorm:"index"`
	Body       string `json:"body" gorm:"type:text;not null"`
}

// PayrollRun is a batch salary transfer from the shop wallet.
type PayrollRun struct {
	gorm.Model
	BusinessID uint      `json:"business_id" gorm:"index;not null"`
	Period     string    `json:"period" gorm:"size:32"` // e.g. 2026-03
	Memo       string    `json:"memo" gorm:"size:255"`
	Total      float64   `json:"total" gorm:"type:decimal(14,2);default:0"`
	ItemCount  int       `json:"item_count" gorm:"default:0"`
	PaidAt     time.Time `json:"paid_at"`
}

// PayrollItem is one employee line on a payroll run.
type PayrollItem struct {
	gorm.Model
	RunID      uint    `json:"run_id" gorm:"index;not null"`
	EmployeeID uint    `json:"employee_id" gorm:"index;not null"`
	Amount     float64 `json:"amount" gorm:"type:decimal(14,2);not null"`
	Memo       string  `json:"memo,omitempty" gorm:"size:255"`
}

// MerchantBroadcast is an in-app notification to customers who previously ordered.
type MerchantBroadcast struct {
	gorm.Model
	BusinessID uint      `json:"business_id" gorm:"index;not null"`
	Title      string    `json:"title" gorm:"size:160;not null"`
	Body       string    `json:"body" gorm:"size:500;not null"`
	SentCount  int       `json:"sent_count" gorm:"default:0"`
	SentAt     time.Time `json:"sent_at"`
}

// B2BCartItem is a wholesale basket row for this merchant-as-buyer.
type B2BCartItem struct {
	gorm.Model
	BuyerBusinessID uint    `json:"buyer_business_id" gorm:"uniqueIndex:idx_b2b_cart;not null"`
	ProductID       uint    `json:"product_id" gorm:"uniqueIndex:idx_b2b_cart;not null"`
	Quantity        float64 `json:"quantity" gorm:"type:decimal(12,2);not null;default:1"`
	Notes           string  `json:"notes,omitempty" gorm:"size:255"`
}

// B2BRFQ is a price request from a buyer to a wholesale supplier.
type B2BRFQ struct {
	gorm.Model
	BuyerBusinessID    uint                                 `json:"buyer_business_id" gorm:"index;not null"`
	SupplierBusinessID uint                                 `json:"supplier_business_id" gorm:"index;not null"`
	Note               string                               `json:"note,omitempty" gorm:"size:500"`
	Status             string                               `json:"status" gorm:"size:24;default:'OPEN';index"` // OPEN, OFFERED, ACCEPTED, REJECTED
	Items              datatypes.JSONType[[]map[string]any] `json:"items,omitempty" gorm:"type:jsonb"`
}

// B2BOffer is the supplier's quoted prices for an RFQ.
type B2BOffer struct {
	gorm.Model
	RFQID              uint                                 `json:"rfq_id" gorm:"index;not null"`
	SupplierBusinessID uint                                 `json:"supplier_business_id" gorm:"index;not null"`
	Prices             datatypes.JSONType[[]map[string]any] `json:"prices,omitempty" gorm:"type:jsonb"`
	Note               string                               `json:"note,omitempty" gorm:"size:500"`
	ValidUntil         *time.Time                           `json:"valid_until,omitempty"`
	Status             string                               `json:"status" gorm:"size:24;default:'OPEN';index"`
}
