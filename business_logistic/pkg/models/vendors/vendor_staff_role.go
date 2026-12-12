package vendors

import (
	"gorm.io/gorm"
)

// VendorStaffRole represents a custom role for vendor staff/employees.
type VendorStaffRole struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	Name        string `json:"name" form:"name" gorm:"size:120;not null;index"`
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`
	Permissions []string `json:"permissions" form:"permissions" gorm:"type:jsonb"`
	IsActive    bool   `json:"is_active" form:"is_active" gorm:"default:true;index"`
	IsDefault   bool   `json:"is_default" form:"is_default" gorm:"default:false"`
}

// VendorStaffRoleCreateRequest is the payload for creating a staff role.
type VendorStaffRoleCreateRequest struct {
	Name        string   `json:"name" form:"name" binding:"required"`
	Description string   `json:"description,omitempty" form:"description"`
	Permissions []string `json:"permissions" form:"permissions"`
	IsActive    *bool    `json:"is_active,omitempty" form:"is_active"`
}

// VendorStaffRoleUpdateRequest is the payload for updating a staff role.
type VendorStaffRoleUpdateRequest struct {
	Name        *string  `json:"name,omitempty" form:"name"`
	Description *string  `json:"description,omitempty" form:"description"`
	Permissions []string `json:"permissions,omitempty" form:"permissions"`
	IsActive    *bool    `json:"is_active,omitempty" form:"is_active"`
}