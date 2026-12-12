package vendors

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// VendorCouponType represents the type of discount.
type VendorCouponType string

const (
	VendorCouponPercentage VendorCouponType = "PERCENTAGE"
	VendorCouponFixed      VendorCouponType = "FIXED"
	VendorCouponFreeDelivery VendorCouponType = "FREE_DELIVERY"
)

// VendorCouponStatus represents the lifecycle state of a coupon.
type VendorCouponStatus string

const (
	VendorCouponActive   VendorCouponStatus = "ACTIVE"
	VendorCouponInactive VendorCouponStatus = "INACTIVE"
	VendorCouponExpired  VendorCouponStatus = "EXPIRED"
)

// VendorCoupon represents a promotional coupon created by a vendor.
type VendorCoupon struct {
	gorm.Model

	Code          string             `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`
	BusinessID    uint               `json:"business_id" form:"business_id" gorm:"index;not null"`

	CouponCode    string             `json:"coupon_code" form:"coupon_code" gorm:"size:64;uniqueIndex;not null"`
	Name          string             `json:"name" form:"name" gorm:"size:120;not null"`
	Description   string             `json:"description,omitempty" form:"description" gorm:"size:500"`
	Type          VendorCouponType   `json:"type" form:"type" gorm:"size:32;not null"`
	Value         float64            `json:"value" form:"value" gorm:"type:decimal(14,2);not null"` // % for percentage, amount for fixed
	MaxDiscount   *float64           `json:"max_discount_amount,omitempty" form:"max_discount_amount" gorm:"type:decimal(14,2)"` // Cap for percentage coupons
	MinOrderAmount float64           `json:"min_order_amount" form:"min_order_amount" gorm:"type:decimal(14,2);default:0.00"`

	AppliesToAllProducts bool   `json:"applies_to_all_products" form:"applies_to_all_products" gorm:"default:true"`
	ProductIDs           []uint `json:"product_ids,omitempty" form:"product_ids" gorm:"type:jsonb"`
	CategoryIDs          []uint `json:"category_ids,omitempty" form:"category_ids" gorm:"type:jsonb"`

	IsB2BOnly         bool   `json:"is_b2b_only" form:"is_b2b_only" gorm:"default:false"`
	NewCustomersOnly  bool   `json:"new_customers_only" form:"new_customers_only" gorm:"default:false"`

	UsageLimit        int    `json:"usage_limit" form:"usage_limit" gorm:"default:0"`       // 0 = unlimited
	UsageLimitPerUser int    `json:"usage_limit_per_user" form:"usage_limit_per_user" gorm:"default:1"`
	UsedCount         int    `json:"used_count" form:"used_count" gorm:"default:0"`

	Status     VendorCouponStatus `json:"status" form:"status" gorm:"size:32;default:'ACTIVE';index;not null"`
	StartsAt   *time.Time         `json:"starts_at,omitempty" form:"starts_at" gorm:"index"`
	ExpiresAt  *time.Time         `json:"expires_at,omitempty" form:"expires_at" gorm:"index"`

	Metadata map[string]any `json:"metadata,omitempty" gorm:"type:jsonb"`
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

// VendorCouponCreateRequest is the payload for creating a vendor coupon.
type VendorCouponCreateRequest struct {
	CouponCode           string             `json:"coupon_code" form:"coupon_code" binding:"required"`
	Name                 string             `json:"name" form:"name" binding:"required"`
	Description          string             `json:"description,omitempty" form:"description"`
	Type                 VendorCouponType   `json:"type" form:"type" binding:"required"`
	Value                float64            `json:"value" form:"value" binding:"required,gt=0"`
	MaxDiscountAmount    *float64           `json:"max_discount_amount,omitempty" form:"max_discount_amount"`
	MinOrderAmount       float64            `json:"min_order_amount" form:"min_order_amount"`
	AppliesToAllProducts bool               `json:"applies_to_all_products" form:"applies_to_all_products"`
	ProductIDs           []uint             `json:"product_ids,omitempty" form:"product_ids"`
	CategoryIDs          []uint             `json:"category_ids,omitempty" form:"category_ids"`
	IsB2BOnly            bool               `json:"is_b2b_only" form:"is_b2b_only"`
	NewCustomersOnly     bool               `json:"new_customers_only" form:"new_customers_only"`
	UsageLimit           int                `json:"usage_limit" form:"usage_limit"`
	UsageLimitPerUser    int                `json:"usage_limit_per_user" form:"usage_limit_per_user"`
	StartsAt             *time.Time         `json:"starts_at,omitempty" form:"starts_at"`
	ExpiresAt            *time.Time         `json:"expires_at,omitempty" form:"expires_at"`
}

// VendorCouponUpdateRequest is the payload for updating a vendor coupon.
type VendorCouponUpdateRequest struct {
	Name                 *string             `json:"name,omitempty" form:"name"`
	Description          *string             `json:"description,omitempty" form:"description"`
	Type                 *VendorCouponType   `json:"type,omitempty" form:"type"`
	Value                *float64            `json:"value,omitempty" form:"value"`
	MaxDiscountAmount    *float64            `json:"max_discount_amount,omitempty" form:"max_discount_amount"`
	MinOrderAmount       *float64            `json:"min_order_amount,omitempty" form:"min_order_amount"`
	AppliesToAllProducts *bool               `json:"applies_to_all_products,omitempty" form:"applies_to_all_products"`
	ProductIDs           []uint              `json:"product_ids,omitempty" form:"product_ids"`
	CategoryIDs          []uint              `json:"category_ids,omitempty" form:"category_ids"`
	IsB2BOnly            *bool               `json:"is_b2b_only,omitempty" form:"is_b2b_only"`
	NewCustomersOnly     *bool               `json:"new_customers_only,omitempty" form:"new_customers_only"`
	UsageLimit           *int                `json:"usage_limit,omitempty" form:"usage_limit"`
	UsageLimitPerUser    *int                `json:"usage_limit_per_user,omitempty" form:"usage_limit_per_user"`
	Status               *VendorCouponStatus `json:"status,omitempty" form:"status"`
	StartsAt             *time.Time          `json:"starts_at,omitempty" form:"starts_at"`
	ExpiresAt            *time.Time          `json:"expires_at,omitempty" form:"expires_at"`
}

// CouponUsage is a redemption record summary.
type CouponUsage struct {
	CouponCode string  `json:"coupon_code"`
	Uses       int     `json:"uses"`
	Limit      int     `json:"limit"`
	Discount   float64 `json:"discount"`
}