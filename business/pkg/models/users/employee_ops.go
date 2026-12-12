package users

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// EmployeeShift is one clocked work period with optional cash-up.
type EmployeeShift struct {
	gorm.Model
	EmployeeID      uint       `json:"employee_id" gorm:"index;not null"`
	BusinessID      uint       `json:"business_id" gorm:"index;not null"`
	BranchID        *uint      `json:"branch_id,omitempty" gorm:"index"`
	StartedAt       time.Time  `json:"started_at" gorm:"index"`
	EndedAt         *time.Time `json:"ended_at,omitempty"`
	OpeningCash     float64    `json:"opening_cash" gorm:"type:decimal(14,2);default:0"`
	ClosingExpected float64    `json:"closing_expected" gorm:"type:decimal(14,2);default:0"`
	ClosingCounted  float64    `json:"closing_counted" gorm:"type:decimal(14,2);default:0"`
	Discrepancy     float64    `json:"discrepancy" gorm:"type:decimal(14,2);default:0"`
	DiscrepancyNote string     `json:"discrepancy_note,omitempty" gorm:"size:500"`
	DeviceName      string     `json:"device_name,omitempty" gorm:"size:120"`
	Status          string     `json:"status" gorm:"size:16;default:'OPEN';index"` // OPEN, CLOSED
}

// EmployeeBreak is a pause during an open shift.
type EmployeeBreak struct {
	gorm.Model
	ShiftID    uint       `json:"shift_id" gorm:"index;not null"`
	EmployeeID uint       `json:"employee_id" gorm:"index;not null"`
	StartedAt  time.Time  `json:"started_at"`
	EndedAt    *time.Time `json:"ended_at,omitempty"`
}

