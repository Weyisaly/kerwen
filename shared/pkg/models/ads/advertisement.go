package ads

import (
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/users"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// AdActionType defines what happens when the user clicks/taps on the advertisement.
type AdActionType string

const (
	ActionOpenProduct  AdActionType = "OPEN_PRODUCT"  // Redirects directly to a Product detail page
	ActionOpenBusiness AdActionType = "OPEN_BUSINESS" // Redirects to a Merchant / Business profile
	ActionOpenCategory AdActionType = "OPEN_CATEGORY" // Opens a Product Category listing
	ActionOpenURL      AdActionType = "OPEN_URL"      // Opens in-app browser or external website
	ActionDeepLink     AdActionType = "DEEP_LINK"     // Custom internal app deep-link route
	ActionNone         AdActionType = "NONE"          // Purely informative, non-clickable
)

// RewardType defines the reward awarded upon watching a Rewarded Ad.
type RewardType string

const (
	RewardFreeDelivery   RewardType = "FREE_DELIVERY"   // Free delivery_agent coupon for next order
	RewardDiscountCoupon RewardType = "DISCOUNT_COUPON" // Percentage or fixed discount coupon
	RewardBonusPoints    RewardType = "BONUS_POINTS"    // Loyalty / Cash points
	RewardCashback       RewardType = "CASHBACK"        // Wallet cashback
)

// AdPricingModel defines how billing / cost is calculated.
type AdPricingModel string

const (
	PricingCPM      AdPricingModel = "CPM"       // Cost per 1000 impressions
	PricingCPC      AdPricingModel = "CPC"       // Cost per click
	PricingCPV      AdPricingModel = "CPV"       // Cost per completed video view
	PricingFlatRate AdPricingModel = "FLAT_RATE" // Fixed time-based price
	PricingFree     AdPricingModel = "FREE"      // Internal promo / Free
)

// AdStatus represents the lifecycle state.
type AdStatus string

const (
	StatusDraft     AdStatus = "DRAFT"
	StatusActive    AdStatus = "ACTIVE"
	StatusPaused    AdStatus = "PAUSED"
	StatusExpired   AdStatus = "EXPIRED"
	StatusCompleted AdStatus = "COMPLETED"
)

// Advertisement represents a full-featured, multi-format dynamic advertisement.
// Supports Sliders, Banners, Native in-feed ads, Interstitial page transitions,
// and Rewarded Video ads with Images, GIFs, and Videos.
type Advertisement struct {
	gorm.Model

	Code        string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`
	Title       string `json:"title" form:"title" gorm:"size:255;not null;index"`
	Subtitle    string `json:"subtitle,omitempty" form:"subtitle" gorm:"size:255"`
	Description string `json:"description,omitempty" form:"description" gorm:"size:1000"`

	// Format & Placement
	Format      AdFormat      `json:"format" form:"format" gorm:"size:32;not null;index"` // SLIDER, BANNER, NATIVE, INTERSTITIAL, REWARDED, STORY
	PlacementID *uint         `json:"placement_id,omitempty" form:"placement_id" gorm:"index"`
	Placement   *AdPlacement  `json:"placement,omitempty" form:"-" gorm:"foreignKey:PlacementID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	Placements  []AdPlacement `json:"placements,omitempty" form:"-" gorm:"many2many:ad_placement_items;"`

	// Media Content (Images, Animated GIFs, MP4/HLS Videos, HTML5)
	MediaType        MediaType `json:"media_type" form:"media_type" gorm:"size:32;not null;default:'IMAGE';index"` // IMAGE, GIF, VIDEO, HTML, LOTTIE
	MediaURL         string    `json:"media_url" form:"media_url" gorm:"size:1000;not null"`                       // Image, GIF or Video file URL
	ThumbnailURL     string    `json:"thumbnail_url,omitempty" form:"thumbnail_url" gorm:"size:1000"`              // Video cover / preview thumbnail
	VideoDurationSec int       `json:"video_duration_sec,omitempty" form:"video_duration_sec" gorm:"default:0"`
	SkipAfterSec     int       `json:"skip_after_sec,omitempty" form:"skip_after_sec" gorm:"default:5"` // Allow skipping video after N seconds (0 = unskippable)
	AspectRatio      string    `json:"aspect_ratio,omitempty" form:"aspect_ratio" gorm:"size:16"`       // e.g. "16:9", "1:1", "9:16"

	// Additional media assets (e.g. multi-images for carousel, custom video qualities 720p/1080p, localized banners)
	ExtraMedia datatypes.JSONType[map[string]any] `json:"extra_media,omitempty" gorm:"type:jsonb"`

	// Action & Navigation (Where the ad navigates on click)
	ActionType       AdActionType              `json:"action_type" form:"action_type" gorm:"size:32;not null;default:'OPEN_URL'"`
	TargetURL        string                    `json:"target_url,omitempty" form:"target_url" gorm:"size:1000"`
	TargetProductID  *uint                     `json:"target_product_id,omitempty" form:"target_product_id" gorm:"index"`
	TargetProduct    *products.Product         `json:"target_product,omitempty" form:"-" gorm:"foreignKey:TargetProductID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	TargetBusinessID *uint                     `json:"target_business_id,omitempty" form:"target_business_id" gorm:"index"`
	TargetBusiness   *users.BusinessAccount    `json:"target_business,omitempty" form:"-" gorm:"foreignKey:TargetBusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	TargetCategoryID *uint                     `json:"target_category_id,omitempty" form:"target_category_id" gorm:"index"`
	TargetCategory   *products.ProductCategory `json:"target_category,omitempty" form:"-" gorm:"foreignKey:TargetCategoryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	ButtonText       string                    `json:"button_text,omitempty" form:"button_text" gorm:"size:64;default:'Görkez'"` // e.g. "Sargyt et", "Ginişleýin", "Satyn al", "Baýragy al"

	// Rewarded Ad Settings (Baýrakly Mahabat)
	IsRewarded               bool       `json:"is_rewarded" form:"is_rewarded" gorm:"default:false;index"`
	RewardType               RewardType `json:"reward_type,omitempty" form:"reward_type" gorm:"size:32"`
	RewardValue              float64    `json:"reward_value,omitempty" form:"reward_value" gorm:"type:decimal(12,2);default:0"`
	RewardTitle              string     `json:"reward_title,omitempty" form:"reward_title" gorm:"size:120"`
	WatchDurationRequiredSec int        `json:"watch_duration_required_sec,omitempty" form:"watch_duration_required_sec" gorm:"default:15"`

	// Advertiser (Business Account sponsoring the ad)
	AdvertiserBusinessID *uint                  `json:"advertiser_business_id,omitempty" form:"advertiser_business_id" gorm:"index"`
	AdvertiserBusiness   *users.BusinessAccount `json:"advertiser_business,omitempty" form:"-" gorm:"foreignKey:AdvertiserBusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Targeting & Geolocation
	CountryID       *uint                        `json:"country_id,omitempty" form:"country_id" gorm:"index"`
	Country         *location.Country            `json:"country,omitempty" form:"-" gorm:"foreignKey:CountryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	CityID          *uint                        `json:"city_id,omitempty" form:"city_id" gorm:"index"`
	City            *location.City               `json:"city,omitempty" form:"-" gorm:"foreignKey:CityID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	TargetUserRoles datatypes.JSONType[[]string] `json:"target_user_roles,omitempty" gorm:"type:jsonb"` // e.g. ["customer", "business", "driver"]
	TargetPlatforms datatypes.JSONType[[]string] `json:"target_platforms,omitempty" gorm:"type:jsonb"`  // e.g. ["android", "ios", "web"]

	// Budget, Pricing & Currency
	PricingModel  AdPricingModel     `json:"pricing_model" form:"pricing_model" gorm:"size:32;default:'FREE'"`
	PricePerClick *float64           `json:"price_per_click,omitempty" form:"price_per_click" gorm:"type:decimal(10,2)"`
	PricePerView  *float64           `json:"price_per_view,omitempty" form:"price_per_view" gorm:"type:decimal(10,2)"`
	TotalBudget   *float64           `json:"total_budget,omitempty" form:"total_budget" gorm:"type:decimal(12,2)"`
	SpentAmount   float64            `json:"spent_amount" form:"spent_amount" gorm:"type:decimal(12,2);default:0"`
	CurrencyCode  string             `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`
	Currency      *location.Currency `json:"currency,omitempty" form:"-" gorm:"foreignKey:CurrencyCode;references:Code"`

	// Scheduling & Delivery Controls
	StartDate             *time.Time `json:"start_date,omitempty" form:"start_date" gorm:"index"`
	EndDate               *time.Time `json:"end_date,omitempty" form:"end_date" gorm:"index"`
	DailyStartTime        string     `json:"daily_start_time,omitempty" form:"daily_start_time" gorm:"size:8"`          // e.g. "08:00"
	DailyEndTime          string     `json:"daily_end_time,omitempty" form:"daily_end_time" gorm:"size:8"`              // e.g. "23:00"
	MaxImpressionsPerUser int        `json:"max_impressions_per_user" form:"max_impressions_per_user" gorm:"default:0"` // Frequency capping (0 = unlimited)
	Priority              int        `json:"priority" form:"priority" gorm:"default:0;index"`                           // Higher priority displays first
	Weight                int        `json:"weight" form:"weight" gorm:"default:1"`                                     // Weight for randomized delivery_agent

	IsActive bool     `json:"is_active" form:"is_active" gorm:"default:true;index"`
	Status   AdStatus `json:"status" form:"status" gorm:"size:24;default:'ACTIVE';index"`

	// Metrics & Analytics
	ImpressionsCount    int64 `json:"impressions_count" form:"impressions_count" gorm:"default:0"`
	ClicksCount         int64 `json:"clicks_count" form:"clicks_count" gorm:"default:0"`
	ViewsCount          int64 `json:"views_count" form:"views_count" gorm:"default:0"`
	RewardsClaimedCount int64 `json:"rewards_claimed_count" form:"rewards_claimed_count" gorm:"default:0"`
}

// MissingReference reports a form id that is not in the database.
// Postgres would otherwise reject the insert and the API would answer 500.
func (a Advertisement) MissingReference(db *gorm.DB) string {
	if db == nil {
		return ""
	}
	if a.PlacementID != nil && *a.PlacementID > 0 {
		var n int64
		if err := db.Model(&AdPlacement{}).Where("id = ?", *a.PlacementID).Count(&n).Error; err == nil && n == 0 {
			return "placement_id tapylmady"
		}
	}
	if a.CurrencyCode != "" {
		var n int64
		if err := db.Model(&location.Currency{}).Where("code = ?", a.CurrencyCode).Count(&n).Error; err == nil && n == 0 {
			return "currency_code tapylmady"
		}
	}
	if a.CountryID != nil && *a.CountryID > 0 {
		var n int64
		if err := db.Model(&location.Country{}).Where("id = ?", *a.CountryID).Count(&n).Error; err == nil && n == 0 {
			return "country_id tapylmady"
		}
	}
	if a.CityID != nil && *a.CityID > 0 {
		var n int64
		if err := db.Model(&location.City{}).Where("id = ?", *a.CityID).Count(&n).Error; err == nil && n == 0 {
			return "city_id tapylmady"
		}
	}
	return ""
}

func (a *Advertisement) BeforeCreate(tx *gorm.DB) error {
	if a.Code == "" {
		a.Code = uuid.New().String()
	}
	return nil
}

// ClickThroughRate (CTR) calculation.
func (a *Advertisement) ClickThroughRate() float64 {
	if a.ImpressionsCount == 0 {
		return 0.0
	}
	return (float64(a.ClicksCount) / float64(a.ImpressionsCount)) * 100.0
}

// IsCurrentlyValid checks if the advertisement is currently active according to date schedule.
func (a *Advertisement) IsCurrentlyValid(now time.Time) bool {
	if !a.IsActive || a.Status != StatusActive {
		return false
	}
	if a.StartDate != nil && now.Before(*a.StartDate) {
		return false
	}
	if a.EndDate != nil && now.After(*a.EndDate) {
		return false
	}
	return true
}
