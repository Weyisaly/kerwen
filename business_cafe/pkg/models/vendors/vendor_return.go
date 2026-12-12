package vendors

import (
	"time"

	"caravan/pkg/models/users"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// VendorReturnStatus represents the lifecycle state of a return request.
type VendorReturnStatus string

const (
	VendorReturnPending   VendorReturnStatus = "PENDING"
	VendorReturnApproved  VendorReturnStatus = "APPROVED"
	VendorReturnRejected  VendorReturnStatus = "REJECTED"
	VendorReturnCompleted VendorReturnStatus = "COMPLETED"
	VendorReturnCancelled VendorReturnStatus = "CANCELLED"
)

// VendorReturnReason represents the reason for a return.
type VendorReturnReason string

const (
	VendorReturnWrongItem      VendorReturnReason = "WRONG_ITEM"
	VendorReturnDamaged        VendorReturnReason = "DAMAGED"
	VendorReturnQuality        VendorReturnReason = "QUALITY"
	VendorReturnChangedMind    VendorReturnReason = "CHANGED_MIND"
	VendorReturnLateDelivery   VendorReturnReason = "LATE_DELIVERY"
	VendorReturnOther          VendorReturnReason = "OTHER"
)

// VendorReturn represents a customer return/refund request.
type VendorReturn struct {
	gorm.Model

	Code          string             `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`
	BusinessID    uint               `json:"business_id" form:"business_id" gorm:"index;not null"`

	OrderID       uint               `json:"order_id" form:"order_id" gorm:"index;not null"`
	OrderCode     string             `json:"order_code" form:"order_code" gorm:"size:36;index"`

	CustomerID    uint               `json:"customer_id" form:"customer_id" gorm:"index;not null"`
	CustomerName  string             `json:"customer_name" form:"customer_name" gorm:"size:120"`

	Reason        VendorReturnReason `json:"reason" form:"reason" gorm:"size:32;not null"`
	Description   string             `json:"description,omitempty" form:"description" gorm:"size:500"`

	Items         []VendorReturnItem `json:"items,omitempty" gorm:"foreignKey:ReturnID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	RefundAmount  float64            `json:"refund_amount" form:"refund_amount" gorm:"type:decimal(16,2);not null"`
	Status        VendorReturnStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING';index;not null"`

	ResolvedBy    *uint              `json:"resolved_by,omitempty" gorm:"index"`
	ResolvedByAdmin *users.Admin     `json:"resolved_by_admin,omitempty" gorm:"foreignKey:ResolvedBy;references:ID"`
	ResolvedAt    *time.Time         `json:"resolved_at,omitempty" form:"-"`
	ResolutionNote string            `json:"resolution_note,omitempty" form:"resolution_note" gorm:"size:500"`

	Metadata      map[string]any     `json:"metadata,omitempty" gorm:"type:jsonb"`
}

func (r *VendorReturn) BeforeCreate(tx *gorm.DB) error {
	if r.Code == "" {
		r.Code = uuid.New().String()
	}
	if r.Status == "" {
		r.Status = VendorReturnPending
	}
	return nil
}

// VendorReturnItem represents an item in a return request.
type VendorReturnItem struct {
	gorm.Model

	ReturnID    uint    `json:"return_id" form:"return_id" gorm:"index;not null"`
	OrderItemID uint    `json:"order_item_id" form:"order_item_id" gorm:"index;not null"`
	ProductID   uint    `json:"product_id" form:"product_id" gorm:"index;not null"`
	Quantity    float64 `json:"quantity" form:"quantity" gorm:"type:decimal(12,2);not null"`
	UnitPrice   float64 `json:"unit_price" form:"unit_price" gorm:"type:decimal(14,2);not null"`
	TotalPrice  float64 `json:"total_price" form:"total_price" gorm:"type:decimal(14,2);not null"`
	Reason      string  `json:"reason,omitempty" form:"reason" gorm:"size:500"`
}

// VendorReturnRespondRequest is the payload for vendor responding to a return.
type VendorReturnRespondRequest struct {
	Status         VendorReturnStatus `json:"status" binding:"required"` // APPROVED or REJECTED
	ResolutionNote string             `json:"resolution_note,omitempty"`
}