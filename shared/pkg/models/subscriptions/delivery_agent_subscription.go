package subscriptions

import (
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"
	"math"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// DeliveryAgentPlanType defines the three courier compensation/subscription models.
type DeliveryAgentPlanType string

const (
	// AgentPlanCommission: platform takes a percentage commission from each delivery_agent fee.
	AgentPlanCommission DeliveryAgentPlanType = "COMMISSION"
	// AgentPlanMonthly: courier pays a fixed monthly fee with 0% commission; 100% of delivery_agent fee goes to courier.
	AgentPlanMonthly DeliveryAgentPlanType = "MONTHLY"
	// AgentPlanSalary: courier receives a fixed salary; 100% of every delivery_agent fee goes to the platform.
	AgentPlanSalary DeliveryAgentPlanType = "SALARY"
)

// DeliveryAgentSubscriptionPlan defines a tariff plan for individual delivery_agent agents.
type DeliveryAgentSubscriptionPlan struct {
	gorm.Model

	Code        string `json:"code" form:"code" gorm:"size:64;uniqueIndex;not null"`
	Name        string `json:"name" form:"name" gorm:"size:120;not null"`
	Slug        string `json:"slug" form:"slug" gorm:"size:120;uniqueIndex;not null"`
	Description string `json:"description" form:"description" gorm:"size:500"`

	// Geographic scope
	CountryID *uint             `json:"country_id,omitempty" form:"country_id" gorm:"index"`
	Country   *location.Country `json:"country,omitempty" gorm:"foreignKey:CountryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Business Type linkage - if set, this plan is only available to businesses of this type
	BusinessTypeID *uint               `json:"business_type_id,omitempty" form:"business_type_id" gorm:"index"`
	BusinessType   *users.BusinessType `json:"business_type,omitempty" gorm:"foreignKey:BusinessTypeID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	PlanType DeliveryAgentPlanType `json:"plan_type" form:"plan_type" gorm:"size:32;default:'COMMISSION';index;not null"`

	// Billing cycle (used for MONTHLY and SALARY periods)
	Interval      BillingInterval `json:"interval" form:"interval" gorm:"size:32;default:'MONTHLY';not null"`
	IntervalCount int             `json:"interval_count" form:"interval_count" gorm:"default:1"`
	DurationDays  int             `json:"duration_days" form:"duration_days" gorm:"default:30"`

	// Financial terms
	Price             float64            `json:"price" form:"price" gorm:"type:decimal(14,2);default:0.00"`                          // Monthly subscription fee (for MONTHLY)
	CommissionPercent float64            `json:"commission_percent" form:"commission_percent" gorm:"type:decimal(5,2);default:0.00"` // Platform commission % per delivery_agent (for COMMISSION)
	SalaryAmount      float64            `json:"salary_amount" form:"salary_amount" gorm:"type:decimal(14,2);default:0.00"`          // Fixed salary paid to courier (for SALARY)
	CurrencyCode      string             `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`
	Currency          *location.Currency `json:"currency,omitempty" gorm:"foreignKey:CurrencyCode;references:Code"`

	IsActive  bool `json:"is_active" form:"is_active" gorm:"default:true;index"`
	SortOrder int  `json:"sort_order" form:"sort_order" gorm:"default:0;index"`
}

// DeliveryAgentSubscription links an individual DeliveryAgent to a DeliveryAgentSubscriptionPlan.
type DeliveryAgentSubscription struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	DeliveryAgentID uint                 `json:"delivery_agent_id" form:"delivery_agent_id" gorm:"index;not null"`
	DeliveryAgent   *users.DeliveryAgent `json:"delivery_agent,omitempty" gorm:"foreignKey:DeliveryAgentID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Geographic scope (copied from business at subscription time)
	CountryID *uint             `json:"country_id,omitempty" form:"country_id" gorm:"index"`
	Country   *location.Country `json:"country,omitempty" gorm:"foreignKey:CountryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Business Type linkage (copied from business/plan at subscription time)
	BusinessTypeID *uint               `json:"business_type_id,omitempty" form:"business_type_id" gorm:"index"`
	BusinessType   *users.BusinessType `json:"business_type,omitempty" gorm:"foreignKey:BusinessTypeID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	PlanID uint                           `json:"plan_id" form:"plan_id" gorm:"index;not null"`
	Plan   *DeliveryAgentSubscriptionPlan `json:"plan,omitempty" gorm:"foreignKey:PlanID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`

	PlanType DeliveryAgentPlanType `json:"plan_type" form:"plan_type" gorm:"size:32;default:'COMMISSION';index;not null"`
	Status   SubscriptionStatus    `json:"status" form:"status" gorm:"size:32;default:'ACTIVE';index;not null"`

	StartDate   time.Time  `json:"start_date" form:"start_date" gorm:"index"`
	EndDate     time.Time  `json:"end_date" form:"end_date" gorm:"index"`
	CancelledAt *time.Time `json:"cancelled_at,omitempty" form:"cancelled_at"`
	AutoRenew   bool       `json:"auto_renew" form:"auto_renew" gorm:"default:true"`

	// Snapshotted terms at subscription time
	PricePaid         float64            `json:"price_paid" form:"price_paid" gorm:"type:decimal(14,2);default:0.00"`
	CommissionPercent float64            `json:"commission_percent" form:"commission_percent" gorm:"type:decimal(5,2);default:0.00"`
	SalaryAmount      float64            `json:"salary_amount" form:"salary_amount" gorm:"type:decimal(14,2);default:0.00"`
	CurrencyCode      string             `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`
	Currency          *location.Currency `json:"currency,omitempty" gorm:"foreignKey:CurrencyCode;references:Code"`

	PaymentMethod    string `json:"payment_method,omitempty" form:"payment_method" gorm:"size:64"`
	PaymentReference string `json:"payment_reference,omitempty" form:"payment_reference" gorm:"size:120"`
	Notes            string `json:"notes,omitempty" form:"notes" gorm:"size:500"`

	Invoices []DeliveryAgentSubscriptionInvoice `json:"invoices,omitempty" gorm:"foreignKey:SubscriptionID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

func (s *DeliveryAgentSubscription) BeforeCreate(tx *gorm.DB) error {
	if s.Code == "" {
		s.Code = uuid.New().String()
	}
	return nil
}

// CalculateDeliverySplit splits a delivery_agent fee between the platform and the delivery_agent agent
// according to the subscription's PlanType:
//   - COMMISSION: platform gets CommissionPercent% of deliveryFee, agent gets the remainder.
//   - MONTHLY: platform gets 0, agent gets 100% of deliveryFee.
//   - SALARY: platform gets 100% of deliveryFee, agent gets 0 (paid via SalaryAmount).
func (s *DeliveryAgentSubscription) CalculateDeliverySplit(deliveryFee float64) (platformShare float64, agentShare float64) {
	if deliveryFee <= 0 {
		return 0, 0
	}
	switch s.PlanType {
	case AgentPlanMonthly:
		return 0, deliveryFee
	case AgentPlanSalary:
		return deliveryFee, 0
	default: // AgentPlanCommission
		pct := s.CommissionPercent
		if pct < 0 {
			pct = 0
		} else if pct > 100 {
			pct = 100
		}
		platformShare = math.Round(deliveryFee*pct) / 100.0
		agentShare = math.Round((deliveryFee-platformShare)*100) / 100.0
		return platformShare, agentShare
	}
}

// DeliveryAgentSubscriptionInvoice represents a payment receipt for a courier's monthly subscription.
type DeliveryAgentSubscriptionInvoice struct {
	gorm.Model

	InvoiceNumber string `json:"invoice_number" form:"invoice_number" gorm:"size:64;uniqueIndex;not null"`

	DeliveryAgentID uint                 `json:"delivery_agent_id" form:"delivery_agent_id" gorm:"index;not null"`
	DeliveryAgent   *users.DeliveryAgent `json:"delivery_agent,omitempty" gorm:"foreignKey:DeliveryAgentID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Geographic scope (copied from business at invoice time)
	CountryID *uint             `json:"country_id,omitempty" form:"country_id" gorm:"index"`
	Country   *location.Country `json:"country,omitempty" gorm:"foreignKey:CountryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	SubscriptionID uint                       `json:"subscription_id" form:"subscription_id" gorm:"index;not null"`
	Subscription   *DeliveryAgentSubscription `json:"subscription,omitempty" gorm:"foreignKey:SubscriptionID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	PlanID uint                           `json:"plan_id" form:"plan_id" gorm:"index;not null"`
	Plan   *DeliveryAgentSubscriptionPlan `json:"plan,omitempty" gorm:"foreignKey:PlanID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`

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

func (i *DeliveryAgentSubscriptionInvoice) BeforeCreate(tx *gorm.DB) error {
	if i.InvoiceNumber == "" {
		i.InvoiceNumber = "DA-INV-" + uuid.New().String()[:8]
	}
	return nil
}
