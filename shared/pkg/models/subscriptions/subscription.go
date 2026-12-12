package subscriptions

import (
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SubscriptionStatus represents the lifecycle of a business subscription.
type SubscriptionStatus string

const (
	StatusPendingApproval SubscriptionStatus = "PENDING_APPROVAL" // Merchant submitted request, waiting for admin review
	StatusActive          SubscriptionStatus = "ACTIVE"           // Confirmed by admin and currently active
	StatusTrial           SubscriptionStatus = "TRIAL"            // In free trial period
	StatusExpired         SubscriptionStatus = "EXPIRED"          // Past expiry date without renewal
	StatusCancelled       SubscriptionStatus = "CANCELLED"        // Manually cancelled or rejected by admin
	StatusPendingPayment  SubscriptionStatus = "PENDING_PAYMENT"  // Waiting for payment confirmation (legacy / cash)
	StatusPastDue         SubscriptionStatus = "PAST_DUE"         // Grace period after expiry
	StatusRejected        SubscriptionStatus = "REJECTED"         // Admin rejected the request
)

// BusinessSubscription represents a business account's active or historical subscription.
type BusinessSubscription struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	// Business account linkage
	BusinessID uint                   `json:"business_id" form:"business_id" gorm:"index;not null"`
	Business   *users.BusinessAccount `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Geographic scope (copied from business at subscription time)
	CountryID *uint             `json:"country_id,omitempty" form:"country_id" gorm:"index"`
	Country   *location.Country `json:"country,omitempty" gorm:"foreignKey:CountryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Business Type linkage (copied from business/plan at subscription time)
	BusinessTypeID *uint               `json:"business_type_id,omitempty" form:"business_type_id" gorm:"index"`
	BusinessType   *users.BusinessType `json:"business_type,omitempty" gorm:"foreignKey:BusinessTypeID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Subscription plan linkage
	PlanID uint              `json:"plan_id" form:"plan_id" gorm:"index;not null"`
	Plan   *SubscriptionPlan `json:"plan,omitempty" gorm:"foreignKey:PlanID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`

	// Status & Lifecycle
	Status       SubscriptionStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING_APPROVAL';index;not null"`
	StartDate    time.Time          `json:"start_date" form:"start_date" gorm:"index"`
	EndDate      time.Time          `json:"end_date" form:"end_date" gorm:"index"`
	TrialEndDate *time.Time         `json:"trial_end_date,omitempty" form:"trial_end_date"`
	CancelledAt  *time.Time         `json:"cancelled_at,omitempty" form:"cancelled_at"`
	AutoRenew    bool               `json:"auto_renew" form:"auto_renew" gorm:"default:true"`

	// Admin approval trail
	ConfirmedAt        *time.Time `json:"confirmed_at,omitempty" form:"confirmed_at"`
	ConfirmedByAdminID *uint      `json:"confirmed_by_admin_id,omitempty" form:"confirmed_by_admin_id" gorm:"index"`
	RejectionReason    string     `json:"rejection_reason,omitempty" form:"rejection_reason" gorm:"size:500"`

	// Payment info
	PricePaid        float64            `json:"price_paid" form:"price_paid" gorm:"type:decimal(14,2);default:0.00"`
	CurrencyCode     string             `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`
	Currency         *location.Currency `json:"currency,omitempty" gorm:"foreignKey:CurrencyCode;references:Code"`
	PaymentMethod    string             `json:"payment_method,omitempty" form:"payment_method" gorm:"size:64"` // BANK_TRANSFER, CARD, WALLET, ADMIN
	PaymentReference string             `json:"payment_reference,omitempty" form:"payment_reference" gorm:"size:120"`
	Notes            string             `json:"notes,omitempty" form:"notes" gorm:"size:500"`

	// Invoices and payment history
	Invoices []SubscriptionInvoice `json:"invoices,omitempty" gorm:"foreignKey:SubscriptionID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

func (s *BusinessSubscription) BeforeCreate(tx *gorm.DB) error {
	if s.Code == "" {
		s.Code = uuid.New().String()
	}
	return nil
}

// IsCurrentlyActive checks if the subscription grants active access at given time.
func (s *BusinessSubscription) IsCurrentlyActive(now time.Time) bool {
	if s.Status != StatusActive && s.Status != StatusTrial {
		return false
	}
	if s.StartDate.IsZero() || s.EndDate.IsZero() {
		return false
	}
	return !now.Before(s.StartDate) && !now.After(s.EndDate)
}

// DaysRemaining returns how many days are left until expiration.
func (s *BusinessSubscription) DaysRemaining(now time.Time) int {
	if now.After(s.EndDate) {
		return 0
	}
	diff := s.EndDate.Sub(now)
	return int(diff.Hours() / 24)
}
