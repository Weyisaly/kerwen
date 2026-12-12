package vendors

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// VendorEarningStatus represents the lifecycle state of an earning record.
type VendorEarningStatus string

const (
	VendorEarningPending   VendorEarningStatus = "PENDING"
	VendorEarningPayable   VendorEarningStatus = "PAYABLE"
	VendorEarningPaid      VendorEarningStatus = "PAID"
	VendorEarningCancelled VendorEarningStatus = "CANCELLED"
)

// VendorEarning represents an earning record for a vendor from orders.
type VendorEarning struct {
	gorm.Model

	Code          string              `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`
	BusinessID    uint                `json:"business_id" form:"business_id" gorm:"index;not null"`

	OrderID       uint                `json:"order_id" form:"order_id" gorm:"index;not null"`
	OrderCode     string              `json:"order_code" form:"order_code" gorm:"size:36;index"`

	GrossAmount   float64             `json:"gross_amount" form:"gross_amount" gorm:"type:decimal(16,2);not null"`
	Commission    float64             `json:"commission" form:"commission" gorm:"type:decimal(16,2);not null"`
	NetAmount     float64             `json:"net_amount" form:"net_amount" gorm:"type:decimal(16,2);not null"`

	Status        VendorEarningStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING';index;not null"`
	PayableAt     *time.Time          `json:"payable_at,omitempty" form:"payable_at" gorm:"index"`
	PaidAt        *time.Time          `json:"paid_at,omitempty" form:"paid_at" gorm:"index"`

	PayoutID      *uint               `json:"payout_id,omitempty" form:"payout_id" gorm:"index"`
	Payout        *VendorPayout       `json:"payout,omitempty" gorm:"foreignKey:PayoutID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	Metadata      map[string]any      `json:"metadata,omitempty" gorm:"type:jsonb"`
}

func (e *VendorEarning) BeforeCreate(tx *gorm.DB) error {
	if e.Code == "" {
		e.Code = uuid.New().String()
	}
	if e.Status == "" {
		e.Status = VendorEarningPending
	}
	return nil
}

// VendorEarningSummary aggregates earnings by status.
type VendorEarningSummary struct {
	PendingAmount   float64 `json:"pending_amount"`
	PayableAmount   float64 `json:"payable_amount"`
	PaidAmount      float64 `json:"paid_amount"`
	TotalEarned     float64 `json:"total_earned"`
	TotalCommission float64 `json:"total_commission"`
}