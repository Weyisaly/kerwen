package subscriptions

import (
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// BillingInterval defines the recurring period of the plan.
type BillingInterval string

const (
	IntervalMonthly   BillingInterval = "MONTHLY"   // 1 Aýlyk
	IntervalQuarterly BillingInterval = "QUARTERLY" // 3 Aýlyk
	IntervalSemiYear  BillingInterval = "SEMI_YEAR" // 6 Aýlyk
	IntervalYearly    BillingInterval = "YEARLY"    // 1 Ýyllyk
)

// SubscriptionPlan represents a subscription tariff package for Business Accounts.
// Can be created and modified from the Admin panel without code modifications.
type SubscriptionPlan struct {
	gorm.Model

	Code        string `json:"code" form:"code" gorm:"size:64;uniqueIndex;not null"` // e.g. "free", "basic_monthly", "pro_monthly", "vip_yearly"
	Name        string `json:"name" form:"name" gorm:"size:120;not null"`            // e.g. "Esasy Aýlyk", "Pro Biznes", "VIP Korporatiw"
	Slug        string `json:"slug" form:"slug" gorm:"size:120;uniqueIndex;not null"`
	BadgeLabel  string `json:"badge_label,omitempty" form:"badge_label" gorm:"size:64"` // e.g. "PRO", "VIP", "PREMIUM"
	Description string `json:"description" form:"description" gorm:"size:500"`
	Icon        string `json:"icon,omitempty" form:"icon" gorm:"size:255"`

	// Geographic scope
	CountryID *uint             `json:"country_id,omitempty" form:"country_id" gorm:"index"`
	Country   *location.Country `json:"country,omitempty" gorm:"foreignKey:CountryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Billing cycle
	Interval      BillingInterval `json:"interval" form:"interval" gorm:"size:32;default:'MONTHLY';not null"` // MONTHLY, YEARLY, etc.
	IntervalCount int             `json:"interval_count" form:"interval_count" gorm:"default:1"`              // e.g. 1 (month), 3 (months), 12 (months)
	DurationDays  int             `json:"duration_days" form:"duration_days" gorm:"default:0"`                // 0 = no expiry
	TrialDays     int             `json:"trial_days" form:"trial_days" gorm:"default:0"`                      // Free trial period in days (e.g. 14)

	// Pricing & Currency
	Price         float64            `json:"price" form:"price" gorm:"type:decimal(14,2);not null;default:0.00"`
	YearlyPrice   *float64           `json:"yearly_price,omitempty" form:"yearly_price" gorm:"type:decimal(14,2)"`
	DiscountPrice *float64           `json:"discount_price,omitempty" form:"discount_price" gorm:"type:decimal(14,2)"`
	CurrencyCode  string             `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`
	Currency      *location.Currency `json:"currency,omitempty" gorm:"foreignKey:CurrencyCode;references:Code"`

	// Business tier limits & entitlements
	MaxProducts         int     `json:"max_products" form:"max_products" gorm:"default:50"` // -1 for unlimited
	MaxImagesPerProduct int     `json:"max_images_per_product" form:"max_images_per_product" gorm:"default:5"`
	MaxBranches         int     `json:"max_branches" form:"max_branches" gorm:"default:1"`                                  // Multiple branch locations
	CommissionPercent   float64 `json:"commission_percent" form:"commission_percent" gorm:"type:decimal(5,2);default:0.00"` // Platform commission discount

	// Business Type linkage - if set, this plan is only available to businesses of this type
	BusinessTypeID *uint               `json:"business_type_id,omitempty" form:"business_type_id" gorm:"index"`
	BusinessType   *users.BusinessType `json:"business_type,omitempty" gorm:"foreignKey:BusinessTypeID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Feature access flags
	CanUseDelivery     bool `json:"can_use_delivery" form:"can_use_delivery" gorm:"default:true"`
	CanRunAds          bool `json:"can_run_ads" form:"can_run_ads" gorm:"default:false"`
	CanAccessAnalytics bool `json:"can_access_analytics" form:"can_access_analytics" gorm:"default:false"`
	CanExportReports   bool `json:"can_export_reports" form:"can_export_reports" gorm:"default:false"`
	PrioritySupport    bool `json:"priority_support" form:"priority_support" gorm:"default:false"`
	VerifiedBadge      bool `json:"verified_badge" form:"verified_badge" gorm:"default:false"`

	// Human-readable feature bullet points for pricing page
	Features datatypes.JSONType[[]string] `json:"features,omitempty" gorm:"type:jsonb"`

	// Dynamic custom limits/entitlements
	CustomLimits datatypes.JSONType[map[string]any] `json:"custom_limits,omitempty" gorm:"type:jsonb"`

	IsActive  bool `json:"is_active" form:"is_active" gorm:"default:true;index"`
	IsPopular bool `json:"is_popular" form:"is_popular" gorm:"default:false"`
	SortOrder int  `json:"sort_order" form:"sort_order" gorm:"default:0;index"`
}
