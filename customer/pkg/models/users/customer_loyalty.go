package users

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// LoyaltyTier represents the customer's loyalty tier.
type LoyaltyTier string

const (
	LoyaltyTierBronze LoyaltyTier = "BRONZE"
	LoyaltyTierSilver LoyaltyTier = "SILVER"
	LoyaltyTierGold   LoyaltyTier = "GOLD"
	LoyaltyTierPlatinum LoyaltyTier = "PLATINUM"
)

// TierConfig holds configuration for each loyalty tier.
type TierConfig struct {
	Name           string  `json:"name"`
	MinPoints      int     `json:"min_points"`
	CashbackPercent float64 `json:"cashback_percent"`
	Benefits       []string `json:"benefits"`
}

// DefaultTierConfigs returns the default tier configuration.
func DefaultTierConfigs() map[LoyaltyTier]TierConfig {
	return map[LoyaltyTier]TierConfig{
		LoyaltyTierBronze: {
			Name:            "Bronze",
			MinPoints:       0,
			CashbackPercent: 1.0,
			Benefits:        []string{"Базовый кэшбэк 1%"},
		},
		LoyaltyTierSilver: {
			Name:            "Silver",
			MinPoints:       500,
			CashbackPercent: 2.0,
			Benefits:        []string{"Кэшбэк 2%", "Приоритетная поддержка", "Ранний доступ к акциям"},
		},
		LoyaltyTierGold: {
			Name:            "Gold",
			MinPoints:       2000,
			CashbackPercent: 3.5,
			Benefits:        []string{"Кэшбэк 3.5%", "Бесплатная доставка", "Персональный менеджер", "Эксклюзивные предложения"},
		},
		LoyaltyTierPlatinum: {
			Name:            "Platinum",
			MinPoints:       5000,
			CashbackPercent: 5.0,
			Benefits:        []string{"Кэшбэк 5%", "Бесплатная экспресс-доставка", "VIP поддержка 24/7", "Подарки к заказам", "Доступ к закрытым распродажам"},
		},
	}
}

