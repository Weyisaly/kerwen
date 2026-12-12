package orders

import (
	"time"

	"caravan/pkg/models/users"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// PaymentMethodType represents the type of saved payment method.
type PaymentMethodType string

const (
	PaymentMethodTypeCard      PaymentMethodType = "CARD"        // Credit/Debit card
	PaymentMethodTypeWallet    PaymentMethodType = "WALLET"      // Digital wallet (Apple Pay, Google Pay)
	PaymentMethodTypeBankAccount PaymentMethodType = "BANK_ACCOUNT" // Bank account for direct debit
	PaymentMethodTypeBNPL      PaymentMethodType = "BNPL"        // Buy Now Pay Later
)

// PaymentMethodBrand represents card brand.
type PaymentMethodBrand string

const (
	PaymentMethodBrandVisa       PaymentMethodBrand = "VISA"
	PaymentMethodBrandMastercard PaymentMethodBrand = "MASTERCARD"
	PaymentMethodBrandUnionPay   PaymentMethodBrand = "UNIONPAY"
	PaymentMethodBrandMir        PaymentMethodBrand = "MIR"
	PaymentMethodBrandAmex       PaymentMethodBrand = "AMEX"
	PaymentMethodBrandDiscover   PaymentMethodBrand = "DISCOVER"
	PaymentMethodBrandUnknown    PaymentMethodBrand = "UNKNOWN"
)

// SavedPaymentMethod represents a customer's saved payment method (tokenized).
type SavedPaymentMethod struct {
	gorm.Model

	CustomerID    uint                  `json:"customer_id" form:"customer_id" gorm:"index;not null"`
	Customer      *users.Customer       `json:"customer,omitempty" gorm:"foreignKey:CustomerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	Type          PaymentMethodType    `json:"type" form:"type" gorm:"size:32;not null;index"`
	Brand         PaymentMethodBrand   `json:"brand,omitempty" form:"brand" gorm:"size:32"`

	// Tokenized card details (never store full PAN)
	Token         string               `json:"token" form:"token" gorm:"size:128;uniqueIndex;not null"` // Gateway token
	Last4         string               `json:"last4" form:"last4" gorm:"size:4"`                        // Last 4 digits
	ExpiryMonth   int                  `json:"expiry_month" form:"expiry_month"`
	ExpiryYear    int                  `json:"expiry_year" form:"expiry_year"`
	CardholderName string              `json:"cardholder_name,omitempty" form:"cardholder_name" gorm:"size:120"`

	// For wallets (Apple Pay, Google Pay)
	WalletType    string               `json:"wallet_type,omitempty" form:"wallet_type" gorm:"size:32"` // apple_pay, google_pay, samsung_pay
	DeviceToken   string               `json:"device_token,omitempty" form:"device_token" gorm:"size:128"`

	// For bank accounts
	BankName      string               `json:"bank_name,omitempty" form:"bank_name" gorm:"size:120"`
	AccountLast4  string               `json:"account_last4,omitempty" form:"account_last4" gorm:"size:4"`

	// For BNPL
	BNPLProvider  string               `json:"bnpl_provider,omitempty" form:"bnpl_provider" gorm:"size:64"`

	// Status
	IsDefault     bool                 `json:"is_default" form:"is_default" gorm:"default:false;index"`
	IsActive      bool                 `json:"is_active" form:"is_active" gorm:"default:true;index"`
	IsVerified    bool                 `json:"is_verified" form:"is_verified" gorm:"default:false"` // Verified via 3DS or micro-deposit

	// Gateway metadata
	Gateway       string               `json:"gateway,omitempty" form:"gateway" gorm:"size:64"` // stripe, local_bank, etc.
	GatewayCustomerID string           `json:"gateway_customer_id,omitempty" form:"gateway_customer_id" gorm:"size:128"`
	GatewayPaymentMethodID string     `json:"gateway_payment_method_id,omitempty" form:"gateway_payment_method_id" gorm:"size:128"`

	Metadata      datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Usage tracking
	LastUsedAt    *time.Time           `json:"last_used_at,omitempty" gorm:"index"`
	UseCount      int                  `json:"use_count" form:"use_count" gorm:"default:0"`
}

func (p *SavedPaymentMethod) BeforeCreate(tx *gorm.DB) error {
	if p.Token == "" {
		p.Token = "tok_" + uuid.New().String()
	}
	return nil
}

// IsExpired checks if the card is expired.
func (p *SavedPaymentMethod) IsExpired() bool {
	if p.Type != PaymentMethodTypeCard {
		return false
	}
	now := time.Now()
	currentYear := now.Year() % 100
	currentMonth := int(now.Month())

	if p.ExpiryYear < currentYear {
		return true
	}
	if p.ExpiryYear == currentYear && p.ExpiryMonth < currentMonth {
		return true
	}
	return false
}

// GetDisplayName returns a user-friendly display name.
func (p *SavedPaymentMethod) GetDisplayName() string {
	switch p.Type {
	case PaymentMethodTypeCard:
		brand := string(p.Brand)
		if brand == "" {
			brand = "Card"
		}
		return brand + " •••• " + p.Last4
	case PaymentMethodTypeWallet:
		return p.WalletType + " Wallet"
	case PaymentMethodTypeBankAccount:
		return p.BankName + " •••• " + p.AccountLast4
	case PaymentMethodTypeBNPL:
		return p.BNPLProvider
	default:
		return "Payment Method"
	}
}

// GetOrCreateDefaultPaymentMethod gets the default payment method or creates a placeholder.
func GetOrCreateDefaultPaymentMethod(db *gorm.DB, customerID uint) (*SavedPaymentMethod, error) {
	var pm SavedPaymentMethod
	err := db.Where("customer_id = ? AND is_default = ? AND is_active = ?", customerID, true, true).First(&pm).Error
	if err == nil {
		return &pm, nil
	}
	if err != gorm.ErrRecordNotFound {
		return nil, err
	}
	return nil, nil // No default set
}

// GetSavedPaymentMethods returns all active saved payment methods for a customer.
func GetSavedPaymentMethods(db *gorm.DB, customerID uint, includeInactive bool) ([]SavedPaymentMethod, error) {
	q := db.Where("customer_id = ?", customerID)
	if !includeInactive {
		q = q.Where("is_active = ?", true)
	}
	q = q.Order("is_default DESC, last_used_at DESC NULLS LAST, created_at DESC")

	var methods []SavedPaymentMethod
	err := q.Find(&methods).Error
	return methods, err
}

// SavePaymentMethod saves a new payment method.
func SavePaymentMethod(db *gorm.DB, pm *SavedPaymentMethod) error {
	// If this is set as default, unset other defaults
	if pm.IsDefault {
		db.Model(&SavedPaymentMethod{}).
			Where("customer_id = ? AND is_default = ?", pm.CustomerID, true).
			Update("is_default", false)
	}
	return db.Create(pm).Error
}

// UpdatePaymentMethod updates a saved payment method.
func UpdatePaymentMethod(db *gorm.DB, paymentMethodID, customerID uint, updates map[string]any) error {
	// If setting as default, unset other defaults
	if isDefault, ok := updates["is_default"].(bool); ok && isDefault {
		db.Model(&SavedPaymentMethod{}).
			Where("customer_id = ? AND is_default = ? AND id != ?", customerID, true, paymentMethodID).
			Update("is_default", false)
	}
	return db.Model(&SavedPaymentMethod{}).
		Where("id = ? AND customer_id = ?", paymentMethodID, customerID).
		Updates(updates).Error
}

// DeletePaymentMethod soft deletes a saved payment method.
func DeletePaymentMethod(db *gorm.DB, paymentMethodID, customerID uint) error {
	return db.Where("id = ? AND customer_id = ?", paymentMethodID, customerID).
		Delete(&SavedPaymentMethod{}).Error
}

// SetDefaultPaymentMethod sets a payment method as default.
func SetDefaultPaymentMethod(db *gorm.DB, paymentMethodID, customerID uint) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// Unset current default
		if err := tx.Model(&SavedPaymentMethod{}).
			Where("customer_id = ? AND is_default = ?", customerID, true).
			Update("is_default", false).Error; err != nil {
			return err
		}

		// Set new default
		return tx.Model(&SavedPaymentMethod{}).
			Where("id = ? AND customer_id = ?", paymentMethodID, customerID).
			Update("is_default", true).Error
	})
}

// RecordPaymentMethodUse updates usage statistics.
func RecordPaymentMethodUse(db *gorm.DB, paymentMethodID uint) error {
	now := time.Now().UTC()
	return db.Model(&SavedPaymentMethod{}).
		Where("id = ?", paymentMethodID).
		Updates(map[string]any{
			"last_used_at": now,
			"use_count":    gorm.Expr("use_count + 1"),
		}).Error
}

// SavedPaymentMethodResponse represents a payment method in API responses (without sensitive data).
type SavedPaymentMethodResponse struct {
	ID             uint   `json:"id"`
	Type           string `json:"type"`
	Brand          string `json:"brand,omitempty"`
	Last4          string `json:"last4,omitempty"`
	ExpiryMonth    int    `json:"expiry_month,omitempty"`
	ExpiryYear     int    `json:"expiry_year,omitempty"`
	CardholderName string `json:"cardholder_name,omitempty"`
	WalletType     string `json:"wallet_type,omitempty"`
	BankName       string `json:"bank_name,omitempty"`
	AccountLast4   string `json:"account_last4,omitempty"`
	BNPLProvider   string `json:"bnpl_provider,omitempty"`
	IsDefault      bool   `json:"is_default"`
	IsActive       bool   `json:"is_active"`
	IsVerified     bool   `json:"is_verified"`
	IsExpired      bool   `json:"is_expired"`
	DisplayName    string `json:"display_name"`
	LastUsedAt     *time.Time `json:"last_used_at,omitempty"`
	UseCount       int    `json:"use_count"`
	CreatedAt      time.Time `json:"created_at"`
}

// ToResponse converts SavedPaymentMethod to SavedPaymentMethodResponse.
func (p *SavedPaymentMethod) ToResponse() SavedPaymentMethodResponse {
	return SavedPaymentMethodResponse{
		ID:              p.ID,
		Type:            string(p.Type),
		Brand:           string(p.Brand),
		Last4:           p.Last4,
		ExpiryMonth:     p.ExpiryMonth,
		ExpiryYear:      p.ExpiryYear,
		CardholderName:  p.CardholderName,
		WalletType:      p.WalletType,
		BankName:        p.BankName,
		AccountLast4:    p.AccountLast4,
		BNPLProvider:    p.BNPLProvider,
		IsDefault:       p.IsDefault,
		IsActive:        p.IsActive,
		IsVerified:      p.IsVerified,
		IsExpired:       p.IsExpired(),
		DisplayName:     p.GetDisplayName(),
		LastUsedAt:      p.LastUsedAt,
		UseCount:        p.UseCount,
		CreatedAt:       p.CreatedAt,
	}
}