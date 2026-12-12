package vendors

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ReturnStatus represents the lifecycle of a return/refund request.
type ReturnStatus string

const (
	ReturnStatusPending   ReturnStatus = "PENDING"   // Submitted, awaiting review
	ReturnStatusApproved  ReturnStatus = "APPROVED"  // Approved for refund
	ReturnStatusRejected  ReturnStatus = "REJECTED"  // Rejected
	ReturnStatusCompleted ReturnStatus = "COMPLETED" // Refund processed
)

// ReturnReason categorizes why a customer wants to return an item.
type ReturnReason string

const (
	ReturnReasonDamaged        ReturnReason = "DAMAGED"          // Item arrived damaged
	ReturnReasonWrongItem      ReturnReason = "WRONG_ITEM"       // Wrong item delivered
	ReturnReasonNotAsDescribed ReturnReason = "NOT_AS_DESCRIBED" // Item does not match description
	ReturnReasonChangedMind    ReturnReason = "CHANGED_MIND"     // Customer changed their mind
	ReturnReasonOther          ReturnReason = "OTHER"            // Other reason
)

// ReturnRequest represents a customer return/refund request for a vendor's order.
type ReturnRequest struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	OrderID     uint  `json:"order_id" form:"order_id" gorm:"index;not null"`
	OrderItemID *uint `json:"order_item_id,omitempty" form:"order_item_id" gorm:"index"`
	BusinessID  uint  `json:"business_id" form:"business_id" gorm:"index;not null"`
	CustomerID  uint  `json:"customer_id" form:"customer_id" gorm:"index;not null"`

	Reason ReturnReason `json:"reason" form:"reason" gorm:"size:64;not null;index"`
	Note   string       `json:"note,omitempty" form:"note" gorm:"size:500"`

	Quantity     float64 `json:"quantity" form:"quantity" gorm:"type:decimal(12,2);default:1"`
	RefundAmount float64 `json:"refund_amount" form:"refund_amount" gorm:"type:decimal(14,2);default:0"`

	Status        ReturnStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING';index"`
	MerchantReply string       `json:"merchant_reply,omitempty" form:"merchant_reply" gorm:"size:500"`
	PhotoURL      string       `json:"photo_url,omitempty" form:"photo_url" gorm:"size:500"`

	ResolvedAt *time.Time `json:"resolved_at,omitempty" form:"-"`
}

func (r *ReturnRequest) BeforeCreate(tx *gorm.DB) error {
	if r.Code == "" {
		r.Code = uuid.New().String()
	}
	if r.Status == "" {
		r.Status = ReturnStatusPending
	}
	return nil
}
