package users

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ReferralStatus represents the status of a referral.
type ReferralStatus string

const (
	ReferralStatusPending   ReferralStatus = "PENDING"     // Referred user signed up, waiting for first order
	ReferralStatusQualified ReferralStatus = "QUALIFIED"   // Referred user made qualifying order
	ReferralStatusRewarded  ReferralStatus = "REWARDED"    // Rewards distributed
	ReferralStatusExpired   ReferralStatus = "EXPIRED"     // Expired without qualification
	ReferralStatusCancelled ReferralStatus = "CANCELLED"   // Cancelled (fraud, etc.)
)

// CustomerReferral represents a referral relationship between customers.
type CustomerReferral struct {
	gorm.Model

	ReferrerID    uint              `json:"referrer_id" form:"referrer_id" gorm:"index;not null"`
	Referrer      *Customer         `json:"referrer,omitempty" gorm:"foreignKey:ReferrerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	ReferredID    uint              `json:"referred_id" form:"referred_id" gorm:"index;not null"`
	Referred      *Customer         `json:"referred,omitempty" gorm:"foreignKey:ReferredID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	ReferralCode  string            `json:"referral_code" form:"referral_code" gorm:"size:32;index"`
	Status        ReferralStatus    `json:"status" form:"status" gorm:"size:32;default:'PENDING';index"`

	// Qualification criteria
	MinOrderAmount float64          `json:"min_order_amount" form:"min_order_amount" gorm:"type:decimal(14,2);default:0"`
	RequiredOrders int              `json:"required_orders" form:"required_orders" gorm:"default:1"`

	// Progress
	ReferredOrdersCount int        `json:"referred_orders_count" form:"referred_orders_count" gorm:"default:0"`
	ReferredTotalSpent  float64    `json:"referred_total_spent" form:"referred_total_spent" gorm:"type:decimal(14,2);default:0"`

	// Rewards
	ReferrerRewardPoints  int     `json:"referrer_reward_points" form:"referrer_reward_points" gorm:"default:0"`
	ReferrerRewardAmount  float64 `json:"referrer_reward_amount" form:"referrer_reward_amount" gorm:"type:decimal(14,2);default:0"`
	ReferredRewardPoints  int     `json:"referred_reward_points" form:"referred_reward_points" gorm:"default:0"`
	ReferredRewardAmount  float64 `json:"referred_reward_amount" form:"referred_reward_amount" gorm:"type:decimal(14,2);default:0"`

	// Timestamps
	QualifiedAt   *time.Time `json:"qualified_at,omitempty" gorm:"index"`
	RewardedAt    *time.Time `json:"rewarded_at,omitempty" gorm:"index"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty" gorm:"index"`

	Metadata      datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

func (r *CustomerReferral) BeforeCreate(tx *gorm.DB) error {
	if r.ReferralCode == "" {
		r.ReferralCode = uuid.New().String()[:10]
	}
	if r.ExpiresAt == nil {
		exp := time.Now().UTC().AddDate(0, 3, 0) // 3 months default
		r.ExpiresAt = &exp
	}
	return nil
}

// IsExpired checks if the referral has expired.
func (r *CustomerReferral) IsExpired() bool {
	if r.ExpiresAt == nil {
		return false
	}
	return time.Now().UTC().After(*r.ExpiresAt)
}

// CanQualify checks if the referral can be qualified based on referred user's activity.
func (r *CustomerReferral) CanQualify() bool {
	if r.Status != ReferralStatusPending {
		return false
	}
	if r.IsExpired() {
		return false
	}
	if r.ReferredOrdersCount >= r.RequiredOrders && r.ReferredTotalSpent >= r.MinOrderAmount {
		return true
	}
	return false
}

// Qualify marks the referral as qualified and calculates rewards.
func (r *CustomerReferral) Qualify(db *gorm.DB, referrerRewardPoints, referredRewardPoints int, referrerRewardAmount, referredRewardAmount float64) error {
	if !r.CanQualify() {
		return gorm.ErrInvalidData
	}

	now := time.Now().UTC()
	r.Status = ReferralStatusQualified
	r.QualifiedAt = &now
	r.ReferrerRewardPoints = referrerRewardPoints
	r.ReferredRewardPoints = referredRewardPoints
	r.ReferrerRewardAmount = referrerRewardAmount
	r.ReferredRewardAmount = referredRewardAmount

	return db.Save(r).Error
}

// Reward marks the referral as rewarded and distributes rewards.
func (r *CustomerReferral) Reward(db *gorm.DB) error {
	if r.Status != ReferralStatusQualified {
		return gorm.ErrInvalidData
	}

	now := time.Now().UTC()
	r.Status = ReferralStatusRewarded
	r.RewardedAt = &now

	return db.Save(r).Error
}

// ReferralConfig holds the referral program configuration.
type ReferralConfig struct {
	// Referrer rewards
	ReferrerPointsPerReferral  int     `json:"referrer_points_per_referral"`
	ReferrerAmountPerReferral  float64 `json:"referrer_amount_per_referral"`
	ReferrerPointsPerOrder     int     `json:"referrer_points_per_order"`
	ReferrerPercentPerOrder    float64 `json:"referrer_percent_per_order"` // % of order amount

	// Referred rewards
	ReferredPointsOnSignup     int     `json:"referred_points_on_signup"`
	ReferredAmountOnSignup     float64 `json:"referred_amount_on_signup"`
	ReferredPointsFirstOrder   int     `json:"referred_points_first_order"`
	ReferredDiscountFirstOrder float64 `json:"referred_discount_first_order"` // % discount

	// Qualification criteria
	MinOrderAmount             float64 `json:"min_order_amount"`
	RequiredOrders             int     `json:"required_orders"`
	ReferralValidityDays       int     `json:"referral_validity_days"`

	// Limits
	MaxReferralsPerUser        int     `json:"max_referrals_per_user"`
	MaxReferralRewardsPerMonth float64 `json:"max_referral_rewards_per_month"`
}

// DefaultReferralConfig returns the default referral configuration.
func DefaultReferralConfig() ReferralConfig {
	return ReferralConfig{
		ReferrerPointsPerReferral:  500,
		ReferrerAmountPerReferral:  0,
		ReferrerPointsPerOrder:     100,
		ReferrerPercentPerOrder:    5.0, // 5% of order amount in points

		ReferredPointsOnSignup:     200,
		ReferredAmountOnSignup:     0,
		ReferredPointsFirstOrder:   300,
		ReferredDiscountFirstOrder: 10.0, // 10% off first order

		MinOrderAmount:             50.0,
		RequiredOrders:             1,
		ReferralValidityDays:       90,

		MaxReferralsPerUser:        50,
		MaxReferralRewardsPerMonth: 10000.0,
	}
}

// CreateReferral creates a new referral relationship when a user signs up with a referral code.
func CreateReferral(db *gorm.DB, referrerID, referredID uint, code string, config ReferralConfig) (*CustomerReferral, error) {
	// Check if referral already exists
	var existing CustomerReferral
	err := db.Where("referred_id = ?", referredID).First(&existing).Error
	if err == nil {
		return &existing, nil // Already referred
	}
	if err != gorm.ErrRecordNotFound {
		return nil, err
	}

	// Check referrer limits
	var referrerCount int64
	db.Model(&CustomerReferral{}).Where("referrer_id = ? AND created_at > ?", referrerID, time.Now().UTC().AddDate(0, -1, 0)).Count(&referrerCount)
	if int(referrerCount) >= config.MaxReferralsPerUser {
		return nil, gorm.ErrInvalidData // Max referrals reached
	}

	expiresAt := time.Now().UTC().AddDate(0, 0, config.ReferralValidityDays)

	referral := CustomerReferral{
		ReferrerID:          referrerID,
		ReferredID:          referredID,
		ReferralCode:        code,
		Status:              ReferralStatusPending,
		MinOrderAmount:      config.MinOrderAmount,
		RequiredOrders:      config.RequiredOrders,
		ReferrerRewardPoints: config.ReferrerPointsPerReferral,
		ReferredRewardPoints: config.ReferredPointsOnSignup,
		ExpiresAt:           &expiresAt,
	}

	if err := db.Create(&referral).Error; err != nil {
		return nil, err
	}

	// Award signup bonus to referred user
	referredLoyalty, _ := GetOrCreateLoyalty(db, referredID)
	referredLoyalty.EarnPoints(db, config.ReferredPointsOnSignup, LoyaltyTransactionTypeEarnReferral, &referrerID, "REFERRAL", "Бонус за регистрацию по реферальной ссылке", nil, nil)

	return &referral, nil
}

// ProcessReferredOrder processes a referred user's order for referral qualification.
func ProcessReferredOrder(db *gorm.DB, referredID uint, orderAmount float64, config ReferralConfig) error {
	var referral CustomerReferral
	err := db.Where("referred_id = ? AND status = ?", referredID, ReferralStatusPending).First(&referral).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil // No active referral
		}
		return err
	}

	// Update progress
	referral.ReferredOrdersCount++
	referral.ReferredTotalSpent += orderAmount

	// Check qualification
	if referral.CanQualify() {
		// Calculate rewards
		referrerRewardPoints := config.ReferrerPointsPerReferral + int(orderAmount*config.ReferrerPercentPerOrder/100)
		referredRewardPoints := config.ReferredPointsFirstOrder

		referral.Qualify(db, referrerRewardPoints, referredRewardPoints, config.ReferrerAmountPerReferral, config.ReferredAmountOnSignup)
	}

	return db.Save(&referral).Error
}

