package ads

import (
	"strings"
	"time"

	"gorm.io/datatypes"
)

// AdvertisementInput is the flat create/update body.
// Nested relations are omitted so multipart binding cannot walk them.
type AdvertisementInput struct {
	Code        string `json:"code" form:"code"`
	Title       string `json:"title" form:"title"`
	Subtitle    string `json:"subtitle" form:"subtitle"`
	Description string `json:"description" form:"description"`

	Format      AdFormat `json:"format" form:"format"`
	PlacementID *uint    `json:"placement_id" form:"placement_id"`

	MediaType        MediaType `json:"media_type" form:"media_type"`
	MediaURL         string    `json:"media_url" form:"media_url"`
	ThumbnailURL     string    `json:"thumbnail_url" form:"thumbnail_url"`
	VideoDurationSec *int      `json:"video_duration_sec" form:"video_duration_sec"`
	SkipAfterSec     *int      `json:"skip_after_sec" form:"skip_after_sec"`
	AspectRatio      string    `json:"aspect_ratio" form:"aspect_ratio"`

	ActionType       AdActionType `json:"action_type" form:"action_type"`
	TargetURL        string       `json:"target_url" form:"target_url"`
	TargetProductID  *uint        `json:"target_product_id" form:"target_product_id"`
	TargetBusinessID *uint        `json:"target_business_id" form:"target_business_id"`
	TargetCategoryID *uint        `json:"target_category_id" form:"target_category_id"`
	ButtonText       string       `json:"button_text" form:"button_text"`

	IsRewarded               *bool      `json:"is_rewarded" form:"is_rewarded"`
	RewardType               RewardType `json:"reward_type" form:"reward_type"`
	RewardValue              *float64   `json:"reward_value" form:"reward_value"`
	RewardTitle              string     `json:"reward_title" form:"reward_title"`
	WatchDurationRequiredSec *int       `json:"watch_duration_required_sec" form:"watch_duration_required_sec"`

	AdvertiserBusinessID *uint `json:"advertiser_business_id" form:"advertiser_business_id"`
	CountryID            *uint `json:"country_id" form:"country_id"`
	CityID               *uint `json:"city_id" form:"city_id"`

	TargetUserRoles []string `json:"target_user_roles" form:"target_user_roles"`
	TargetPlatforms []string `json:"target_platforms" form:"target_platforms"`

	PricingModel  AdPricingModel `json:"pricing_model" form:"pricing_model"`
	PricePerClick *float64       `json:"price_per_click" form:"price_per_click"`
	PricePerView  *float64       `json:"price_per_view" form:"price_per_view"`
	TotalBudget   *float64       `json:"total_budget" form:"total_budget"`
	CurrencyCode  string         `json:"currency_code" form:"currency_code"`

	StartDate             *time.Time `json:"start_date" form:"start_date"`
	EndDate               *time.Time `json:"end_date" form:"end_date"`
	DailyStartTime        string     `json:"daily_start_time" form:"daily_start_time"`
	DailyEndTime          string     `json:"daily_end_time" form:"daily_end_time"`
	MaxImpressionsPerUser *int       `json:"max_impressions_per_user" form:"max_impressions_per_user"`
	Priority              *int       `json:"priority" form:"priority"`
	Weight                *int       `json:"weight" form:"weight"`

	IsActive *bool    `json:"is_active" form:"is_active"`
	Status   AdStatus `json:"status" form:"status"`
}

// Apply copies fields that were sent. Empty strings and nil pointers are left alone.
func (in AdvertisementInput) Apply(dst *Advertisement) {
	setText(&dst.Code, in.Code)
	setText(&dst.Title, in.Title)
	setText(&dst.Subtitle, in.Subtitle)
	setText(&dst.Description, in.Description)
	if in.Format != "" {
		dst.Format = in.Format
	}
	if in.PlacementID != nil {
		dst.PlacementID = in.PlacementID
	}
	if in.MediaType != "" {
		dst.MediaType = MediaType(strings.ToUpper(string(in.MediaType)))
	}
	setText(&dst.MediaURL, in.MediaURL)
	setText(&dst.ThumbnailURL, in.ThumbnailURL)
	if in.VideoDurationSec != nil {
		dst.VideoDurationSec = *in.VideoDurationSec
	}
	if in.SkipAfterSec != nil {
		dst.SkipAfterSec = *in.SkipAfterSec
	}
	setText(&dst.AspectRatio, in.AspectRatio)
	if in.ActionType != "" {
		dst.ActionType = in.ActionType
	}
	setText(&dst.TargetURL, in.TargetURL)
	if in.TargetProductID != nil {
		dst.TargetProductID = in.TargetProductID
	}
	if in.TargetBusinessID != nil {
		dst.TargetBusinessID = in.TargetBusinessID
	}
	if in.TargetCategoryID != nil {
		dst.TargetCategoryID = in.TargetCategoryID
	}
	setText(&dst.ButtonText, in.ButtonText)
	if in.IsRewarded != nil {
		dst.IsRewarded = *in.IsRewarded
	}
	if in.RewardType != "" {
		dst.RewardType = in.RewardType
	}
	if in.RewardValue != nil {
		dst.RewardValue = *in.RewardValue
	}
	setText(&dst.RewardTitle, in.RewardTitle)
	if in.WatchDurationRequiredSec != nil {
		dst.WatchDurationRequiredSec = *in.WatchDurationRequiredSec
	}
	if in.AdvertiserBusinessID != nil {
		dst.AdvertiserBusinessID = in.AdvertiserBusinessID
	}
	if in.CountryID != nil {
		dst.CountryID = in.CountryID
	}
	if in.CityID != nil {
		dst.CityID = in.CityID
	}
	if len(in.TargetUserRoles) > 0 {
		dst.TargetUserRoles = datatypes.NewJSONType(in.TargetUserRoles)
	}
	if len(in.TargetPlatforms) > 0 {
		dst.TargetPlatforms = datatypes.NewJSONType(in.TargetPlatforms)
	}
	if in.PricingModel != "" {
		dst.PricingModel = in.PricingModel
	}
	if in.PricePerClick != nil {
		dst.PricePerClick = in.PricePerClick
	}
	if in.PricePerView != nil {
		dst.PricePerView = in.PricePerView
	}
	if in.TotalBudget != nil {
		dst.TotalBudget = in.TotalBudget
	}
	setText(&dst.CurrencyCode, in.CurrencyCode)
	if in.StartDate != nil {
		dst.StartDate = in.StartDate
	}
	if in.EndDate != nil {
		dst.EndDate = in.EndDate
	}
	setText(&dst.DailyStartTime, in.DailyStartTime)
	setText(&dst.DailyEndTime, in.DailyEndTime)
	if in.MaxImpressionsPerUser != nil {
		dst.MaxImpressionsPerUser = *in.MaxImpressionsPerUser
	}
	if in.Priority != nil {
		dst.Priority = *in.Priority
	}
	if in.Weight != nil {
		dst.Weight = *in.Weight
	}
	if in.IsActive != nil {
		dst.IsActive = *in.IsActive
	}
	if in.Status != "" {
		dst.Status = in.Status
	}
}

func setText(dst *string, v string) {
	if strings.TrimSpace(v) != "" {
		*dst = v
	}
}
