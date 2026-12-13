package orders

import (
	"caravan/shared/pkg/models/users"
	"time"

	"gorm.io/gorm"
)

// OrderStatusHistory tracks lifecycle transitions and logs which staff member made the change.
type OrderStatusHistory struct {
	gorm.Model

	OrderID uint   `json:"order_id" form:"order_id" gorm:"index;not null"`
	Order   *Order `json:"order,omitempty" gorm:"foreignKey:OrderID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	Status  OrderStatus `json:"status" form:"status" gorm:"size:32;not null;index"`
	Comment string      `json:"comment,omitempty" form:"comment" gorm:"size:500"`

	// Staff member who updated the status
	ChangedByEmployeeID *uint                   `json:"changed_by_employee_id,omitempty" form:"changed_by_employee_id" gorm:"index"`
	ChangedByEmployee   *users.BusinessEmployee `json:"changed_by_employee,omitempty" gorm:"foreignKey:ChangedByEmployeeID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	ChangedByCustomerID *uint                   `json:"changed_by_customer_id,omitempty" form:"changed_by_customer_id" gorm:"index"`
	ChangedByCustomer   *users.Customer         `json:"changed_by_customer,omitempty" gorm:"foreignKey:ChangedByCustomerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	OccurredAt time.Time `json:"occurred_at" gorm:"index;default:CURRENT_TIMESTAMP"`
}
