package users

import (
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Admin represents a platform administrator account.
type Admin struct {
	gorm.Model
	Login          string                       `json:"login" form:"login" gorm:"size:120;uniqueIndex;not null"`
	Password       string                       `json:"-" form:"password"`
	UserRole       string                       `json:"user_role" form:"user_role" gorm:"size:32;default:'admin'"`
	AccessRole     string                       `json:"access_role" form:"access_role" gorm:"size:64;default:'admin'"`
	Name           string                       `json:"name" form:"name" gorm:"size:120"`
	Lastname       string                       `json:"lastname" form:"lastname" gorm:"size:120"`
	Avatar         string                       `json:"avatar" form:"avatar" gorm:"size:500"`
	Email          string                       `json:"email" form:"email" gorm:"size:160;index"`
	Permissions    datatypes.JSONType[[]string] `json:"permissions,omitempty" gorm:"type:jsonb"`
	PermissionList []Permission                 `json:"permission_list,omitempty" gorm:"many2many:admin_permissions;joinForeignKey:AdminID;joinReferences:PermissionID"`
	IsActive       bool                         `json:"is_active" form:"is_active" gorm:"default:true;index"`
}

// EffectivePermissions returns the deduplicated list of active permission codes for this admin.
// Super admins always receive the wildcard "*" permission.
func (a *Admin) EffectivePermissions() []string {
	if a.AccessRole == AdminRoleSuperAdmin {
		return []string{"*"}
	}

	seen := make(map[string]struct{}, len(a.PermissionList)+len(a.Permissions.Data()))
	codes := make([]string, 0, len(a.PermissionList)+len(a.Permissions.Data()))

	for _, p := range a.PermissionList {
		if !p.IsActive || p.Code == "" {
			continue
		}
		if _, ok := seen[p.Code]; !ok {
			seen[p.Code] = struct{}{}
			codes = append(codes, p.Code)
		}
	}

	for _, code := range a.Permissions.Data() {
		if code == "" {
			continue
		}
		if _, ok := seen[code]; !ok {
			seen[code] = struct{}{}
			codes = append(codes, code)
		}
	}

	return codes
}
