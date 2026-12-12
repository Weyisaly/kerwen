package delivery_agent

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// PayoutMethod defines the payout method
type PayoutMethod string

const (
	PayoutMethodBankTransfer PayoutMethod = "bank_transfer"
	PayoutMethodCard         PayoutMethod = "card"
	PayoutMethodWallet       PayoutMethod = "wallet"
	PayoutMethodCash         PayoutMethod = "cash"
	PayoutMethodCrypto       PayoutMethod = "crypto"
)

// PayoutStatus defines the status of a payout
type PayoutStatus string

const (
	PayoutStatusPending    PayoutStatus = "pending"
	PayoutStatusProcessing PayoutStatus = "processing"
	PayoutStatusPaid       PayoutStatus = "paid"
	PayoutStatusFailed     PayoutStatus = "failed"
	PayoutStatusCancelled  PayoutStatus = "cancelled"
)

// DeliveryAgentPayout represents a payout request for a delivery agent
type DeliveryAgentPayout struct {
	gorm.Model

	DeliveryAgentID  uint `json:"delivery_agent_id" form:"delivery_agent_id" gorm:"index;not null"`

	RequestedAmount float64 `json:"requested_amount" form:"requested_amount" gorm:"type:decimal(14,2);not null"`
	FeeAmount       float64 `json:"fee_amount" form:"fee_amount" gorm:"type:decimal(14,2);default:0"`
	NetAmount       float64 `json:"net_amount" form:"net_amount" gorm:"type:decimal(14,2);not null"`

	Method          PayoutMethod `json:"method" form:"method" gorm:"size:32;not null"`
	AccountDetails  datatypes.JSONType[map[string]any] `json:"account_details" gorm:"type:jsonb"` // encrypted

	Status       PayoutStatus `json:"status" form:"status" gorm:"size:24;default:'pending';index"`
	ProcessedBy  *uint        `json:"processed_by,omitempty" form:"processed_by" gorm:"index"`
	ProcessedAt  *time.Time   `json:"processed_at,omitempty" form:"processed_at"`
	PaidAt       *time.Time   `json:"paid_at,omitempty" form:"paid_at" gorm:"index"`

	FailureReason string `json:"failure_reason,omitempty" form:"failure_reason" gorm:"size:500"`
	ReferenceID   string `json:"reference_id,omitempty" form:"reference_id" gorm:"size:128"` // Bank reference

	Notes string `json:"notes,omitempty" form:"notes" gorm:"size:500"`

	// Relations
	DeliveryAgent *DeliveryAgent `json:"-" gorm:"foreignKey:DeliveryAgentID;references:ID"`
	Processor     *interface{}   `json:"-" gorm:"foreignKey:ProcessedBy;references:ID"`
}

// TableName returns the table name
func (DeliveryAgentPayout) TableName() string {
	return "delivery_agent_payouts"
}

// IsPending checks if payout is pending
func (p *DeliveryAgentPayout) IsPending() bool {
	return p.Status == "pending"
}

// IsProcessing checks if payout is being processed
func (p *DeliveryAgentPayout) IsProcessing() bool {
	return p.Status == "processing"
}

// IsPaid checks if payout is paid
func (p *DeliveryAgentPayout) IsPaid() bool {
	return p.Status == "paid" && p.PaidAt != nil
}

// IsFailed checks if payout failed
func (p *DeliveryAgentPayout) IsFailed() bool {
	return p.Status == "failed"
}

// CanCancel checks if payout can be cancelled
func (p *DeliveryAgentPayout) CanCancel() bool {
	return p.Status == "pending" || p.Status == "processing"
}

// CalculateNetAmount calculates net amount after fee
func (p *DeliveryAgentPayout) CalculateNetAmount() float64 {
	return p.RequestedAmount - p.FeeAmount
}