package vendors

import (
	"time"

	"caravan/pkg/models/users"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// VendorPayoutStatus represents the lifecycle state of a payout request.
type VendorPayoutStatus string

const (
	VendorPayoutPending   VendorPayoutStatus = "PENDING"
	VendorPayoutApproved  VendorPayoutStatus = "APPROVED"
	VendorPayoutProcessing VendorPayoutStatus = "PROCESSING"
	VendorPayoutCompleted VendorPayoutStatus = "COMPLETED"
	VendorPayoutFailed    VendorPayoutStatus = "FAILED"
	VendorPayoutCancelled VendorPayoutStatus = "CANCELLED"
)

// VendorPayoutMethod represents the payout method.
type VendorPayoutMethod string

const (
	VendorPayoutBankTransfer VendorPayoutMethod = "BANK_TRANSFER"
	VendorPayoutWallet       VendorPayoutMethod = "WALLET"
	VendorPayoutCard         VendorPayoutMethod = "CARD"
	VendorPayoutMobileMoney  VendorPayoutMethod = "MOBILE_MONEY"
)

// VendorPayout represents a vendor payout request.
type VendorPayout struct {
	gorm.Model

	Code          string             `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`
	BusinessID    uint               `json:"business_id" form:"business_id" gorm:"index;not null"`

	RequestedAmount float64           `json:"requested_amount" form:"requested_amount" gorm:"type:decimal(16,2);not null"`
	FeeAmount       float64           `json:"fee_amount,omitempty" form:"fee_amount" gorm:"type:decimal(16,2);default:0.00"`
	NetAmount       float64           `json:"net_amount" form:"net_amount" gorm:"type:decimal(16,2);not null"`

	Method          VendorPayoutMethod `json:"method" form:"method" gorm:"size:32;not null"`
	AccountTitle    string             `json:"account_title,omitempty" form:"account_title" gorm:"size:120"`
	AccountNumber   string             `json:"account_number,omitempty" form:"account_number" gorm:"size:64"`
	BankName        string             `json:"bank_name,omitempty" form:"bank_name" gorm:"size:120"`
	Branch          string             `json:"branch,omitempty" form:"branch" gorm:"size:120"`
	SWIFT           string             `json:"swift,omitempty" form:"swift" gorm:"size:64"`
	IBAN            string             `json:"iban,omitempty" form:"iban" gorm:"size:64"`
	WalletID        string             `json:"wallet_id,omitempty" form:"wallet_id" gorm:"size:64"`
	PhoneNumber     string             `json:"phone_number,omitempty" form:"phone_number" gorm:"size:32"`

	Status         VendorPayoutStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING';index;not null"`
	FailureReason  string             `json:"failure_reason,omitempty" form:"failure_reason" gorm:"size:500"`
	Reference      string             `json:"reference,omitempty" form:"reference" gorm:"size:120"`

	ProcessedBy    *uint              `json:"processed_by,omitempty" gorm:"index"`
	ProcessedByAdmin *users.Admin     `json:"processed_by_admin,omitempty" gorm:"foreignKey:ProcessedBy;references:ID"`
	ProcessedAt    *time.Time         `json:"processed_at,omitempty" form:"-"`

	Metadata       map[string]any     `json:"metadata,omitempty" gorm:"type:jsonb"`
}

func (p *VendorPayout) BeforeCreate(tx *gorm.DB) error {
	if p.Code == "" {
		p.Code = uuid.New().String()
	}
	if p.Status == "" {
		p.Status = VendorPayoutPending
	}
	if p.NetAmount == 0 {
		p.NetAmount = p.RequestedAmount - p.FeeAmount
	}
	return nil
}

// VendorPayoutCreateRequest is the payload for requesting a payout.
type VendorPayoutCreateRequest struct {
	RequestedAmount float64            `json:"requested_amount" form:"requested_amount" binding:"required,gt=0"`
	FeeAmount       float64            `json:"fee_amount,omitempty" form:"fee_amount"`
	Method          VendorPayoutMethod `json:"method" form:"method" binding:"required"`
	AccountTitle    string             `json:"account_title,omitempty" form:"account_title"`
	AccountNumber   string             `json:"account_number,omitempty" form:"account_number"`
	BankName        string             `json:"bank_name,omitempty" form:"bank_name"`
	Branch          string             `json:"branch,omitempty" form:"branch"`
	SWIFT           string             `json:"swift,omitempty" form:"swift"`
	IBAN            string             `json:"iban,omitempty" form:"iban"`
	WalletID        string             `json:"wallet_id,omitempty" form:"wallet_id"`
	PhoneNumber     string             `json:"phone_number,omitempty" form:"phone_number"`
}

// VendorPayoutProcessRequest is the payload for admin processing a payout.
type VendorPayoutProcessRequest struct {
	Status        VendorPayoutStatus `json:"status" binding:"required"` // APPROVED, PROCESSING, COMPLETED, FAILED, CANCELLED
	FailureReason string             `json:"failure_reason,omitempty"`
	AdminNote     string             `json:"admin_note,omitempty"`
	Reference     string             `json:"reference,omitempty"`
}