package orders

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// PaymentGatewayType represents the payment gateway provider.
type PaymentGatewayType string

const (
	PaymentGatewayStripe      PaymentGatewayType = "STRIPE"
	PaymentGatewayLocalBank   PaymentGatewayType = "LOCAL_BANK"   // ТМ банки
	PaymentGatewayWallet      PaymentGatewayType = "WALLET"       // Internal wallet
	PaymentGatewayBNPL        PaymentGatewayType = "BNPL"         // Kaspi, Halyk, etc.
	PaymentGatewayCash        PaymentGatewayType = "CASH"         // Cash on delivery
	PaymentGatewayTerminal    PaymentGatewayType = "TERMINAL"     // POS terminal
)

// PaymentIntentStatus represents the status of a payment intent.
type PaymentIntentStatus string

const (
	PaymentIntentStatusCreated      PaymentIntentStatus = "CREATED"
	PaymentIntentStatusRequiresAction PaymentIntentStatus = "REQUIRES_ACTION" // 3DS, redirect
	PaymentIntentStatusProcessing   PaymentIntentStatus = "PROCESSING"
	PaymentIntentStatusSucceeded    PaymentIntentStatus = "SUCCEEDED"
	PaymentIntentStatusFailed       PaymentIntentStatus = "FAILED"
	PaymentIntentStatusCancelled    PaymentIntentStatus = "CANCELLED"
	PaymentIntentStatusRefunded     PaymentIntentStatus = "REFUNDED"
	PaymentIntentStatusPartiallyRefunded PaymentIntentStatus = "PARTIALLY_REFUNDED"
)

