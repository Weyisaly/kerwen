package orders

import (
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// OrderType represents how the order is fulfilled.
type OrderType string

const (
	OrderTypeDelivery OrderType = "DELIVERY" // Eltip bermek
	OrderTypePickup   OrderType = "PICKUP"   // Özüň baryp almak (Takeaway)
	OrderTypeDineIn   OrderType = "DINE_IN"  // Naharhana içinde oturmak (Table service)
	OrderTypeInStore  OrderType = "IN_STORE" // Dükanda kassadan söwda (POS)
)

// OrderStatus represents the current state in order lifecycle.
type OrderStatus string

const (
	StatusPending        OrderStatus = "PENDING"          // Täze sargyt, garaşylýar
	StatusConfirmed      OrderStatus = "CONFIRMED"        // Tassyklandy
	StatusPreparing      OrderStatus = "PREPARING"        // Taýýarlanýar / Ýygnalýar / Aşhanada
	StatusReadyForPickup OrderStatus = "READY_FOR_PICKUP" // Taýýar boldy
	StatusOutForDelivery OrderStatus = "OUT_FOR_DELIVERY" // Kuryer ýolda
	StatusDelivered      OrderStatus = "DELIVERED"        // Gowşuryldy
	StatusCompleted      OrderStatus = "COMPLETED"        // Tamamlandy
	StatusCancelled      OrderStatus = "CANCELLED"        // Ýatyryldy
	StatusRefunded       OrderStatus = "REFUNDED"         // Yzyna gaýtaryldy
)

// PaymentStatus represents the payment processing state.
type PaymentStatus string

const (
	PaymentPending  PaymentStatus = "PENDING"
	PaymentPaid     PaymentStatus = "PAID"
	PaymentPartial  PaymentStatus = "PARTIAL"
	PaymentRefunded PaymentStatus = "REFUNDED"
	PaymentFailed   PaymentStatus = "FAILED"
)

// Order is the primary order entity accommodating e-commerce, restaurant, and in-store retail.
// Directly linked to BusinessAccount, BusinessBranch, BusinessEmployee, and Customer/User.
type Order struct {
	gorm.Model

	Code        string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`
	OrderNumber string `json:"order_number" form:"order_number" gorm:"size:32;uniqueIndex;not null"` // Human readable e.g. "ORD-2026-0089"

	// 1. Business linkage (Required: which business owns this order)
	BusinessID uint                   `json:"business_id" form:"business_id" gorm:"index;not null"`
	Business   *users.BusinessAccount `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// 2. Branch linkage (Optional: which specific physical branch/store fulfills the order)
	BranchID *uint                 `json:"branch_id,omitempty" form:"branch_id" gorm:"index"`
	Branch   *users.BusinessBranch `json:"branch,omitempty" gorm:"foreignKey:BranchID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// 3. Employee linkage (Optional: staff member, cashier, waiter, or operator who took/processed the order)
	EmployeeID *uint                   `json:"employee_id,omitempty" form:"employee_id" gorm:"index"`
	Employee   *users.BusinessEmployee `json:"employee,omitempty" gorm:"foreignKey:EmployeeID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// 4. Customer linkage (Optional: registered user ID if authenticated)
	CustomerID *uint           `json:"customer_id,omitempty" form:"customer_id" gorm:"index"`
	Customer   *users.Customer `json:"customer,omitempty" gorm:"foreignKey:CustomerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Customer contact info (works for both registered and guest/phone orders)
	CustomerName  string `json:"customer_name" form:"customer_name" gorm:"size:120;not null"`
	CustomerPhone string `json:"customer_phone" form:"customer_phone" gorm:"size:32;not null;index"`

	// Order Type & Status
	OrderType OrderType   `json:"order_type" form:"order_type" gorm:"size:32;default:'DELIVERY';index;not null"` // DELIVERY, PICKUP, DINE_IN, IN_STORE
	Status    OrderStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING';index;not null"`

	// Restaurant / Dine-In specific details
	TableNumber        string     `json:"table_number,omitempty" form:"table_number" gorm:"size:32"` // For Dine-In orders
	GuestCount         int        `json:"guest_count,omitempty" form:"guest_count" gorm:"default:1"`
	DiningTableID      *uint      `json:"dining_table_id,omitempty" gorm:"index"`
	IsHeld             bool       `json:"is_held" gorm:"default:false;index"`
	HeldAt             *time.Time `json:"held_at,omitempty"`
	IsRush             bool       `json:"is_rush" gorm:"default:false;index"`
	KitchenFiredAt     *time.Time `json:"kitchen_fired_at,omitempty"`
	GuestBillPrintedAt *time.Time `json:"guest_bill_printed_at,omitempty"`
	CourierProofPhoto  string     `json:"courier_proof_photo,omitempty" gorm:"size:500"`

	DeliveryAgentID *uint                `json:"delivery_agent_id,omitempty" form:"delivery_agent_id" gorm:"index"`
	DeliveryAgent   *users.DeliveryAgent `json:"delivery_agent,omitempty" gorm:"foreignKey:DeliveryAgentID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	LogisticsBusinessID *uint                  `json:"logistics_business_id,omitempty" form:"logistics_business_id" gorm:"index"`
	LogisticsBusiness   *users.BusinessAccount `json:"logistics_business,omitempty" gorm:"foreignKey:LogisticsBusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Delivery Address linkage (User saved address)
	DeliveryAddressID *uint              `json:"delivery_address_id,omitempty" form:"delivery_address_id" gorm:"index"`
	DeliveryAddress   *users.UserAddress `json:"delivery_address,omitempty" gorm:"foreignKey:DeliveryAddressID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Delivery Address details & GPS Coordinates (snapshotted for order history permanence)
	CountryID            *uint             `json:"country_id,omitempty" form:"country_id" gorm:"index"`
	Country              *location.Country `json:"country,omitempty" gorm:"foreignKey:CountryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	CityID               *uint             `json:"city_id,omitempty" form:"city_id" gorm:"index"`
	City                 *location.City    `json:"city,omitempty" gorm:"foreignKey:CityID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	Address              string            `json:"address,omitempty" form:"address" gorm:"size:500"`
	Building             string            `json:"building,omitempty" form:"building" gorm:"size:32"`
	Apartment            string            `json:"apartment,omitempty" form:"apartment" gorm:"size:32"`
	Floor                string            `json:"floor,omitempty" form:"floor" gorm:"size:16"`
	Entrance             string            `json:"entrance,omitempty" form:"entrance" gorm:"size:16"`
	DoorPhone            string            `json:"door_phone,omitempty" form:"door_phone" gorm:"size:32"`
	DeliveryInstructions string            `json:"delivery_instructions,omitempty" form:"delivery_instructions" gorm:"size:500"`
	Latitude             float64           `json:"latitude,omitempty" form:"latitude"`
	Longitude            float64           `json:"longitude,omitempty" form:"longitude"`

	// Financials & Pricing breakdown
	SubtotalAmount     float64            `json:"subtotal_amount" form:"subtotal_amount" gorm:"type:decimal(14,2);not null;default:0.00"`
	DiscountAmount     float64            `json:"discount_amount" form:"discount_amount" gorm:"type:decimal(14,2);default:0.00"`
	DeliveryFee        float64            `json:"delivery_fee" form:"delivery_fee" gorm:"type:decimal(14,2);default:0.00"`
	IsDoorstepDelivery bool               `json:"is_doorstep_delivery" form:"is_doorstep_delivery" gorm:"default:false;index"` // Gapysyna çenli eltip bermek
	DoorstepFee        float64            `json:"doorstep_fee" form:"doorstep_fee" gorm:"type:decimal(14,2);default:0.00"`     // Gapysyna eltip bermek goşmaça tölegi
	TotalAmount        float64            `json:"total_amount" form:"total_amount" gorm:"type:decimal(14,2);not null;default:0.00"`
	CurrencyCode       string             `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`
	Currency           *location.Currency `json:"currency,omitempty" gorm:"foreignKey:CurrencyCode;references:Code"`
	ExchangeRate       *float64           `json:"exchange_rate,omitempty" form:"exchange_rate" gorm:"type:decimal(18,6)"`
	RateAsOf           *time.Time         `json:"rate_as_of,omitempty" form:"rate_as_of"`
	SnapshotSource     string             `json:"snapshot_source,omitempty" form:"snapshot_source" gorm:"size:16;default:'quote'"`

	// Payment Info
	PaymentStatus         PaymentStatus `json:"payment_status" form:"payment_status" gorm:"size:32;default:'PENDING';index;not null"`
	PaymentMethod         string        `json:"payment_method" form:"payment_method" gorm:"size:64;default:'CASH_ON_DELIVERY'"` // CASH, POS_TERMINAL, CARD_ONLINE, WALLET
	IsPaid                bool          `json:"is_paid" form:"is_paid" gorm:"default:false;index"`
	PaidAt                *time.Time    `json:"paid_at,omitempty" form:"paid_at"`
	AgentPaidCashAtPickup bool          `json:"agent_paid_cash_at_pickup" form:"agent_paid_cash_at_pickup" gorm:"default:true"` // Kuryer dükandan harydy nagt alyp gaýdýar (algy-bergi ýok)
	AgentPaidAt           *time.Time    `json:"agent_paid_at,omitempty" form:"agent_paid_at"`
	SettlementMethod      string        `json:"settlement_method" form:"settlement_method" gorm:"size:32;default:'DIRECT_CASH'"` // DIRECT_CASH, WALLET, CREDIT

	// Timestamps & Lifecycle Milestones
	EstimatedReadyTime        *time.Time `json:"estimated_ready_time,omitempty" form:"estimated_ready_time"`
	EstimatedDeliveryTimeFrom *time.Time `json:"estimated_delivery_time_from,omitempty" form:"estimated_delivery_time_from"`
	EstimatedDeliveryTimeTo   *time.Time `json:"estimated_delivery_time_to,omitempty" form:"estimated_delivery_time_to"`
	PreparedAt                *time.Time `json:"prepared_at,omitempty" form:"prepared_at"`
	CompletedAt               *time.Time `json:"completed_at,omitempty" form:"completed_at"`
	CancelledAt               *time.Time `json:"cancelled_at,omitempty" form:"cancelled_at"`
	StockRestoredAt           *time.Time `json:"stock_restored_at,omitempty" form:"stock_restored_at" gorm:"index"`
	CancelReason              string     `json:"cancel_reason,omitempty" form:"cancel_reason" gorm:"size:500"`

	// Notes
	CustomerNotes string `json:"customer_notes,omitempty" form:"customer_notes" gorm:"size:500"`
	InternalNotes string `json:"internal_notes,omitempty" form:"internal_notes" gorm:"size:500"` // Staff/cashier internal instructions

	// Nested Relations
	Items         []OrderItem          `json:"items,omitempty" gorm:"foreignKey:OrderID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	StatusHistory []OrderStatusHistory `json:"status_history,omitempty" gorm:"foreignKey:OrderID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

func (o *Order) BeforeCreate(tx *gorm.DB) error {
	if o.Code == "" {
		o.Code = uuid.New().String()
	}
	if o.OrderNumber == "" {
		o.OrderNumber = "ORD-" + time.Now().Format("060102") + "-" + uuid.New().String()[:5]
	}
	return nil
}

// EffectiveExchangeRate returns the snapshotted exchange rate when present and positive,
// or 1 for legacy orders whose snapshot is NULL.
func (o *Order) EffectiveExchangeRate() float64 {
	if o.ExchangeRate != nil && *o.ExchangeRate > 0 {
		return *o.ExchangeRate
	}
	return 1
}

// DisplayTotal returns the stored order total without re-converting against live FX rates.
func (o *Order) DisplayTotal() float64 {
	return o.TotalAmount
}

// RefundableAmount returns the stored order total for refunds (tolerating NULL snapshots).
func (o *Order) RefundableAmount() float64 {
	return o.TotalAmount
}
