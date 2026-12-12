package orders

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// PromoType represents the type of promotion.
type PromoType string

const (
	PromoTypePercentOff      PromoType = "PERCENT_OFF"       // Процентная скидка
	PromoTypeFixedOff        PromoType = "FIXED_OFF"         // Фиксированная скидка
	PromoTypeFreeDelivery    PromoType = "FREE_DELIVERY"     // Бесплатная доставка
	PromoTypeBuyXGetY        PromoType = "BUY_X_GET_Y"       // Купи X получи Y
	PromoTypeLoyaltyPoints   PromoType = "LOYALTY_POINTS"    // Бонусные баллы лояльности
	PromoTypeFirstOrder      PromoType = "FIRST_ORDER"       // Скидка на первый заказ
	PromoTypeBundle          PromoType = "BUNDLE"            // Набор товаров по спец цене
)

// PromoTargetAudience represents who can use the promo.
type PromoTargetAudience string

const (
	PromoAudienceAll           PromoTargetAudience = "ALL"             // Все клиенты
	PromoAudienceNewUsers      PromoTargetAudience = "NEW_USERS"       // Только новые пользователи
	PromoAudienceLoyaltyTier   PromoTargetAudience = "LOYALTY_TIER"    // Определенный тир лояльности
	PromoAudienceSpecificUsers PromoTargetAudience = "SPECIFIC_USERS"  // Конкретные пользователи
	PromoAudienceBirthday      PromoTargetAudience = "BIRTHDAY"        // День рождения
)

// PromoStatus represents the status of a promo code.
type PromoStatus string

const (
	PromoStatusActive    PromoStatus = "ACTIVE"
	PromoStatusInactive  PromoStatus = "INACTIVE"
	PromoStatusExpired   PromoStatus = "EXPIRED"
	PromoStatusExhausted PromoStatus = "EXHAUSTED" // Max uses reached
)

