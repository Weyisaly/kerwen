package delivery

import (
	"caravan/shared/pkg/models/users"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// DeliveryAgentPayout stores a courier payout request and its processing state.
type DeliveryAgentPayout struct {
	gorm.Model
	DeliveryAgentID uint                                       `json:"delivery_agent_id" gorm:"index;not null"`
	RequestedAmount float64                                    `json:"requested_amount" gorm:"type:decimal(14,2);not null"`
	FeeAmount       float64                                    `json:"fee_amount" gorm:"type:decimal(14,2);not null;default:0"`
	NetAmount       float64                                    `json:"net_amount" gorm:"type:decimal(14,2);not null"`
	Method          string                                     `json:"method" gorm:"size:32;not null"`
	AccountDetails  datatypes.JSONType[map[string]interface{}] `json:"account_details,omitempty" gorm:"type:jsonb"`
	Status          string                                     `json:"status" gorm:"size:24;not null;default:'pending';index"`
	DeliveryAgent   *users.DeliveryAgent                       `json:"delivery_agent,omitempty" gorm:"foreignKey:DeliveryAgentID;references:ID"`
}

func (DeliveryAgentPayout) TableName() string { return "delivery_agent_payouts" }

func (p *DeliveryAgentPayout) CanCancel() bool { return p.Status == "pending" }
