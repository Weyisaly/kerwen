package delivery

import (
	"time"

	"gorm.io/gorm"
)

// DeliveryAgentEarnings is an auditable earnings ledger entry for a courier.
type DeliveryAgentEarnings struct {
	gorm.Model
	DeliveryAgentID uint          `json:"delivery_agent_id" gorm:"index;not null"`
	DeliveryCallID  *uint         `json:"delivery_call_id,omitempty" gorm:"index"`
	Type            string        `json:"type" gorm:"size:32;not null;index"`
	Amount          float64       `json:"amount" gorm:"type:decimal(14,2);not null;default:0"`
	CurrencyCode    string        `json:"currency_code" gorm:"size:3;not null;default:'TMT'"`
	Description     string        `json:"description,omitempty" gorm:"size:255"`
	Status          string        `json:"status" gorm:"size:24;not null;default:'pending';index"`
	PayoutID        *uint         `json:"payout_id,omitempty" gorm:"index"`
	PaidOutAt       *time.Time    `json:"paid_out_at,omitempty"`
	DeliveryCall    *DeliveryCall `json:"delivery_call,omitempty" gorm:"foreignKey:DeliveryCallID;references:ID"`
}

func (DeliveryAgentEarnings) TableName() string { return "delivery_agent_earnings" }
