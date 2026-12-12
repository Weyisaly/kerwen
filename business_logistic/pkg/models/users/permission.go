package users

import (
	"time"

	"gorm.io/gorm"
)

// Access role constants for platform administrators.
const (
	AdminRoleSuperAdmin       = "super_admin"
	AdminRoleFinanceManager   = "finance_manager"
	AdminRoleOrderManager     = "order_manager"
	AdminRoleCatalogManager   = "catalog_manager"
	AdminRoleDeliveryManager  = "delivery_manager"
	AdminRoleMarketingManager = "marketing_manager"
	AdminRoleSupportManager   = "support_manager"
	AdminRoleUserManager      = "user_manager"
	AdminRoleSystemAdmin      = "system_admin"
	AdminRoleAdmin            = "admin"
)

// Permission represents a granular, uniquely coded capability in the admin platform.
type Permission struct {
	gorm.Model
	Code        string `json:"code" gorm:"size:120;uniqueIndex;not null"`
	Name        string `json:"name" gorm:"size:160;not null"`
	Module      string `json:"module" gorm:"size:64;index;not null"`
	Description string `json:"description" gorm:"size:500"`
	IsActive    bool   `json:"is_active" gorm:"default:true;index"`
}

// AdminPermission is the join table linking an Admin to individual Permission records.
type AdminPermission struct {
	ID           uint      `json:"id" gorm:"primaryKey"`
	AdminID      uint      `json:"admin_id" gorm:"uniqueIndex:idx_admin_permission;not null"`
	PermissionID uint      `json:"permission_id" gorm:"uniqueIndex:idx_admin_permission;not null"`
	GrantedBy    uint      `json:"granted_by,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}