// CustomerPromo represents a promo code/coupon for customers.
type CustomerPromo struct {
	gorm.Model

	Code            string        `json:"code" form:"code" gorm:"uniqueIndex;size:32;not null"`
	Name            string        `json:"name" form:"name" gorm:"size:120;not null"`
	Description     string        `json:"description,omitempty" form:"description" gorm:"size:500"`

	Type            PromoType     `json:"type" form:"type" gorm:"size:32;not null;index"`
	Value           float64       `json:"value" form:"value" gorm:"type:decimal(14,2);not null"` // Percent (0-100) or fixed amount
	MaxDiscount     *float64      `json:"max_discount,omitempty" form:"max_discount" gorm:"type:decimal(14,2)"` // Cap for percent off
	MinOrderAmount  float64       `json:"min_order_amount" form:"min_order_amount" gorm:"type:decimal(14,2);default:0"`

	// Buy X Get Y configuration (JSON)
	BuyXGetYConfig  datatypes.JSONType[BuyXGetYConfig] `json:"buy_x_get_y_config,omitempty" gorm:"type:jsonb"`

	// Usage limits
	MaxUsesTotal    int           `json:"max_uses_total" form:"max_uses_total" gorm:"default:0"`      // 0 = unlimited
	MaxUsesPerUser  int           `json:"max_uses_per_user" form:"max_uses_per_user" gorm:"default:1"`
	UsedCount       int           `json:"used_count" form:"used_count" gorm:"default:0"`

	// Validity period
	ValidFrom       time.Time     `json:"valid_from" form:"valid_from" gorm:"index;not null"`
	ValidTo         time.Time     `json:"valid_to" form:"valid_to" gorm:"index;not null"`

	// Targeting
	TargetAudience  PromoTargetAudience `json:"target_audience" form:"target_audience" gorm:"size:32;default:'ALL'"`
	TargetTier      string              `json:"target_tier,omitempty" form:"target_tier" gorm:"size:32"` // For LOYALTY_TIER audience
	TargetUserIDs   datatypes.JSONType[[]uint] `json:"target_user_ids,omitempty" gorm:"type:jsonb"`    // For SPECIFIC_USERS

	// Business/Category restrictions (empty = all)
	TargetBusinessIDs datatypes.JSONType[[]uint] `json:"target_business_ids,omitempty" gorm:"type:jsonb"`
	TargetCategoryIDs datatypes.JSONType[[]uint] `json:"target_category_ids,omitempty" gorm:"type:jsonb"`
	ExcludeBusinessIDs datatypes.JSONType[[]uint] `json:"exclude_business_ids,omitempty" gorm:"type:jsonb"`
	ExcludeCategoryIDs datatypes.JSONType[[]uint] `json:"exclude_category_ids,omitempty" gorm:"type:jsonb"`

	// Order type restrictions
	TargetOrderTypes datatypes.JSONType[[]string] `json:"target_order_types,omitempty" gorm:"type:jsonb"` // DELIVERY, PICKUP, DINE_IN

	// Status
	Status          PromoStatus   `json:"status" form:"status" gorm:"size:32;default:'ACTIVE';index"`
	IsAutoApply     bool          `json:"is_auto_apply" form:"is_auto_apply" gorm:"default:false"` // Auto-apply at checkout

	// Metadata
	Metadata        datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relations
	Usages          []PromoUsage `json:"-" gorm:"foreignKey:PromoID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

func (p *CustomerPromo) BeforeCreate(tx *gorm.DB) error {
	if p.Code == "" {
		p.Code = uuid.New().String()[:8]
	}
	if p.ValidFrom.IsZero() {
		p.ValidFrom = time.Now().UTC()
	}
	if p.ValidTo.IsZero() {
		p.ValidTo = p.ValidFrom.AddDate(0, 1, 0) // 1 month default
	}
	return nil
}

// BuyXGetYConfig represents configuration for Buy X Get Y promo.
type BuyXGetYConfig struct {
	BuyQuantity     int     `json:"buy_quantity"`     // X - quantity to buy
	GetQuantity     int     `json:"get_quantity"`     // Y - quantity to get free/discounted
	GetDiscountPct  float64 `json:"get_discount_pct"` // Discount % on Y items (100 = free)
	MaxFreeItems    int     `json:"max_free_items"`   // Maximum free items per order
	SameProduct     bool    `json:"same_product"`     // Must be same product
	CheapestFree    bool    `json:"cheapest_free"`    // Cheapest item in group is free
}

// PromoUsage tracks each use of a promo code.
type PromoUsage struct {
	gorm.Model

	PromoID      uint      `json:"promo_id" form:"promo_id" gorm:"index;not null"`
	Promo        *CustomerPromo `json:"promo,omitempty" gorm:"foreignKey:PromoID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	CustomerID   uint      `json:"customer_id" form:"customer_id" gorm:"index;not null"`
	OrderID      *uint     `json:"order_id,omitempty" form:"order_id" gorm:"index"`

	DiscountAmount float64 `json:"discount_amount" form:"discount_amount" gorm:"type:decimal(14,2);not null"`
	OrderAmount    float64 `json:"order_amount" form:"order_amount" gorm:"type:decimal(14,2);not null"`

	UsedAt       time.Time `json:"used_at" gorm:"index;default:CURRENT_TIMESTAMP"`
	Metadata     datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

// IsValid checks if the promo is currently valid for use.
func (p *CustomerPromo) IsValid(now time.Time, customerID uint, orderAmount float64, businessIDs, categoryIDs []uint, orderType string) (bool, string) {
	if p.Status != PromoStatusActive {
		return false, "promo_not_active"
	}
	if now.Before(p.ValidFrom) {
		return false, "promo_not_started"
	}
	if now.After(p.ValidTo) {
		return false, "promo_expired"
	}
	if p.MaxUsesTotal > 0 && p.UsedCount >= p.MaxUsesTotal {
		return false, "promo_exhausted"
	}
	if orderAmount < p.MinOrderAmount {
		return false, "min_order_amount_not_met"
	}

	// Check audience
	switch p.TargetAudience {
	case PromoAudienceNewUsers:
		// Would need to check if customer is new (first order)
		// For now, assume valid
	case PromoAudienceLoyaltyTier:
		if p.TargetTier != "" {
			// Would need to check customer's loyalty tier
			// For now, assume valid
		}
	case PromoAudienceSpecificUsers:
		if len(p.TargetUserIDs.Data()) > 0 {
			found := false
			for _, uid := range p.TargetUserIDs.Data() {
				if uid == customerID {
					found = true
					break
				}
			}
			if !found {
				return false, "promo_not_for_user"
			}
		}
	case PromoAudienceBirthday:
		// Would need to check if today is customer's birthday
	}

	// Check business restrictions
	if len(p.TargetBusinessIDs.Data()) > 0 && len(businessIDs) > 0 {
		matched := false
		for _, bid := range businessIDs {
			for _, tbid := range p.TargetBusinessIDs.Data() {
				if bid == tbid {
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			return false, "promo_not_for_business"
		}
	}
	if len(p.ExcludeBusinessIDs.Data()) > 0 && len(businessIDs) > 0 {
		for _, bid := range businessIDs {
			for _, ebid := range p.ExcludeBusinessIDs.Data() {
				if bid == ebid {
					return false, "promo_excluded_business"
				}
			}
		}
	}

	// Check category restrictions
	if len(p.TargetCategoryIDs.Data()) > 0 && len(categoryIDs) > 0 {
		matched := false
		for _, cid := range categoryIDs {
			for _, tcid := range p.TargetCategoryIDs.Data() {
				if cid == tcid {
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			return false, "promo_not_for_category"
		}
	}
	if len(p.ExcludeCategoryIDs.Data()) > 0 && len(categoryIDs) > 0 {
		for _, cid := range categoryIDs {
			for _, ecid := range p.ExcludeCategoryIDs.Data() {
				if cid == ecid {
					return false, "promo_excluded_category"
				}
			}
		}
	}

	// Check order type
	if len(p.TargetOrderTypes.Data()) > 0 && orderType != "" {
		matched := false
		for _, ot := range p.TargetOrderTypes.Data() {
			if ot == orderType {
				matched = true
				break
			}
		}
		if !matched {
			return false, "promo_not_for_order_type"
		}
	}

	return true, ""
}

// CalculateDiscount calculates the discount amount for an order.
func (p *CustomerPromo) CalculateDiscount(orderAmount float64, items []OrderItem, now time.Time) float64 {
	valid, _ := p.IsValid(now, 0, orderAmount, nil, nil, "")
	if !valid {
		return 0
	}

	switch p.Type {
	case PromoTypePercentOff:
		discount := orderAmount * p.Value / 100
		if p.MaxDiscount != nil && discount > *p.MaxDiscount {
			discount = *p.MaxDiscount
		}
		return discount

	case PromoTypeFixedOff:
		if p.Value > orderAmount {
			return orderAmount
		}
		return p.Value

	case PromoTypeFreeDelivery:
		// Delivery fee would be calculated separately
		return 0 // Handled at checkout level

	case PromoTypeBuyXGetY:
		return p.calculateBuyXGetYDiscount(items)

	case PromoTypeLoyaltyPoints:
		// Points are handled by loyalty system, not as direct discount
		return 0

	case PromoTypeFirstOrder:
		// Check if first order (would need customer order count)
		return p.Value

	case PromoTypeBundle:
		// Bundle pricing handled at product level
		return 0
	}

	return 0
}

// calculateBuyXGetYDiscount calculates discount for Buy X Get Y promo.
func (p *CustomerPromo) calculateBuyXGetYDiscount(items []OrderItem) float64 {
	config := p.BuyXGetYConfig.Data()
	if config.BuyQuantity <= 0 || config.GetQuantity <= 0 {
		return 0
	}

	// Group items by product (if SameProduct) or all eligible items
	// This is simplified - real implementation would be more complex
	return 0
}

// CanUserUse checks if a specific user can use this promo.
func (p *CustomerPromo) CanUserUse(db *gorm.DB, customerID uint) (bool, string) {
	if p.MaxUsesPerUser <= 0 {
		return true, ""
	}

	var usedCount int64
	db.Model(&PromoUsage{}).Where("promo_id = ? AND customer_id = ?", p.ID, customerID).Count(&usedCount)

	if int(usedCount) >= p.MaxUsesPerUser {
		return false, "max_uses_per_user_reached"
	}
	return true, ""
}

// RecordUsage records a promo usage.
func (p *CustomerPromo) RecordUsage(db *gorm.DB, customerID, orderID uint, discountAmount, orderAmount float64, metadata map[string]any) error {
	usage := PromoUsage{
		PromoID:        p.ID,
		CustomerID:     customerID,
		OrderID:        &orderID,
		DiscountAmount: discountAmount,
		OrderAmount:    orderAmount,
		UsedAt:         time.Now().UTC(),
	}
	if metadata != nil {
		usage.Metadata = datatypes.NewJSONType(metadata)
	}

	if err := db.Create(&usage).Error; err != nil {
		return err
	}

	// Increment used count
	p.UsedCount++
	return db.Save(p).Error
}

// GetActivePromos returns all active promos for a customer.
func GetActivePromos(db *gorm.DB, customerID uint, now time.Time) ([]CustomerPromo, error) {
	var promos []CustomerPromo
	err := db.Where("status = ? AND valid_from <= ? AND valid_to >= ?",
		PromoStatusActive, now, now).
		Where("(max_uses_total = 0 OR used_count < max_uses_total)").
		Find(&promos).Error
	return promos, err
}

// GetPersonalPromos returns promos targeted at a specific customer.
func GetPersonalPromos(db *gorm.DB, customerID uint, now time.Time) ([]CustomerPromo, error) {
	var promos []CustomerPromo
	err := db.Where("status = ? AND valid_from <= ? AND valid_to >= ?",
		PromoStatusActive, now, now).
		Where("(max_uses_total = 0 OR used_count < max_uses_total)").
		Where("target_audience IN ?", []PromoTargetAudience{
			PromoAudienceAll,
			PromoAudienceNewUsers,
			PromoAudienceLoyaltyTier,
			PromoAudienceBirthday,
		}).
		Or("target_audience = ? AND target_user_ids @> ?", PromoAudienceSpecificUsers, datatypes.NewJSONType([]uint{customerID})).
		Find(&promos).Error
	return promos, err
}