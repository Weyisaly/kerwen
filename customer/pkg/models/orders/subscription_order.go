package orders

import (
	"time"

	"caravan/pkg/models/products"
	"caravan/pkg/utils"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// SubscriptionOrderStatus represents the status of a subscription order.
type SubscriptionOrderStatus string

const (
	SubscriptionOrderStatusActive      SubscriptionOrderStatus = "ACTIVE"
	SubscriptionOrderStatusPaused      SubscriptionOrderStatus = "PAUSED"
	SubscriptionOrderStatusCancelled   SubscriptionOrderStatus = "CANCELLED"
	SubscriptionOrderStatusExpired     SubscriptionOrderStatus = "EXPIRED"
	SubscriptionOrderStatusFailed      SubscriptionOrderStatus = "FAILED" // Payment failed
	SubscriptionOrderStatusPending     SubscriptionOrderStatus = "PENDING" // Awaiting first order
)

// SubscriptionFrequency represents how often the subscription recurs.
type SubscriptionFrequency string

const (
	SubscriptionFrequencyDaily     SubscriptionFrequency = "DAILY"
	SubscriptionFrequencyWeekly    SubscriptionFrequency = "WEEKLY"
	SubscriptionFrequencyBiweekly  SubscriptionFrequency = "BIWEEKLY"
	SubscriptionFrequencyMonthly   SubscriptionFrequency = "MONTHLY"
	SubscriptionFrequencyQuarterly SubscriptionFrequency = "QUARTERLY"
	SubscriptionFrequencyCustom    SubscriptionFrequency = "CUSTOM" // Custom cron expression
)

// SubscriptionOrder represents a recurring subscription order.
type SubscriptionOrder struct {
	gorm.Model

	CustomerID uint `json:"customer_id" form:"customer_id" gorm:"index;not null"`

	// Subscription details
	Frequency       SubscriptionFrequency `json:"frequency" form:"frequency" gorm:"size:32;not null"`
	CustomCron      string                `json:"custom_cron,omitempty" form:"custom_cron" gorm:"size:128"` // For CUSTOM frequency
	DayOfWeek       int                   `json:"day_of_week,omitempty" form:"day_of_week"`                // 0=Sunday, 1=Monday... (for WEEKLY)
	DayOfMonth      int                   `json:"day_of_month,omitempty" form:"day_of_month"`              // 1-31 (for MONTHLY)
	TimeOfDay       string                `json:"time_of_day,omitempty" form:"time_of_day" gorm:"size:8"`  // HH:MM format

	// Order template (used to generate each order)
	TemplateOrderID *uint `json:"template_order_id,omitempty" form:"template_order_id" gorm:"index"`

	// Items (snapshot of what to order each time)
	Items []SubscriptionOrderItem `json:"items,omitempty" gorm:"foreignKey:SubscriptionOrderID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Delivery preferences
	DeliveryType     OrderType `json:"delivery_type" form:"delivery_type" gorm:"size:32;default:'DELIVERY'"`
	DeliveryAddressID *uint    `json:"delivery_address_id,omitempty" form:"delivery_address_id" gorm:"index"`
	DeliveryInstructions string `json:"delivery_instructions,omitempty" form:"delivery_instructions" gorm:"size:500"`

	// Payment
	PaymentMethodID *uint `json:"payment_method_id,omitempty" form:"payment_method_id" gorm:"index"`
	UseWallet       bool  `json:"use_wallet" form:"use_wallet" gorm:"default:false"`

	// Status & scheduling
	Status          SubscriptionOrderStatus `json:"status" form:"status" gorm:"size:32;default:'ACTIVE';index"`
	NextOrderAt     *time.Time              `json:"next_order_at,omitempty" form:"next_order_at" gorm:"index"`
	LastOrderAt     *time.Time              `json:"last_order_at,omitempty" form:"last_order_at" gorm:"index"`
	EndAt           *time.Time              `json:"end_at,omitempty" form:"end_at" gorm:"index"` // Optional end date
	MaxOrders       int                     `json:"max_orders,omitempty" form:"max_orders"`      // Optional max orders
	OrdersCount     int                     `json:"orders_count" gorm:"default:0"`

	// Skip management
	SkipCount       int `json:"skip_count" gorm:"default:0"` // Number of skipped orders
	MaxSkipsAllowed int `json:"max_skips_allowed" gorm:"default:3"`

	// Notifications
	NotifyBeforeHours int `json:"notify_before_hours" gorm:"default:24"` // Hours before order to notify

	// Discounts
	DiscountPercent float64 `json:"discount_percent" form:"discount_percent" gorm:"type:decimal(5,2);default:0"` // Subscription discount
	PromoCode       string  `json:"promo_code,omitempty" form:"promo_code" gorm:"size:32"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

func (s *SubscriptionOrder) BeforeCreate(tx *gorm.DB) error {
	if s.Status == "" {
		s.Status = SubscriptionOrderStatusActive
	}
	if s.NextOrderAt == nil {
		s.NextOrderAt = utils.PtrTime(s.calculateNextOrderTime(time.Now().UTC()))
	}
	return nil
}

// SubscriptionOrderItem represents an item in a subscription order.
type SubscriptionOrderItem struct {
	gorm.Model

	SubscriptionOrderID uint `json:"subscription_order_id" form:"subscription_order_id" gorm:"index;not null"`

	ProductID  uint  `json:"product_id" form:"product_id" gorm:"index;not null"`
	VariantID  *uint `json:"variant_id,omitempty" form:"variant_id" gorm:"index"`
	Quantity   float64 `json:"quantity" form:"quantity" gorm:"type:decimal(12,2);not null"`

	// Price snapshot at subscription creation
	UnitPriceSnapshot    float64 `json:"unit_price_snapshot,omitempty" gorm:"type:decimal(14,2)"`
	CurrencyCodeSnapshot string  `json:"currency_code_snapshot,omitempty" gorm:"size:3"`

	// Options
	IsWholesale bool `json:"is_wholesale" form:"is_wholesale" gorm:"default:false"`
	IsCredit    bool `json:"is_credit" form:"is_credit" gorm:"default:false"`

	// Customizations
	Notes    string                     `json:"notes,omitempty" form:"notes" gorm:"size:500"`
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relationships (populated via Preload)
	Product *products.Product      `json:"product,omitempty" gorm:"foreignKey:ProductID;references:ID"`
	Variant *products.ProductVariant `json:"variant,omitempty" gorm:"foreignKey:VariantID;references:ID"`
}

// calculateNextOrderTime calculates the next order time based on frequency.
func (s *SubscriptionOrder) calculateNextOrderTime(from time.Time) time.Time {
	next := from

	switch s.Frequency {
	case SubscriptionFrequencyDaily:
		next = next.AddDate(0, 0, 1)
	case SubscriptionFrequencyWeekly:
		// Find next occurrence of DayOfWeek
		daysUntil := (s.DayOfWeek - int(next.Weekday()) + 7) % 7
		if daysUntil == 0 {
			daysUntil = 7 // Next week
		}
		next = next.AddDate(0, 0, daysUntil)
	case SubscriptionFrequencyBiweekly:
		daysUntil := (s.DayOfWeek - int(next.Weekday()) + 7) % 7
		if daysUntil == 0 {
			daysUntil = 14
		} else {
			daysUntil += 7
		}
		next = next.AddDate(0, 0, daysUntil)
	case SubscriptionFrequencyMonthly:
		// Next month, same day
		next = time.Date(next.Year(), next.Month()+1, s.DayOfMonth, 0, 0, 0, 0, next.Location())
	case SubscriptionFrequencyQuarterly:
		next = time.Date(next.Year(), next.Month()+3, s.DayOfMonth, 0, 0, 0, 0, next.Location())
	case SubscriptionFrequencyCustom:
		// TODO: Parse cron expression
		next = next.AddDate(0, 0, 1)
	default:
		next = next.AddDate(0, 0, 1)
	}

	// Apply time of day
	if s.TimeOfDay != "" {
		if h, m, err := parseTimeOfDay(s.TimeOfDay); err == nil {
			next = time.Date(next.Year(), next.Month(), next.Day(), h, m, 0, 0, next.Location())
		}
	}

	return next
}

func parseTimeOfDay(s string) (int, int, error) {
	// Parse HH:MM format
	if len(s) != 5 || s[2] != ':' {
		return 0, 0, gorm.ErrInvalidData
	}
	h := int(s[0]-'0')*10 + int(s[1]-'0')
	m := int(s[3]-'0')*10 + int(s[4]-'0')
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, gorm.ErrInvalidData
	}
	return h, m, nil
}

// CanGenerateOrder checks if it's time to generate the next order.
func (s *SubscriptionOrder) CanGenerateOrder(now time.Time) bool {
	if s.Status != SubscriptionOrderStatusActive {
		return false
	}
	if s.EndAt != nil && now.After(*s.EndAt) {
		return false
	}
	if s.MaxOrders > 0 && s.OrdersCount >= s.MaxOrders {
		return false
	}
	if s.NextOrderAt == nil {
		return false
	}
	return !now.Before(*s.NextOrderAt)
}

// GenerateOrder creates the next order from the subscription template.
func (s *SubscriptionOrder) GenerateOrder(db *gorm.DB, now time.Time) (*Order, error) {
	if !s.CanGenerateOrder(now) {
		return nil, gorm.ErrInvalidData
	}

	// Build order from subscription items
	order := &Order{
		CustomerID:           &s.CustomerID,
		OrderType:            s.DeliveryType,
		Status:               StatusPending,
		DeliveryAddressID:    s.DeliveryAddressID,
		DeliveryInstructions: s.DeliveryInstructions,
		PaymentMethod:        "SUBSCRIPTION",
		IsDoorstepDelivery:   false,
		Items:                []OrderItem{},
	}

	// Copy items from subscription
	for _, item := range s.Items {
		order.Items = append(order.Items, OrderItem{
			ProductID:        &item.ProductID,
			VariantID:        item.VariantID,
			Quantity:         item.Quantity,
			UnitPrice:        item.UnitPriceSnapshot,
			CurrencyCode:     &item.CurrencyCodeSnapshot,
		})
	}

	// Apply subscription discount
	if s.DiscountPercent > 0 {
		order.DiscountAmount = order.SubtotalAmount * s.DiscountPercent / 100
		order.TotalAmount = order.SubtotalAmount - order.DiscountAmount
	}

	// Save order
	if err := db.Create(order).Error; err != nil {
		return nil, err
	}

	// Update subscription
	s.OrdersCount++
	s.LastOrderAt = &now
	s.NextOrderAt = utils.PtrTime(s.calculateNextOrderTime(now))
	s.SkipCount = 0 // Reset skip count on successful order
	db.Save(s)

	return order, nil
}

// SkipNextOrder skips the next scheduled order.
func (s *SubscriptionOrder) SkipNextOrder(db *gorm.DB) error {
	if s.SkipCount >= s.MaxSkipsAllowed {
		return gorm.ErrInvalidData // Max skips reached
	}

	s.SkipCount++
	s.NextOrderAt = utils.PtrTime(s.calculateNextOrderTime(*s.NextOrderAt))
	return db.Save(s).Error
}

// Pause pauses the subscription.
func (s *SubscriptionOrder) Pause(db *gorm.DB) error {
	s.Status = SubscriptionOrderStatusPaused
	return db.Save(s).Error
}

// Resume resumes a paused subscription.
func (s *SubscriptionOrder) Resume(db *gorm.DB) error {
	if s.Status != SubscriptionOrderStatusPaused {
		return gorm.ErrInvalidData
	}
	s.Status = SubscriptionOrderStatusActive
	// Recalculate next order time from now
	now := time.Now().UTC()
	s.NextOrderAt = utils.PtrTime(s.calculateNextOrderTime(now))
	return db.Save(s).Error
}

// Cancel cancels the subscription.
func (s *SubscriptionOrder) Cancel(db *gorm.DB) error {
	s.Status = SubscriptionOrderStatusCancelled
	return db.Save(s).Error
}

// GetSubscriptionOrders returns subscription orders for a customer.
func GetSubscriptionOrders(db *gorm.DB, customerID uint, status *SubscriptionOrderStatus, page, limit int) ([]SubscriptionOrder, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	q := db.Where("customer_id = ?", customerID).
		Preload("Items.Product").
		Preload("Items.Variant").
		Preload("DeliveryAddress").
		Preload("PaymentMethod").
		Order("created_at DESC")

	if status != nil {
		q = q.Where("status = ?", *status)
	}

	var total int64
	q.Model(&SubscriptionOrder{}).Count(&total)

	var orders []SubscriptionOrder
	q.Limit(limit).Offset(offset).Find(&orders)

	return orders, total, nil
}

// GetDueSubscriptionOrders returns subscriptions that need order generation (for cron).
func GetDueSubscriptionOrders(db *gorm.DB, now time.Time, limit int) ([]SubscriptionOrder, error) {
	var orders []SubscriptionOrder
	err := db.Where("status = ? AND next_order_at IS NOT NULL AND next_order_at <= ?", SubscriptionOrderStatusActive, now).
		Preload("Items.Product").
		Preload("Items.Variant").
		Preload("DeliveryAddress").
		Preload("PaymentMethod").
		Limit(limit).
		Find(&orders).Error
	return orders, err
}

// ProcessDueSubscriptions processes all due subscription orders (cron job).
func ProcessDueSubscriptions(db *gorm.DB, now time.Time) (int, int, error) {
	orders, err := GetDueSubscriptionOrders(db, now, 100)
	if err != nil {
		return 0, 0, err
	}

	success := 0
	failed := 0

	for _, sub := range orders {
		_, err := sub.GenerateOrder(db, now)
		if err != nil {
			failed++
			// Mark subscription as failed if too many failures
			sub.SkipCount++
			if sub.SkipCount >= sub.MaxSkipsAllowed {
				sub.Status = SubscriptionOrderStatusFailed
			}
			db.Save(&sub)
		} else {
			success++
		}
	}

	return success, failed, nil
}