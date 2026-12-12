package logistics

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// SettlementStatus defines the status of a logistics settlement.
type SettlementStatus string

const (
	SettlementStatusDraft     SettlementStatus = "DRAFT"
	SettlementStatusPending   SettlementStatus = "PENDING"
	SettlementStatusApproved  SettlementStatus = "APPROVED"
	SettlementStatusPaid      SettlementStatus = "PAID"
	SettlementStatusDisputed  SettlementStatus = "DISPUTED"
	SettlementStatusCancelled SettlementStatus = "CANCELLED"
)

// SettlementType defines the type of settlement period.
type SettlementType string

const (
	SettlementTypeDaily    SettlementType   = "DAILY"
	SettlementTypeWeekly   SettlementType   = "WEEKLY"
	SettlementTypeBiweekly SettlementType   = "BIWEEKLY"
	SettlementTypeMonthly  SettlementStatus = "MONTHLY"
)

// LogisticsSettlement represents a settlement period for driver payouts.
type LogisticsSettlement struct {
	gorm.Model

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	DriverID uint `json:"driver_id" form:"driver_id" gorm:"index;not null"`

	Type SettlementType `json:"type" form:"type" gorm:"size:24;not null;index"`

	PeriodStart time.Time `json:"period_start" form:"period_start" gorm:"index;not null"`
	PeriodEnd   time.Time `json:"period_end" form:"period_end" gorm:"index;not null"`

	TotalDeliveries     int `json:"total_deliveries" form:"total_deliveries" gorm:"default:0"`
	CompletedDeliveries int `json:"completed_deliveries" form:"completed_deliveries" gorm:"default:0"`
	FailedDeliveries    int `json:"failed_deliveries" form:"failed_deliveries" gorm:"default:0"`
	CancelledDeliveries int `json:"cancelled_deliveries" form:"cancelled_deliveries" gorm:"default:0"`

	TotalDistanceKm float64 `json:"total_distance_km" form:"total_distance_km" gorm:"type:decimal(10,2);default:0"`
	TotalWeightKg   float64 `json:"total_weight_kg" form:"total_weight_kg" gorm:"type:decimal(10,2);default:0"`

	GrossEarnings      float64 `json:"gross_earnings" form:"gross_earnings" gorm:"type:decimal(14,2);default:0"`
	PlatformCommission float64 `json:"platform_commission" form:"platform_commission" gorm:"type:decimal(14,2);default:0"`
	CashCollected      float64 `json:"cash_collected" form:"cash_collected" gorm:"type:decimal(14,2);default:0"`

	// Adjustments
	BonusAmount       float64 `json:"bonus_amount" form:"bonus_amount" gorm:"type:decimal(14,2);default:0"`     // Bonuses
	PenaltyAmount     float64 `json:"penalty_amount" form:"penalty_amount" gorm:"type:decimal(14,2);default:0"` // Penalties
	TipAmount         float64 `json:"tip_amount" form:"tip_amount" gorm:"type:decimal(14,2);default:0"`         // Customer tips
	FuelReimbursement float64 `json:"fuel_reimbursement" form:"fuel_reimbursement" gorm:"type:decimal(14,2);default:0"`
	OtherAdjustments  float64 `json:"other_adjustments" form:"other_adjustments" gorm:"type:decimal(14,2);default:0"`

	AdjustmentDetails datatypes.JSONType[[]AdjustmentDetail] `json:"adjustment_details,omitempty" gorm:"type:jsonb"`

	NetPayout float64 `json:"net_payout" form:"net_payout" gorm:"type:decimal(14,2);default:0"`

	Status SettlementStatus `json:"status" form:"status" gorm:"size:24;default:'DRAFT';index"`

	ApprovedBy *uint      `json:"approved_by,omitempty" form:"approved_by" gorm:"index"`
	ApprovedAt *time.Time `json:"approved_at,omitempty"`
	PaidAt     *time.Time `json:"paid_at,omitempty" gorm:"index"`

	PayoutMethod    string `json:"payout_method,omitempty" form:"payout_method" gorm:"size:32"`        // BANK_TRANSFER, CASH, WALLET, CARD
	PayoutReference string `json:"payout_reference,omitempty" form:"payout_reference" gorm:"size:128"` // Transaction ID

	Notes string `json:"notes,omitempty" form:"notes" gorm:"size:500"`

	// Relations
	Driver   *interface{} `json:"-" gorm:"foreignKey:DriverID;references:ID"`
	Approver *interface{} `json:"-" gorm:"foreignKey:ApprovedBy;references:ID"`
}

// AdjustmentDetail represents a single adjustment line item.
type AdjustmentDetail struct {
	Type        string    `json:"type"`                   // BONUS, PENALTY, TIP, FUEL, OTHER
	Description string    `json:"description"`            // Description of adjustment
	Amount      float64   `json:"amount"`                 // Amount (positive for bonus/tip, negative for penalty)
	ReferenceID *uint     `json:"reference_id,omitempty"` // Related order/call ID
	CreatedAt   time.Time `json:"created_at"`
}

// TableName returns the table name for the LogisticsSettlement model.
func (LogisticsSettlement) TableName() string {
	return "logistics_settlements"
}

// CalculateNetPayout calculates the net payout amount.
func (s *LogisticsSettlement) CalculateNetPayout() float64 {
	net := s.GrossEarnings - s.PlatformCommission
	net += s.BonusAmount + s.TipAmount + s.FuelReimbursement + s.OtherAdjustments
	net -= s.PenaltyAmount
	s.NetPayout = net
	return net
}

// CompletionRate returns the delivery completion rate percentage.
func (s *LogisticsSettlement) CompletionRate() float64 {
	if s.TotalDeliveries == 0 {
		return 0
	}
	return float64(s.CompletedDeliveries) / float64(s.TotalDeliveries) * 100
}

// FailureRate returns the delivery failure rate percentage.
func (s *LogisticsSettlement) FailureRate() float64 {
	if s.TotalDeliveries == 0 {
		return 0
	}
	return float64(s.FailedDeliveries) / float64(s.TotalDeliveries) * 100
}

// AverageEarningsPerDelivery returns average earnings per completed delivery.
func (s *LogisticsSettlement) AverageEarningsPerDelivery() float64 {
	if s.CompletedDeliveries == 0 {
		return 0
	}
	return s.GrossEarnings / float64(s.CompletedDeliveries)
}

// AverageDistancePerDelivery returns average distance per delivery.
func (s *LogisticsSettlement) AverageDistancePerDelivery() float64 {
	if s.CompletedDeliveries == 0 {
		return 0
	}
	return s.TotalDistanceKm / float64(s.CompletedDeliveries)
}

// IsPendingApproval checks if settlement is pending approval.
func (s *LogisticsSettlement) IsPendingApproval() bool {
	return s.Status == SettlementStatusPending || s.Status == SettlementStatusDraft
}

// IsPaid checks if settlement is paid.
func (s *LogisticsSettlement) IsPaid() bool {
	return s.Status == SettlementStatusPaid
}

// DaysSincePeriodEnd returns days since period ended.
func (s *LogisticsSettlement) DaysSincePeriodEnd() int {
	diff := time.Now().Sub(s.PeriodEnd)
	if diff < 0 {
		return 0
	}
	return int(diff.Hours() / 24)
}
