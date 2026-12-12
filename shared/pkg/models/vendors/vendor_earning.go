package vendors

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// VendorEarningType classifies a credit/debit movement in the vendor's earnings ledger.
type VendorEarningType string

const (
	VendorEarningSale       VendorEarningType = "SALE"       // Customer order payout share
	VendorEarningRefund     VendorEarningType = "REFUND"     // Refund deducted from earnings
	VendorEarningCommission VendorEarningType = "COMMISSION" // Platform commission deducted
	VendorEarningPayout     VendorEarningType = "PAYOUT"     // Payout sent to vendor
	VendorEarningAdjustment VendorEarningType = "ADJUSTMENT" // Manual admin adjustment
	VendorEarningPenalty    VendorEarningType = "PENALTY"    // Penalty / dispute deduction
)

// VendorEarningStatus tracks whether a earning entry is payable or already settled.
type VendorEarningStatus string

const (
	VendorEarningPending   VendorEarningStatus = "PENDING"   // Awaiting settlement period close
	VendorEarningPayable   VendorEarningStatus = "PAYABLE"   // Available for payout
	VendorEarningPaid      VendorEarningStatus = "PAID"      // Included in a payout
	VendorEarningVoided    VendorEarningStatus = "VOIDED"    // Reversed
	VendorEarningCancelled VendorEarningStatus = "CANCELLED" // Cancelled
)

// VendorEarning is a ledger entry representing money earned by (or owed to) a vendor.
type VendorEarning struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	// Movement classification
	Type      VendorEarningType   `json:"type" form:"type" gorm:"size:32;not null;index"`
	Status    VendorEarningStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING';index;not null"`
	Direction string              `json:"direction" form:"direction" gorm:"size:8;not null"` // CREDIT or DEBIT

	// Amounts (in vendor's currency, e.g. TMT)
	GrossAmount      float64 `json:"gross_amount" form:"gross_amount" gorm:"type:decimal(16,2);not null;default:0.00"`
	CommissionAmount float64 `json:"commission_amount" form:"commission_amount" gorm:"type:decimal(16,2);not null;default:0.00"`
	NetAmount        float64 `json:"net_amount" form:"net_amount" gorm:"type:decimal(16,2);not null;default:0.00"`
	CurrencyCode     string  `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`

	// Source reference
	ReferenceType string `json:"reference_type,omitempty" form:"reference_type" gorm:"size:32;index"` // ORDER, PAYOUT, ADJUSTMENT
	ReferenceID   *uint  `json:"reference_id,omitempty" form:"reference_id" gorm:"index"`
	ReferenceCode string `json:"reference_code,omitempty" form:"reference_code" gorm:"size:64"`

	// Payout linkage
	PayoutID *uint         `json:"payout_id,omitempty" form:"payout_id" gorm:"index"`
	Payout   *VendorPayout `json:"payout,omitempty" gorm:"foreignKey:PayoutID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Timing
	OccurredAt *time.Time `json:"occurred_at,omitempty" form:"occurred_at" gorm:"index"`
	SettledAt  *time.Time `json:"settled_at,omitempty" form:"-" gorm:"-"`
	PayableAt  *time.Time `json:"payable_at,omitempty" form:"payable_at" gorm:"index"` // When funds become available for payout

	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`
	Metadata    string `json:"metadata,omitempty" form:"-" gorm:"type:jsonb"` // JSON string kept as text for portability
}

func (e *VendorEarning) BeforeCreate(tx *gorm.DB) error {
	if e.Code == "" {
		e.Code = uuid.New().String()
	}
	if e.Direction == "" {
		e.Direction = "CREDIT"
	}
	if e.Status == "" {
		e.Status = VendorEarningPending
	}
	if e.CurrencyCode == "" {
		e.CurrencyCode = "TMT"
	}
	if e.OccurredAt == nil {
		now := time.Now().UTC()
		e.OccurredAt = &now
	}
	return nil
}