// PaymentIntent represents a payment intent for processing payments.
type PaymentIntent struct {
	gorm.Model

	CustomerID    uint                   `json:"customer_id" form:"customer_id" gorm:"index;not null"`
	OrderID       *uint                  `json:"order_id,omitempty" form:"order_id" gorm:"index"`

	Gateway       PaymentGatewayType     `json:"gateway" form:"gateway" gorm:"size:32;not null;index"`
	GatewayIntentID string               `json:"gateway_intent_id,omitempty" form:"gateway_intent_id" gorm:"size:128;uniqueIndex"` // Stripe PaymentIntent ID, etc.

	Amount        float64                `json:"amount" form:"amount" gorm:"type:decimal(14,2);not null"`
	CurrencyCode  string                 `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT'"`

	Status        PaymentIntentStatus    `json:"status" form:"status" gorm:"size:32;default:'CREATED';index"`

	// Payment method
	PaymentMethodType string             `json:"payment_method_type,omitempty" form:"payment_method_type" gorm:"size:32"` // card, wallet, bank_transfer
	SavedPaymentMethodID *uint           `json:"saved_payment_method_id,omitempty" form:"saved_payment_method_id" gorm:"index"`

	// 3DS / Redirect
	ClientSecret  string                 `json:"client_secret,omitempty" form:"client_secret" gorm:"size:256"` // Stripe client_secret
	NextAction    datatypes.JSONType[map[string]any] `json:"next_action,omitempty" gorm:"type:jsonb"`        // Redirect URL, 3DS challenge
	ReturnURL     string                 `json:"return_url,omitempty" form:"return_url" gorm:"size:500"`

	// Metadata
	Description   string                 `json:"description,omitempty" form:"description" gorm:"size:500"`
	Metadata      datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"` // Order items, customer info, etc.

	// Timestamps
	ProcessedAt   *time.Time             `json:"processed_at,omitempty" gorm:"index"`
	FailedAt      *time.Time             `json:"failed_at,omitempty" gorm:"index"`
	FailedReason  string                 `json:"failed_reason,omitempty" form:"failed_reason" gorm:"size:500"`

	// Refunds
	RefundedAmount float64               `json:"refunded_amount" form:"refunded_amount" gorm:"type:decimal(14,2);default:0"`
	Refunds        []PaymentRefund       `json:"-" gorm:"foreignKey:PaymentIntentID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

func (p *PaymentIntent) BeforeCreate(tx *gorm.DB) error {
	if p.CurrencyCode == "" {
		p.CurrencyCode = "TMT"
	}
	return nil
}

// CanCapture checks if the payment can be captured.
func (p *PaymentIntent) CanCapture() bool {
	return p.Status == PaymentIntentStatusSucceeded || p.Status == PaymentIntentStatusRequiresAction
}

// CanRefund checks if the payment can be refunded.
func (p *PaymentIntent) CanRefund() bool {
	return p.Status == PaymentIntentStatusSucceeded && p.RefundedAmount < p.Amount
}

// GetRemainingRefundable returns the amount that can still be refunded.
func (p *PaymentIntent) GetRemainingRefundable() float64 {
	return p.Amount - p.RefundedAmount
}

// PaymentRefund represents a refund for a payment intent.
type PaymentRefund struct {
	gorm.Model

	PaymentIntentID uint                  `json:"payment_intent_id" form:"payment_intent_id" gorm:"index;not null"`
	PaymentIntent   *PaymentIntent        `json:"payment_intent,omitempty" gorm:"foreignKey:PaymentIntentID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	GatewayRefundID string                `json:"gateway_refund_id,omitempty" form:"gateway_refund_id" gorm:"size:128;uniqueIndex"` // Stripe Refund ID

	Amount          float64               `json:"amount" form:"amount" gorm:"type:decimal(14,2);not null"`
	CurrencyCode    string                `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT'"`

	Reason          string                `json:"reason,omitempty" form:"reason" gorm:"size:128"` // duplicate, fraudulent, customer_request
	Status          string                `json:"status" form:"status" gorm:"size:32;default:'PENDING';index"` // PENDING, SUCCEEDED, FAILED, CANCELLED

	ProcessedAt     *time.Time            `json:"processed_at,omitempty" gorm:"index"`
	FailedReason    string                `json:"failed_reason,omitempty" form:"failed_reason" gorm:"size:500"`

	Metadata        datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

// PaymentGatewayConfig holds configuration for a payment gateway.
type PaymentGatewayConfig struct {
	Type            PaymentGatewayType `json:"type"`
	Name            string             `json:"name"`
	IsActive        bool               `json:"is_active"`
	SupportedMethods []string          `json:"supported_methods"` // card, wallet, bank_transfer, bnpl
	SupportedCurrencies []string       `json:"supported_currencies"`
	MinAmount       float64            `json:"min_amount"`
	MaxAmount       float64            `json:"max_amount"`
	FeePercent      float64            `json:"fee_percent"`       // Gateway fee %
	FeeFixed        float64            `json:"fee_fixed"`         // Gateway fixed fee
	Config          map[string]any     `json:"config"`            // API keys, endpoints, etc.
}

// DefaultGatewayConfigs returns default gateway configurations.
func DefaultGatewayConfigs() map[PaymentGatewayType]PaymentGatewayConfig {
	return map[PaymentGatewayType]PaymentGatewayConfig{
		PaymentGatewayStripe: {
			Type:              PaymentGatewayStripe,
			Name:              "Stripe",
			IsActive:          true,
			SupportedMethods:  []string{"card", "wallet", "bank_transfer"},
			SupportedCurrencies: []string{"TMT", "USD", "EUR", "RUB"},
			MinAmount:         1.00,
			MaxAmount:         1000000.00,
			FeePercent:        2.9,
			FeeFixed:          0.30,
			Config:            map[string]any{},
		},
		PaymentGatewayLocalBank: {
			Type:              PaymentGatewayLocalBank,
			Name:              "Local Banks (TMT)",
			IsActive:          true,
			SupportedMethods:  []string{"card", "bank_transfer", "qr"},
			SupportedCurrencies: []string{"TMT"},
			MinAmount:         1.00,
			MaxAmount:         500000.00,
			FeePercent:        1.5,
			FeeFixed:          0.50,
			Config:            map[string]any{},
		},
		PaymentGatewayWallet: {
			Type:              PaymentGatewayWallet,
			Name:              "Internal Wallet",
			IsActive:          true,
			SupportedMethods:  []string{"wallet"},
			SupportedCurrencies: []string{"TMT"},
			MinAmount:         0.01,
			MaxAmount:         1000000.00,
			FeePercent:        0,
			FeeFixed:          0,
			Config:            map[string]any{},
		},
		PaymentGatewayBNPL: {
			Type:              PaymentGatewayBNPL,
			Name:              "BNPL (Kaspi, Halyk)",
			IsActive:          true,
			SupportedMethods:  []string{"bnpl"},
			SupportedCurrencies: []string{"TMT"},
			MinAmount:         50.00,
			MaxAmount:         500000.00,
			FeePercent:        3.5,
			FeeFixed:          0,
			Config:            map[string]any{},
		},
		PaymentGatewayCash: {
			Type:              PaymentGatewayCash,
			Name:              "Cash on Delivery",
			IsActive:          true,
			SupportedMethods:  []string{"cash"},
			SupportedCurrencies: []string{"TMT"},
			MinAmount:         0,
			MaxAmount:         1000000.00,
			FeePercent:        0,
			FeeFixed:          0,
			Config:            map[string]any{},
		},
		PaymentGatewayTerminal: {
			Type:              PaymentGatewayTerminal,
			Name:              "POS Terminal",
			IsActive:          true,
			SupportedMethods:  []string{"card"},
			SupportedCurrencies: []string{"TMT"},
			MinAmount:         1.00,
			MaxAmount:         1000000.00,
			FeePercent:        2.0,
			FeeFixed:          0,
			Config:            map[string]any{},
		},
	}
}

// PaymentGatewayInterface defines the interface for payment gateway implementations.
type PaymentGatewayInterface interface {
	// CreateIntent creates a payment intent on the gateway.
	CreateIntent(ctx Context, req CreateIntentRequest) (*CreateIntentResponse, error)

	// ConfirmIntent confirms a payment intent (after 3DS, etc.).
	ConfirmIntent(ctx Context, intentID string, req ConfirmIntentRequest) (*ConfirmIntentResponse, error)

	// CaptureIntent captures a previously authorized payment.
	CaptureIntent(ctx Context, intentID string, amount float64) (*CaptureIntentResponse, error)

	// CancelIntent cancels a payment intent.
	CancelIntent(ctx Context, intentID string) error

	// RefundPayment refunds a captured payment.
	RefundPayment(ctx Context, intentID string, amount float64, reason string) (*RefundResponse, error)

	// GetIntentStatus retrieves the current status of a payment intent.
	GetIntentStatus(ctx Context, intentID string) (*IntentStatusResponse, error)

	// VerifyWebhook verifies and parses a webhook from the gateway.
	VerifyWebhook(payload []byte, signature string) (WebhookEvent, error)

	// GetSupportedMethods returns supported payment methods.
	GetSupportedMethods() []string

	// GetSupportedCurrencies returns supported currencies.
	GetSupportedCurrencies() []string
}

// Request/Response types for gateway operations

type Context interface{}

type CreateIntentRequest struct {
	Amount           float64
	CurrencyCode     string
	CustomerID       uint
	OrderID          *uint
	PaymentMethodID  *uint
	PaymentMethodType string
	ReturnURL        string
	Description      string
	Metadata         map[string]any
}

type CreateIntentResponse struct {
	IntentID      string
	ClientSecret  string
	NextAction    map[string]any
	Status        PaymentIntentStatus
	GatewayResponse map[string]any
}

type ConfirmIntentRequest struct {
	PaymentMethodID string
	ThreeDSResult   string
}

type ConfirmIntentResponse struct {
	Status       PaymentIntentStatus
	NextAction   map[string]any
	GatewayResponse map[string]any
}

type CaptureIntentResponse struct {
	Status       PaymentIntentStatus
	GatewayResponse map[string]any
}

type RefundResponse struct {
	RefundID     string
	Status       string
	GatewayResponse map[string]any
}

type IntentStatusResponse struct {
	Status       PaymentIntentStatus
	Amount       float64
	RefundedAmount float64
	GatewayResponse map[string]any
}

type WebhookEvent struct {
	Type      string
	IntentID  string
	Status    PaymentIntentStatus
	Amount    float64
	Currency  string
	Metadata  map[string]any
	Raw       map[string]any
}

// GatewayFactory creates gateway instances.
type GatewayFactory struct {
	gateways map[PaymentGatewayType]PaymentGatewayInterface
	configs  map[PaymentGatewayType]PaymentGatewayConfig
}

func NewGatewayFactory(configs map[PaymentGatewayType]PaymentGatewayConfig) *GatewayFactory {
	return &GatewayFactory{
		gateways: make(map[PaymentGatewayType]PaymentGatewayInterface),
		configs:  configs,
	}
}

func (f *GatewayFactory) Register(gateway PaymentGatewayType, impl PaymentGatewayInterface) {
	f.gateways[gateway] = impl
}

func (f *GatewayFactory) Get(gateway PaymentGatewayType) (PaymentGatewayInterface, bool) {
	impl, ok := f.gateways[gateway]
	return impl, ok
}

func (f *GatewayFactory) GetConfig(gateway PaymentGatewayType) (PaymentGatewayConfig, bool) {
	cfg, ok := f.configs[gateway]
	return cfg, ok
}

func (f *GatewayFactory) GetActiveGateways() []PaymentGatewayConfig {
	var result []PaymentGatewayConfig
	for _, cfg := range f.configs {
		if cfg.IsActive {
			result = append(result, cfg)
		}
	}
	return result
}