// EmployeeDevice is a POS tablet / PIN session.
type EmployeeDevice struct {
	gorm.Model
	EmployeeID  uint       `json:"employee_id" gorm:"index;not null"`
	DeviceName  string     `json:"device_name" gorm:"size:120"`
	PushToken   string     `json:"push_token,omitempty" gorm:"size:255"`
	RefreshHash string     `json:"-" gorm:"size:64;index"`
	LastSeenAt  time.Time  `json:"last_seen_at"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
}

// EmployeeOfflineEvent is an action captured while the terminal was offline.
type EmployeeOfflineEvent struct {
	gorm.Model
	EmployeeID uint                               `json:"employee_id" gorm:"index;not null"`
	BusinessID uint                               `json:"business_id" gorm:"index;not null"`
	EventType  string                             `json:"event_type" gorm:"size:64;not null"`
	Payload    datatypes.JSONType[map[string]any] `json:"payload,omitempty" gorm:"type:jsonb"`
	OccurredAt time.Time                          `json:"occurred_at"`
	AppliedAt  *time.Time                         `json:"applied_at,omitempty"`
	Status     string                             `json:"status" gorm:"size:16;default:'QUEUED';index"` // QUEUED, APPLIED, FAILED
}

// DiningTable is a physical seat group on the floor map.
type DiningTable struct {
	gorm.Model
	BusinessID       uint       `json:"business_id" gorm:"uniqueIndex:idx_dining_table;not null"`
	BranchID         *uint      `json:"branch_id,omitempty" gorm:"uniqueIndex:idx_dining_table"`
	Number           string     `json:"number" gorm:"size:32;uniqueIndex:idx_dining_table;not null"`
	Name             string     `json:"name,omitempty" gorm:"size:80"`
	Seats            int        `json:"seats" gorm:"default:4"`
	Section          string     `json:"section,omitempty" gorm:"size:64;index"`
	AssignedWaiterID *uint      `json:"assigned_waiter_id,omitempty" gorm:"index"`
	CurrentOrderID   *uint      `json:"current_order_id,omitempty" gorm:"index"`
	Status           string     `json:"status" gorm:"size:16;default:'FREE';index"` // FREE, SEATED, OCCUPIED, BILL, DIRTY
	Covers           int        `json:"covers" gorm:"default:0"`
	SeatedAt         *time.Time `json:"seated_at,omitempty"`
	PosX             float64    `json:"pos_x"`
	PosY             float64    `json:"pos_y"`
	IsActive         bool       `json:"is_active" gorm:"default:true"`
}

// KitchenStation is a cook screen filter (grill, fry, bar, dessert).
type KitchenStation struct {
	gorm.Model
	BusinessID uint   `json:"business_id" gorm:"uniqueIndex:idx_kitchen_station;not null"`
	BranchID   *uint  `json:"branch_id,omitempty" gorm:"uniqueIndex:idx_kitchen_station"`
	Code       string `json:"code" gorm:"size:32;uniqueIndex:idx_kitchen_station;not null"`
	Name       string `json:"name" gorm:"size:80;not null"`
	SortOrder  int    `json:"sort_order" gorm:"default:0"`
	IsPaused   bool   `json:"is_paused" gorm:"default:false"`
}

// CashDrawerSession is one till open/close for a cashier.
type CashDrawerSession struct {
	gorm.Model
	EmployeeID   uint       `json:"employee_id" gorm:"index;not null"`
	BusinessID   uint       `json:"business_id" gorm:"index;not null"`
	BranchID     *uint      `json:"branch_id,omitempty" gorm:"index"`
	ShiftID      *uint      `json:"shift_id,omitempty" gorm:"index"`
	OpeningFloat float64    `json:"opening_float" gorm:"type:decimal(14,2);default:0"`
	ExpectedCash float64    `json:"expected_cash" gorm:"type:decimal(14,2);default:0"`
	CountedCash  float64    `json:"counted_cash" gorm:"type:decimal(14,2);default:0"`
	Discrepancy  float64    `json:"discrepancy" gorm:"type:decimal(14,2);default:0"`
	Status       string     `json:"status" gorm:"size:16;default:'OPEN';index"` // OPEN, CLOSED
	OpenedAt     time.Time  `json:"opened_at"`
	ClosedAt     *time.Time `json:"closed_at,omitempty"`
	CloseNote    string     `json:"close_note,omitempty" gorm:"size:500"`
}

// CashDrawerEvent is a no-sale, drop, sale, or refund against a till.
type CashDrawerEvent struct {
	gorm.Model
	SessionID  uint    `json:"session_id" gorm:"index;not null"`
	EmployeeID uint    `json:"employee_id" gorm:"index;not null"`
	Kind       string  `json:"kind" gorm:"size:24;not null"` // SALE, REFUND, NO_SALE, DROP, OPEN
	Amount     float64 `json:"amount" gorm:"type:decimal(14,2);default:0"`
	Note       string  `json:"note,omitempty" gorm:"size:255"`
	OrderID    *uint   `json:"order_id,omitempty" gorm:"index"`
}

// OperatorCallback is a phone-desk reminder, not an SMS/call gateway.
type OperatorCallback struct {
	gorm.Model
	BusinessID    uint       `json:"business_id" gorm:"index;not null"`
	EmployeeID    uint       `json:"employee_id" gorm:"index;not null"`
	CustomerID    *uint      `json:"customer_id,omitempty"`
	CustomerPhone string     `json:"customer_phone" gorm:"size:32;index"`
	CustomerName  string     `json:"customer_name,omitempty" gorm:"size:120"`
	Note          string     `json:"note,omitempty" gorm:"size:500"`
	Status        string     `json:"status" gorm:"size:16;default:'OPEN';index"` // OPEN, DONE, LATER
	CallBackAt    *time.Time `json:"call_back_at,omitempty"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
}

// ManagerApproval is a floor override (void, discount, refund, comp).
type ManagerApproval struct {
	gorm.Model
	BusinessID  uint    `json:"business_id" gorm:"index;not null"`
	RequesterID uint    `json:"requester_id" gorm:"index;not null"`
	ApproverID  *uint   `json:"approver_id,omitempty"`
	Kind        string  `json:"kind" gorm:"size:32;not null"` // VOID, DISCOUNT, REFUND, COMP, OVERRIDE_CLOCK, PRICE
	OrderID     *uint   `json:"order_id,omitempty" gorm:"index"`
	ItemID      *uint   `json:"item_id,omitempty"`
	Amount      float64 `json:"amount" gorm:"type:decimal(14,2);default:0"`
	Reason      string  `json:"reason,omitempty" gorm:"size:500"`
	Status      string  `json:"status" gorm:"size:16;default:'APPROVED';index"`
}
