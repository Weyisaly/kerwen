package vendors

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// VendorPayoutStatus tracks the lifecycle of a vendor withdrawal / payout request.
type VendorPayoutStatus string

const (
	VendorPayoutPending    VendorPayoutStatus = "PENDING"    // Requested, awaiting admin approval
	VendorPayoutApproved   VendorPayoutStatus = "APPROVED"   // Approved, funds released
	VendorPayoutProcessing VendorPayoutStatus = "PROCESSING" // Being transferred
	VendorPayoutCompleted  VendorPayoutStatus = "COMPLETED"  // Funds delivered
	VendorPayoutFailed     VendorPayoutStatus = "FAILED"     // Transfer failed
	VendorPayoutCancelled  VendorPayoutStatus = "CANCELLED"  // Cancelled by admin or vendor
)

// VendorPayoutMethod is the disbursement channel.
type VendorPayoutMethod string

const (
	VendorPayoutBankTransfer VendorPayoutMethod = "BANK_TRANSFER"
	VendorPayoutWallet       VendorPayoutMethod = "WALLET"
	VendorPayoutCash         VendorPayoutMethod = "CASH"
)

// VendorPayout is a withdrawal request from a vendor's available earnings.
type VendorPayout struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	// Requested amounts
	RequestedAmount float64 `json:"requested_amount" form:"requested_amount" gorm:"type:decimal(16,2);not null"`
	FeeAmount       float64 `json:"fee_amount,omitempty" form:"fee_amount" gorm:"type:decimal(16,2);default:0.00"`
	NetAmount       float64 `json:"net_amount" form:"net_amount" gorm:"type:decimal(16,2);not null"` // Requested - fee
	CurrencyCode    string  `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`

	// Disbursement details
	Method        VendorPayoutMethod `json:"method" form:"method" gorm:"size:32;not null"`
	AccountTitle  string             `json:"account_title,omitempty" form:"account_title" gorm:"size:255"`
	AccountNumber string             `json:"account_number,omitempty" form:"account_number" gorm:"size:100"`
	BankName      string             `json:"bank_name,omitempty" form:"bank_name" gorm:"size:128"`
	Branch        string             `json:"branch,omitempty" form:"branch" gorm:"size:128"`
	SWIFT         string             `json:"swift,omitempty" form:"swift" gorm:"size:32"`
	IBAN          string             `json:"iban,omitempty" form:"iban" gorm:"size:34"`
	WalletID      string             `json:"wallet_id,omitempty" form:"wallet_id" gorm:"size:128"`
	PhoneNumber   string             `json:"phone_number,omitempty" form:"phone_number" gorm:"size:32"` // For mobile money

	// Lifecycle
	Status        VendorPayoutStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING';index;not null"`
	ApprovedBy    *uint              `json:"approved_by,omitempty" gorm:"index"`
	ApprovedAt    *time.Time         `json:"approved_at,omitempty" form:"-" gorm:"-"`
	ProcessedAt   *time.Time         `json:"processed_at,omitempty" form:"-" gorm:"-"`
	CompletedAt   *time.Time         `json:"completed_at,omitempty" form:"-" gorm:"-"`
	FailureReason string             `json:"failure_reason,omitempty" form:"-" gorm:"size:500"`
	AdminNote     string             `json:"admin_note,omitempty" form:"-" gorm:"size:500"`

	// Linked earnings settled by this payout
	Earnings []VendorEarning `json:"earnings,omitempty" gorm:"foreignKey:PayoutID;references:ID"`

	RequestedAt *time.Time `json:"requested_at,omitempty" form:"-" gorm:"-"`
	Reference   string     `json:"reference,omitempty" form:"reference" gorm:"size:64"` // External transfer reference
}

func (p *VendorPayout) BeforeCreate(tx *gorm.DB) error {
	if p.Code == "" {
		p.Code = uuid.New().String()
	}
	if p.Status == "" {
		p.Status = VendorPayoutPending
	}
	if p.CurrencyCode == "" {
		p.CurrencyCode = "TMT"
	}
	if p.RequestedAt == nil {
		now := time.Now().UTC()
		p.RequestedAt = &now
	}
	if p.NetAmount == 0 {
		p.NetAmount = p.RequestedAmount - p.FeeAmount
	}
	return nil
}