// GetReferralStats returns referral statistics for a customer.
func GetReferralStats(db *gorm.DB, customerID uint) (map[string]any, error) {
	stats := map[string]any{
		"total_referrals":       0,
		"pending_referrals":     0,
		"qualified_referrals":   0,
		"rewarded_referrals":    0,
		"total_referrer_points": 0,
		"total_referrer_amount": 0.0,
	}

	var referrals []CustomerReferral
	db.Where("referrer_id = ?", customerID).Find(&referrals)

	stats["total_referrals"] = len(referrals)
	for _, r := range referrals {
		switch r.Status {
		case ReferralStatusPending:
			stats["pending_referrals"] = stats["pending_referrals"].(int) + 1
		case ReferralStatusQualified:
			stats["qualified_referrals"] = stats["qualified_referrals"].(int) + 1
		case ReferralStatusRewarded:
			stats["rewarded_referrals"] = stats["rewarded_referrals"].(int) + 1
		}
		stats["total_referrer_points"] = stats["total_referrer_points"].(int) + r.ReferrerRewardPoints
		stats["total_referrer_amount"] = stats["total_referrer_amount"].(float64) + r.ReferrerRewardAmount
	}

	// Get referral code from loyalty
	var loyalty CustomerLoyalty
	if err := db.Where("customer_id = ?", customerID).First(&loyalty).Error; err == nil {
		stats["referral_code"] = loyalty.ReferralCode
	}

	return stats, nil
}

// GetReferralHistory returns paginated referral history.
func GetReferralHistory(db *gorm.DB, customerID uint, page, limit int) ([]CustomerReferral, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	var referrals []CustomerReferral
	var total int64

	db.Model(&CustomerReferral{}).Where("referrer_id = ?", customerID).Count(&total)

	err := db.Where("referrer_id = ?", customerID).
		Preload("Referred").
		Order("created_at DESC").
		Limit(limit).Offset(offset).
		Find(&referrals).Error

	return referrals, total, err
}

// GetReferredBy returns the referral that brought this customer (if any).
func GetReferredBy(db *gorm.DB, customerID uint) (*CustomerReferral, error) {
	var referral CustomerReferral
	err := db.Where("referred_id = ?", customerID).
		Preload("Referrer").
		First(&referral).Error
	if err != nil {
		return nil, err
	}
	return &referral, nil
}