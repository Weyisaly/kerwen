package delivery_agent

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// EarningsType defines the type of earnings
type EarningsType string

const (
	EarningsTypeDeliveryFee EarningsType = "delivery_fee"
	EarningsTypeTip         EarningsType = "tip"
	EarningsTypeBonus       EarningsType = "bonus"
	EarningsTypePenalty     EarningsType = "penalty"
	EarningsTypeSurge       EarningsType = "surge"
	EarningsTypeReferral    EarningsType = "referral"
	EarningsTypeSalary      EarningsType = "salary"
	EarningsTypeAdjustment  EarningsType = "adjustment"
)

// EarningsStatus defines the status of earnings
type EarningsStatus string

const (
	EarningsStatusPending   EarningsStatus = "pending"
	EarningsStatusAvailable EarningsStatus = "available"
	EarningsStatusPaidOut   EarningsStatus = "paid_out"
	EarningsStatusCancelled EarningsStatus = "cancelled"
)

// DeliveryAgentEarnings represents granular earnings for a delivery agent
type DeliveryAgentEarnings struct {
	gorm.Model

	DeliveryAgentID uint `json:"delivery_agent_id" form:"delivery_agent_id" gorm:"index;not null"`
	DeliveryCallID  *uint `json:"delivery_call_id,omitempty" form:"delivery_call_id" gorm:"index"`

	Type        EarningsType   `json:"type" form:"type" gorm:"size:32;not null;index"`
	Amount      float64        `json:"amount" form:"amount" gorm:"type:decimal(14,2);not null"`
	CurrencyCode string        `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT'"`
	Description string         `json:"description,omitempty" form:"description" gorm:"size:255"`

	Status     EarningsStatus `json:"status" form:"status" gorm:"size:24;default:'pending';index"`
	PaidOutAt  *time.Time     `json:"paid_out_at,omitempty" form:"paid_out_at" gorm:"index"`
	PayoutID   *uint          `json:"payout_id,omitempty" form:"payout_id" gorm:"index"`

	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relations
	DeliveryAgent *DeliveryAgent `json:"-" gorm:"foreignKey:DeliveryAgentID;references:ID"`
	DeliveryCall  *interface{}   `json:"-" gorm:"foreignKey:DeliveryCallID;references:ID"`
}

// TableName returns the table name
func (DeliveryAgentEarnings) TableName() string {
	return "delivery_agent_earnings"
}

// IsPaidOut checks if earnings have been paid out
func (e *DeliveryAgentEarnings) IsPaidOut() bool {
	return e.Status == "paid_out" && e.PaidOutAt != nil
}

// IsAvailable checks if earnings are available for payout
func (e *DeliveryAgentEarnings) IsAvailable() bool {
	return e.Status == "available"
}

// SetMetadata sets a metadata value
func (e *DeliveryAgentEarnings) SetMetadata(key string, value any) {
	data := e.Metadata.Data()
	if data == nil {
		data = make(map[string]any)
	}
	data[key] = value
	e.Metadata = datatypes.NewJSONType(data)
}

// GetMetadata gets a metadata value
func (e *DeliveryAgentEarnings) GetMetadata(key string) (any, bool) {
	data := e.Metadata.Data()
	if data == nil {
		return nil, false
	}
	val, ok := data[key]
	return val, ok
}