// CustomerLoyalty represents a customer's loyalty account.
type CustomerLoyalty struct {
	gorm.Model

	CustomerID      uint         `json:"customer_id" form:"customer_id" gorm:"uniqueIndex;not null"`
	Customer        *Customer    `json:"customer,omitempty" gorm:"foreignKey:CustomerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	Points          int          `json:"points" form:"points" gorm:"default:0;index"`
	Tier            LoyaltyTier  `json:"tier" form:"tier" gorm:"size:32;default:'BRONZE';index"`
	TotalSpent      float64      `json:"total_spent" form:"total_spent" gorm:"type:decimal(14,2);default:0"`
	OrdersCount     int          `json:"orders_count" form:"orders_count" gorm:"default:0"`
	CashbackPercent float64      `json:"cashback_percent" form:"cashback_percent" gorm:"type:decimal(5,2);default:1.00"`

	// Tier progression
	NextTierAt      int          `json:"next_tier_at" form:"next_tier_at" gorm:"default:500"` // Points needed for next tier
	TierUpdatedAt   *time.Time   `json:"tier_updated_at,omitempty" gorm:"index"`

	// Referral
	ReferralCode    string       `json:"referral_code,omitempty" form:"referral_code" gorm:"size:16;uniqueIndex"`
	ReferredByID    *uint        `json:"referred_by_id,omitempty" form:"referred_by_id" gorm:"index"`
	ReferralCount   int          `json:"referral_count" form:"referral_count" gorm:"default:0"`
	ReferralEarned  float64      `json:"referral_earned" form:"referral_earned" gorm:"type:decimal(14,2);default:0"`

	Metadata        datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	Transactions    []LoyaltyTransaction `json:"-" gorm:"foreignKey:LoyaltyID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

func (l *CustomerLoyalty) BeforeCreate(tx *gorm.DB) error {
	if l.Tier == "" {
		l.Tier = LoyaltyTierBronze
	}
	if l.CashbackPercent == 0 {
		l.CashbackPercent = 1.0
	}
	if l.NextTierAt == 0 {
		l.NextTierAt = 500
	}
	if l.ReferralCode == "" {
		l.ReferralCode = uuid.New().String()[:8]
	}
	return nil
}

// LoyaltyTransactionType represents the type of loyalty transaction.
type LoyaltyTransactionType string

const (
	LoyaltyTransactionTypeEarnOrder      LoyaltyTransactionType = "EARN_ORDER"        // Начисление за заказ
	LoyaltyTransactionTypeEarnReferral   LoyaltyTransactionType = "EARN_REFERRAL"     // Реферальный бонус
	LoyaltyTransactionTypeEarnPromo      LoyaltyTransactionType = "EARN_PROMO"        // Промо начисление
	LoyaltyTransactionTypeEarnBonus      LoyaltyTransactionType = "EARN_BONUS"        // Бонус (день рождения, и т.д.)
	LoyaltyTransactionTypeEarnReview     LoyaltyTransactionType = "EARN_REVIEW"       // За отзыв
	LoyaltyTransactionTypeRedeem         LoyaltyTransactionType = "REDEEM"            // Списание (обмен на скидку/подарок)
	LoyaltyTransactionTypeExpire         LoyaltyTransactionType = "EXPIRE"            // Сгорание баллов
	LoyaltyTransactionTypeAdjustment     LoyaltyTransactionType = "ADJUSTMENT"        // Корректировка админом
	LoyaltyTransactionTypeTierBonus      LoyaltyTransactionType = "TIER_BONUS"        // Бонус за достижение тира
)

// LoyaltyTransaction represents a single loyalty points transaction.
type LoyaltyTransaction struct {
	gorm.Model

	LoyaltyID      uint                     `json:"loyalty_id" form:"loyalty_id" gorm:"index;not null"`
	Loyalty        *CustomerLoyalty         `json:"loyalty,omitempty" gorm:"foreignKey:LoyaltyID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	Type           LoyaltyTransactionType   `json:"type" form:"type" gorm:"size:32;index;not null"`
	Points         int                      `json:"points" form:"points" gorm:"not null"` // Positive for earn, negative for redeem/expire
	BalanceAfter   int                      `json:"balance_after" form:"balance_after" gorm:"not null"`

	ReferenceID    *uint                    `json:"reference_id,omitempty" form:"reference_id" gorm:"index"`
	ReferenceType  string                   `json:"reference_type,omitempty" form:"reference_type" gorm:"size:32"` // ORDER, REFERRAL, PROMO, etc.

	Description    string                   `json:"description,omitempty" form:"description" gorm:"size:500"`
	Metadata       datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	ExpiresAt      *time.Time               `json:"expires_at,omitempty" gorm:"index"` // For points with expiry
}

// GetOrCreateLoyalty retrieves the customer's loyalty account or creates a new one.
func GetOrCreateLoyalty(db *gorm.DB, customerID uint) (*CustomerLoyalty, error) {
	var loyalty CustomerLoyalty
	err := db.Where("customer_id = ?", customerID).First(&loyalty).Error
	if err == nil {
		return &loyalty, nil
	}
	if err != gorm.ErrRecordNotFound {
		return nil, err
	}
	loyalty = CustomerLoyalty{
		CustomerID:      customerID,
		Points:          0,
		Tier:            LoyaltyTierBronze,
		CashbackPercent: 1.0,
		NextTierAt:      500,
	}
	if err := db.Create(&loyalty).Error; err != nil {
		return nil, err
	}
	return &loyalty, nil
}

// EarnPoints adds points to the loyalty account.
func (l *CustomerLoyalty) EarnPoints(db *gorm.DB, points int, txType LoyaltyTransactionType, refID *uint, refType, desc string, metadata map[string]any, expiresAt *time.Time) (*LoyaltyTransaction, error) {
	if points <= 0 {
		return nil, gorm.ErrInvalidData
	}

	l.Points += points
	l.TotalSpent += float64(points) / 100 * 1000 // Rough estimate: 1 point = 10 TMT spent

	// Check for tier upgrade
	l.checkTierUpgrade()

	if err := db.Save(l).Error; err != nil {
		return nil, err
	}

	tx := &LoyaltyTransaction{
		LoyaltyID:     l.ID,
		Type:          txType,
		Points:        points,
		BalanceAfter:  l.Points,
		ReferenceID:   refID,
		ReferenceType: refType,
		Description:   desc,
		ExpiresAt:     expiresAt,
	}
	if metadata != nil {
		tx.Metadata = datatypes.NewJSONType(metadata)
	}
	if err := db.Create(tx).Error; err != nil {
		return nil, err
	}
	return tx, nil
}

// RedeemPoints spends points from the loyalty account.
func (l *CustomerLoyalty) RedeemPoints(db *gorm.DB, points int, txType LoyaltyTransactionType, refID *uint, refType, desc string, metadata map[string]any) (*LoyaltyTransaction, error) {
	if points <= 0 {
		return nil, gorm.ErrInvalidData
	}
	if l.Points < points {
		return nil, gorm.ErrInvalidData // Insufficient points
	}

	l.Points -= points
	if err := db.Save(l).Error; err != nil {
		return nil, err
	}

	tx := &LoyaltyTransaction{
		LoyaltyID:     l.ID,
		Type:          txType,
		Points:        -points,
		BalanceAfter:  l.Points,
		ReferenceID:   refID,
		ReferenceType: refType,
		Description:   desc,
	}
	if metadata != nil {
		tx.Metadata = datatypes.NewJSONType(metadata)
	}
	if err := db.Create(tx).Error; err != nil {
		return nil, err
	}
	return tx, nil
}

// AddReferralBonus adds referral bonus points.
func (l *CustomerLoyalty) AddReferralBonus(db *gorm.DB, points int, referredCustomerID uint) (*LoyaltyTransaction, error) {
	if points <= 0 {
		return nil, gorm.ErrInvalidData
	}

	l.Points += points
	l.ReferralCount++
	l.ReferralEarned += float64(points) / 100 * 1000

	l.checkTierUpgrade()

	if err := db.Save(l).Error; err != nil {
		return nil, err
	}

	metadata := map[string]any{"referred_customer_id": referredCustomerID}
	return l.EarnPoints(db, points, LoyaltyTransactionTypeEarnReferral, &referredCustomerID, "REFERRAL", "Реферальный бонус", metadata, nil)
}

// checkTierUpgrade checks and updates the customer's tier based on points.
func (l *CustomerLoyalty) checkTierUpgrade() {
	configs := DefaultTierConfigs()

	newTier := l.Tier
	nextTierAt := l.NextTierAt

	for tier, config := range configs {
		if l.Points >= config.MinPoints {
			if tier != l.Tier && config.MinPoints > configs[l.Tier].MinPoints {
				newTier = tier
			}
			// Find next tier
			for _, c := range configs {
				if c.MinPoints > l.Points && (nextTierAt == 0 || c.MinPoints < nextTierAt) {
					nextTierAt = c.MinPoints
				}
			}
		}
	}

	if newTier != l.Tier {
		l.Tier = newTier
		l.CashbackPercent = configs[newTier].CashbackPercent
		now := time.Now().UTC()
		l.TierUpdatedAt = &now

		// Award tier bonus points
		tierBonus := map[LoyaltyTier]int{
			LoyaltyTierSilver:   100,
			LoyaltyTierGold:     300,
			LoyaltyTierPlatinum: 500,
		}
		if bonus, ok := tierBonus[newTier]; ok {
			l.Points += bonus
			// Tier bonus transaction will be created by caller if needed
		}
	}

	l.NextTierAt = nextTierAt
	if nextTierAt == 0 {
		l.NextTierAt = 500 // Default
	}
}

// GetTierConfig returns the configuration for the current tier.
func (l *CustomerLoyalty) GetTierConfig() TierConfig {
	return DefaultTierConfigs()[l.Tier]
}

// GetProgressToNextTier returns progress percentage to next tier (0-100).
func (l *CustomerLoyalty) GetProgressToNextTier() float64 {
	configs := DefaultTierConfigs()
	currentConfig := configs[l.Tier]

	var nextConfig *TierConfig
	for _, config := range configs {
		if config.MinPoints > currentConfig.MinPoints {
			if nextConfig == nil || config.MinPoints < nextConfig.MinPoints {
				nextConfig = &config
			}
		}
	}

	if nextConfig == nil {
		return 100 // Max tier reached
	}

	progress := float64(l.Points-currentConfig.MinPoints) / float64(nextConfig.MinPoints-currentConfig.MinPoints) * 100
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}
	return progress
}

// GetTransactions returns paginated loyalty transaction history.
func GetLoyaltyTransactions(db *gorm.DB, loyaltyID uint, page, limit int, txType *LoyaltyTransactionType) ([]LoyaltyTransaction, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	q := db.Where("loyalty_id = ?", loyaltyID).
		Order("created_at DESC")

	if txType != nil {
		q = q.Where("type = ?", *txType)
	}

	var total int64
	if err := q.Model(&LoyaltyTransaction{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var transactions []LoyaltyTransaction
	if err := q.Limit(limit).Offset(offset).Find(&transactions).Error; err != nil {
		return nil, 0, err
	}

	return transactions, total, nil
}

// ExpireOldPoints expires points that have passed their expiry date.
// Should be run via cron job.
func ExpireOldPoints(db *gorm.DB) error {
	now := time.Now().UTC()

	var expiredTxns []LoyaltyTransaction
	if err := db.Where("expires_at IS NOT NULL AND expires_at < ? AND points > 0", now).Find(&expiredTxns).Error; err != nil {
		return err
	}

	for _, tx := range expiredTxns {
		var loyalty CustomerLoyalty
		if err := db.First(&loyalty, tx.LoyaltyID).Error; err != nil {
			continue
		}

		if loyalty.Points < tx.Points {
			continue // Already partially spent
		}

		loyalty.Points -= tx.Points
		loyalty.checkTierUpgrade()
		if err := db.Save(&loyalty).Error; err != nil {
			continue
		}

		// Create expiry transaction
		expiryTx := &LoyaltyTransaction{
			LoyaltyID:     loyalty.ID,
			Type:          LoyaltyTransactionTypeExpire,
			Points:        -tx.Points,
			BalanceAfter:  loyalty.Points,
			ReferenceID:   tx.ReferenceID,
			ReferenceType: tx.ReferenceType,
			Description:   "Сгорание баллов (истек срок действия)",
			Metadata:      datatypes.NewJSONType(map[string]any{"original_txn_id": tx.ID}),
		}
		db.Create(expiryTx)
	}

	return nil
}