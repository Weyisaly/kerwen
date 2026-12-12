package users

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// EmployeeRole defines standard operational roles for staff members.
type EmployeeRole string

const (
	RoleOwner    EmployeeRole = "OWNER"    // Eýesi (Full access)
	RoleManager  EmployeeRole = "MANAGER"  // Dolandyryjy / Administrator
	RoleCashier  EmployeeRole = "CASHIER"  // Kassir / POS ulanyjy
	RoleCook     EmployeeRole = "COOK"     // Aşpez / Aşhana ekrany
	RoleWaiter   EmployeeRole = "WAITER"   // Ofisiant
	RoleCourier  EmployeeRole = "COURIER"  // Dükanyň / Restoranyň öz kuryeri
	RoleOperator EmployeeRole = "OPERATOR" // Sargyt kabul ediji operator
	RoleCustom   EmployeeRole = "CUSTOM"   // Ýörite ygtyýarlykly işgär
)

// BusinessEmployee represents an employee or staff member working for a BusinessAccount.
type BusinessEmployee struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	// Business linkage
	BusinessID uint             `json:"business_id" form:"business_id" gorm:"index;not null"`
	Business   *BusinessAccount `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Assigned Branch (optional: nil means works across all branches)
	BranchID *uint           `json:"branch_id,omitempty" form:"branch_id" gorm:"index"`
	Branch   *BusinessBranch `json:"branch,omitempty" gorm:"foreignKey:BranchID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Personal Info
	FirstName string `json:"first_name" form:"first_name" gorm:"size:120;not null"`
	LastName  string `json:"last_name,omitempty" form:"last_name" gorm:"size:120"`
	Phone     string `json:"phone" form:"phone" gorm:"size:32;not null;index"`
	Email     string `json:"email,omitempty" form:"email" gorm:"size:120"`
	Avatar    string `json:"avatar,omitempty" form:"avatar" gorm:"size:500"`

	// Authentication credentials
	Login    string `json:"login" form:"login" gorm:"size:120;uniqueIndex;not null"`
	Password string `json:"-" form:"password"`
	PinCode  string `json:"-" form:"pin_code" gorm:"size:8"` // 4-6 digit quick PIN for POS / Waiter terminals

	// Role & Granular Permissions
	Role            EmployeeRole                 `json:"role" form:"role" gorm:"size:32;default:'CASHIER';not null;index"`
	CustomRoleTitle string                       `json:"custom_role_title,omitempty" form:"custom_role_title" gorm:"size:120"` // e.g. "Baş Administrator", "Uly Aşpez"
	Permissions     datatypes.JSONType[[]string] `json:"permissions,omitempty" gorm:"type:jsonb"`                              // e.g. ["orders.create", "orders.refund", "pos.access", "inventory.edit"]

	// Shift & Operational Status
	IsActive       bool       `json:"is_active" form:"is_active" gorm:"default:true;index"`
	IsOnShift      bool       `json:"is_on_shift" form:"is_on_shift" gorm:"default:false;index"` // Currently on clock / working shift
	LastShiftStart *time.Time `json:"last_shift_start,omitempty" form:"last_shift_start"`
	LastShiftEnd   *time.Time `json:"last_shift_end,omitempty" form:"last_shift_end"`
	LastLoginAt    *time.Time `json:"last_login_at,omitempty" form:"last_login_at"`
	PushToken      string     `json:"push_token,omitempty" form:"push_token"`
	Language       string     `json:"language,omitempty" form:"language" gorm:"size:8;default:'tk'"`
	IsOnBreak      bool       `json:"is_on_break" form:"is_on_break" gorm:"default:false;index"`
	ActiveBranchID *uint      `json:"active_branch_id,omitempty" form:"active_branch_id" gorm:"index"`
	CurrentShiftID *uint      `json:"current_shift_id,omitempty" form:"current_shift_id" gorm:"index"`
	Balance        float64    `json:"balance" form:"balance" gorm:"-"`
}

func (e *BusinessEmployee) BeforeCreate(tx *gorm.DB) error {
	if e.Code == "" {
		e.Code = uuid.New().String()
	}
	return nil
}

// FullName returns first and last name combined.
func (e *BusinessEmployee) FullName() string {
	if e.LastName != "" {
		return e.FirstName + " " + e.LastName
	}
	return e.FirstName
}

// HasPermission checks if the employee has a specific permission.
func (e *BusinessEmployee) HasPermission(permission string) bool {
	if e.Role == RoleOwner || e.Role == RoleManager {
		return true
	}
	for _, p := range e.Permissions.Data() {
		if p == "*" || p == permission {
			return true
		}
	}
	return false
}
