package vendors

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// VendorCouponType defines how the discount is calculated.
type VendorCouponType string

const (
	VendorCouponFixedAmount VendorCouponType = "FIXED_AMOUNT" // Flat amount off
	VendorCouponPercent     VendorCouponType = "PERCENT"      // Percentage off
)

// VendorCouponStatus controls coupon availability.
type VendorCouponStatus string

const (
	VendorCouponActive   VendorCouponStatus = "ACTIVE"
	VendorCouponInactive VendorCouponStatus = "INACTIVE"
	VendorCouponExpired  VendorCouponStatus = "EXPIRED"
	VendorCouponDeleted  VendorCouponStatus = "DELETED"
)

// VendorCoupon is a seller-issued discount coupon redeemable on the vendor's products.
type VendorCoupon struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	BusinessID uint `json:"business_id" form:"business_id" gorm:"index;not null"`

	// Coupon code presented to customers at checkout
	CouponCode  string `json:"coupon_code" form:"coupon_code" gorm:"size:32;uniqueIndex;not null;index"`
	Name        string `json:"name" form:"name" gorm:"size:255;not null"`
	Description string `json:"description,omitempty" form:"description" gorm:"type:text"`

	// Discount configuration
	Type              VendorCouponType `json:"type" form:"type" gorm:"size:32;not null"`
	Value             float64          `json:"value" form:"value" gorm:"type:decimal(12,4);not null"`                              // amount or percent
	MaxDiscountAmount *float64         `json:"max_discount_amount,omitempty" form:"max_discount_amount" gorm:"type:decimal(14,2)"` // cap for percent coupons
	MaxDiscount       *float64         `json:"-" form:"-" gorm:"-"`                                                                // legacy alias
	MinOrderAmount    float64          `json:"min_order_amount" form:"min_order_amount" gorm:"type:decimal(14,2);default:0.00"`

	// Applicability
	AppliesToAllProducts bool   `json:"applies_to_all_products" form:"applies_to_all_products" gorm:"default:true"`
	ProductIDs           []uint `json:"product_ids,omitempty" form:"product_ids" gorm:"type:jsonb"` // when not all products
	CategoryIDs          []uint `json:"category_ids,omitempty" form:"category_ids" gorm:"type:jsonb"`
	IsB2BOnly            bool   `json:"is_b2b_only" form:"is_b2b_only" gorm:"default:false"`
	NewCustomersOnly     bool   `json:"new_customers_only" form:"new_customers_only" gorm:"default:false"`

	// Limits
	UsageLimit        int `json:"usage_limit" form:"usage_limit" gorm:"default:0"`                   // 0 = unlimited
	UsageLimitPerUser int `json:"usage_limit_per_user" form:"usage_limit_per_user" gorm:"default:0"` // 0 = unlimited
	UsageCount        int `json:"usage_count" form:"usage_count" gorm:"default:0"`
	UsedCount         int `json:"-" form:"-" gorm:"-"` // legacy alias

	// Validity window
	Status    VendorCouponStatus `json:"status" form:"status" gorm:"size:32;default:'ACTIVE';index;not null"`
	StartsAt  *time.Time         `json:"starts_at,omitempty" form:"starts_at" gorm:"index"`
	ExpiresAt *time.Time         `json:"expires_at,omitempty" form:"expires_at" gorm:"index"`

	CreatedByEmployeeID *uint `json:"created_by_employee_id,omitempty" gorm:"index"`
}

func (c *VendorCoupon) BeforeCreate(tx *gorm.DB) error {
	if c.Code == "" {
		c.Code = uuid.New().String()
	}
	if c.Status == "" {
		c.Status = VendorCouponActive
	}
	return nil
}

// IsValid reports whether the coupon can be used at the given time.
func (c *VendorCoupon) IsValid(now time.Time) bool {
	if c.Status != VendorCouponActive {
		return false
	}
	if c.ExpiresAt != nil && now.After(*c.ExpiresAt) {
		return false
	}
	if c.StartsAt != nil && now.Before(*c.StartsAt) {
		return false
	}
	if c.UsageLimit > 0 && c.UsageCount >= c.UsageLimit {
		return false
	}
	return true
}
