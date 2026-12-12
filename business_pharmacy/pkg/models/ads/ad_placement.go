package ads

import (
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// AdFormat represents the visual/display format of the advertisement.
type AdFormat string

const (
	FormatSlider       AdFormat = "SLIDER"        // Carousel / Slider banner
	FormatBanner       AdFormat = "BANNER"        // Static / Top / Bottom / Sticky Banner
	FormatNative       AdFormat = "NATIVE"        // In-feed native content ad
	FormatInterstitial AdFormat = "INTERSTITIAL"  // Fullscreen page-transition / popup modal
	FormatRewarded     AdFormat = "REWARDED"      // Watch-to-earn reward video/ad
	FormatStory        AdFormat = "STORY"         // Instagram-like Stories / Reels
	FormatPopup        AdFormat = "POPUP"         // Floating dialog popup
)

// MediaType defines the creative media format.
type MediaType string

const (
	MediaTypeImage  MediaType = "IMAGE"  // JPEG, PNG, WebP
	MediaTypeGIF    MediaType = "GIF"    // Animated GIF
	MediaTypeVideo  MediaType = "VIDEO"  // MP4, HLS stream
	MediaTypeHTML   MediaType = "HTML"   // Custom rich HTML5
	MediaTypeLottie MediaType = "LOTTIE" // Vector animation JSON
)

// AdPlacement defines a specific slot/location in the app/web UI where ads appear.
// New placements can be defined in the Admin panel without code modifications.
type AdPlacement struct {
	gorm.Model
	Code        string   `json:"code" form:"code" gorm:"size:64;uniqueIndex;not null"` // e.g. "home_main_slider", "interstitial_splash", "checkout_reward"
	Name        string   `json:"name" form:"name" gorm:"size:120;not null"`            // e.g. "Baş sahypa slider", "Sahypa aralyk mahabat", "Baýrakly wideo"
	Description string   `json:"description" form:"description" gorm:"size:500"`
	Format      AdFormat `json:"format" form:"format" gorm:"size:32;not null;index"`   // SLIDER, BANNER, NATIVE, INTERSTITIAL, REWARDED, etc.

	// Media types allowed in this placement (e.g. ["IMAGE", "GIF", "VIDEO"])
	SupportedMediaTypes datatypes.JSONType[[]MediaType] `json:"supported_media_types" gorm:"type:jsonb"`

	// Visual sizing constraints
	Width               int    `json:"width,omitempty" form:"width"`
	Height              int    `json:"height,omitempty" form:"height"`
	AspectRatio         string `json:"aspect_ratio,omitempty" form:"aspect_ratio" gorm:"size:16"` // e.g. "16:9", "1:1", "4:3", "9:16"
	MaxItems            int    `json:"max_items" form:"max_items" gorm:"default:10"`               // Max number of active ads for sliders
	AutoPlayIntervalSec int    `json:"auto_play_interval_sec" form:"auto_play_interval_sec" gorm:"default:5"`

	IsActive  bool `json:"is_active" form:"is_active" gorm:"default:true;index"`
	SortOrder int  `json:"sort_order" form:"sort_order" gorm:"default:0;index"`

	// Linked active advertisements
	Advertisements []Advertisement `json:"advertisements,omitempty" form:"-" gorm:"many2many:ad_placement_items;"`
}
