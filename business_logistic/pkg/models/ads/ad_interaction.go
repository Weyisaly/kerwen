package ads

import (
	"time"

	"gorm.io/gorm"
)

// InteractionType represents what action took place.
type InteractionType string

const (
	InteractionImpression    InteractionType = "IMPRESSION"     // Ad was displayed on screen
	InteractionClick         InteractionType = "CLICK"          // User clicked / tapped
	InteractionVideoStart    InteractionType = "VIDEO_START"    // Video playback started
	InteractionVideoComplete InteractionType = "VIDEO_COMPLETE" // Video watched to completion
	InteractionRewardClaim   InteractionType = "REWARD_CLAIM"   // User successfully claimed reward
	InteractionSkip          InteractionType = "SKIP"           // User skipped interstitial / video
	InteractionClose         InteractionType = "CLOSE"          // User closed popup
)

// AdInteraction stores individual log events for analytics, anti-fraud, and frequency capping.
type AdInteraction struct {
	gorm.Model

	AdvertisementID uint           `json:"advertisement_id" form:"advertisement_id" gorm:"index;not null"`
	Advertisement   *Advertisement `json:"advertisement,omitempty" gorm:"foreignKey:AdvertisementID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	PlacementID *uint        `json:"placement_id,omitempty" form:"placement_id" gorm:"index"`
	Placement   *AdPlacement `json:"placement,omitempty" gorm:"foreignKey:PlacementID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	UserID *uint `json:"user_id,omitempty" form:"user_id" gorm:"index"`

	Type InteractionType `json:"type" form:"type" gorm:"size:32;not null;index"` // IMPRESSION, CLICK, REWARD_CLAIM, etc.

	Platform    string `json:"platform,omitempty" form:"platform" gorm:"size:32;index"` // "ios", "android", "web"
	IPAddress   string `json:"ip_address,omitempty" form:"ip_address" gorm:"size:45"`
	UserAgent   string `json:"user_agent,omitempty" form:"user_agent" gorm:"size:500"`
	CityID      *uint  `json:"city_id,omitempty" form:"city_id" gorm:"index"`
	DurationSec int    `json:"duration_sec,omitempty" form:"duration_sec" gorm:"default:0"` // Time spent watching

	OccurredAt time.Time `json:"occurred_at" gorm:"index;default:CURRENT_TIMESTAMP"`
}
