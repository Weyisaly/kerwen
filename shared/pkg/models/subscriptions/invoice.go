package subscriptions

import (
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// InvoiceStatus represents the billing payment status.
type InvoiceStatus string

const (
	InvoicePaid     InvoiceStatus = "PAID"
	InvoicePending  InvoiceStatus = "PENDING"
	InvoiceFailed   InvoiceStatus = "FAILED"
	InvoiceRefunded InvoiceStatus = "REFUNDED"
	InvoiceVoid     InvoiceStatus = "VOID"
)

// SubscriptionInvoice represents a billing invoice / payment receipt for a business subscription.
type SubscriptionInvoice struct {
	gorm.Model

	InvoiceNumber string `json:"invoice_number" form:"invoice_number" gorm:"size:64;uniqueIndex;not null"`

	BusinessID uint                   `json:"business_id" form:"business_id" gorm:"index;not null"`
	Business   *users.BusinessAccount `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Geographic scope (copied from business at invoice time)
	CountryID *uint             `json:"country_id,omitempty" form:"country_id" gorm:"index"`
	Country   *location.Country `json:"country,omitempty" gorm:"foreignKey:CountryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	SubscriptionID uint                  `json:"subscription_id" form:"subscription_id" gorm:"index;not null"`
	Subscription   *BusinessSubscription `json:"subscription,omitempty" gorm:"foreignKey:SubscriptionID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	PlanID uint              `json:"plan_id" form:"plan_id" gorm:"index;not null"`
	Plan   *SubscriptionPlan `json:"plan,omitempty" gorm:"foreignKey:PlanID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`

	Amount       float64            `json:"amount" form:"amount" gorm:"type:decimal(14,2);not null"`
	CurrencyCode string             `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`
	Currency     *location.Currency `json:"currency,omitempty" gorm:"foreignKey:CurrencyCode;references:Code"`

	Status        InvoiceStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING';index;not null"`
	PaymentMethod string        `json:"payment_method,omitempty" form:"payment_method" gorm:"size:64"`
	TransactionID string        `json:"transaction_id,omitempty" form:"transaction_id" gorm:"size:120"`
	PaidAt        *time.Time    `json:"paid_at,omitempty" form:"paid_at"`
	DueDate       time.Time     `json:"due_date" form:"due_date"`

	BillingPeriodStart time.Time `json:"billing_period_start" form:"billing_period_start"`
	BillingPeriodEnd   time.Time `json:"billing_period_end" form:"billing_period_end"`

	Notes string `json:"notes,omitempty" form:"notes" gorm:"size:500"`
}

func (i *SubscriptionInvoice) BeforeCreate(tx *gorm.DB) error {
	if i.InvoiceNumber == "" {
		i.InvoiceNumber = "INV-" + uuid.New().String()[:8]
	}
	return nil
}
