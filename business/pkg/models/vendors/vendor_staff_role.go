package vendors

import (
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// VendorStaffRole defines a staff member's scoped permissions within a vendor business.
type VendorStaffRole struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	Name        string `json:"name" form:"name" gorm:"size:128;not null"` // e.g. "Store Manager", "Accountant"
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`

	// Permission codes granted to this role (e.g. "products.write", "orders.read", "finance.read")
	Permissions datatypes.JSONType[[]string] `json:"permissions" gorm:"type:jsonb"`

	IsSystem bool `json:"is_system" form:"is_system" gorm:"default:false"` // cannot be deleted
	IsActive bool `json:"is_active" form:"is_active" gorm:"default:true;index"`

	EmployeeCount int `json:"employee_count,omitempty" gorm:"-"` // populated at query time
}
