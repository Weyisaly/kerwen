package handlers

import (
	"caravan/pkg/database"
	"caravan/pkg/middleware"
	"caravan/pkg/models/users"
	"caravan/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== LOYALTY ====================

// GetLoyalty returns the customer's loyalty account.
func GetLoyalty(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	loyalty, err := users.GetOrCreateLoyalty(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	config := loyalty.GetTierConfig()
	progress := loyalty.GetProgressToNextTier()

	c.JSON(http.StatusOK, gin.H{
		"loyalty": loyaltyToResponse(loyalty, config, progress),
	})
}

// GetLoyaltyTransactions returns paginated loyalty transaction history.
func GetLoyaltyTransactions(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	loyalty, err := users.GetOrCreateLoyalty(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	txTypeStr := c.Query("type")

	var txType *users.LoyaltyTransactionType
	if txTypeStr != "" {
		t := users.LoyaltyTransactionType(txTypeStr)
		txType = &t
	}

	transactions, total, err := users.GetLoyaltyTransactions(database.DB, loyalty.ID, page, limit, txType)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": loyaltyTransactionsToResponse(transactions),
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// RedeemLoyaltyPoints redeems points for a reward.
func RedeemLoyaltyPoints(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		Points       int    `json:"points" binding:"required,gt=0"`
		RewardType   string `json:"reward_type" binding:"required"` // DISCOUNT, PRODUCT, SHIPPING
		RewardValue  string `json:"reward_value"`                   // Discount code, product ID, etc.
		Description  string `json:"description"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	loyalty, err := users.GetOrCreateLoyalty(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	if loyalty.Points < req.Points {
		c.JSON(http.StatusBadRequest, gin.H{"error": "insufficient points"})
		return
	}

	// Validate reward type
	validRewards := map[string]bool{
		"DISCOUNT":    true,
		"PRODUCT":     true,
		"SHIPPING":    true,
		"GIFT_CARD":   true,
	}
	if !validRewards[req.RewardType] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid reward type"})
		return
	}

	// TODO: Implement actual reward redemption logic
	// For now, just deduct points
	tx, err := loyalty.RedeemPoints(database.DB, req.Points, users.LoyaltyTransactionTypeRedeem, nil, "REWARD", "Redeemed for "+req.RewardType+": "+req.RewardValue, map[string]any{
		"reward_type":  req.RewardType,
		"reward_value": req.RewardValue,
	})
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":  "points redeemed successfully",
		"loyalty":  loyaltyToResponse(loyalty, loyalty.GetTierConfig(), loyalty.GetProgressToNextTier()),
		"transaction": loyaltyTransactionToResponse(tx),
	})
}

// GetLoyaltyTiers returns all available loyalty tiers.
func GetLoyaltyTiers(c *gin.Context) {
	tiers := users.DefaultTierConfigs()
	result := make([]gin.H, 0, len(tiers))

	// Order tiers by min points
	tierOrder := []users.LoyaltyTier{
		users.LoyaltyTierBronze,
		users.LoyaltyTierSilver,
		users.LoyaltyTierGold,
		users.LoyaltyTierPlatinum,
	}

	for _, tier := range tierOrder {
		config := tiers[tier]
		result = append(result, gin.H{
			"tier":              string(tier),
			"name":              config.Name,
			"min_points":        config.MinPoints,
			"cashback_percent":  config.CashbackPercent,
			"benefits":          config.Benefits,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// GetLoyaltyProgress returns progress to next tier.
func GetLoyaltyProgress(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	loyalty, err := users.GetOrCreateLoyalty(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	config := loyalty.GetTierConfig()
	progress := loyalty.GetProgressToNextTier()

	c.JSON(http.StatusOK, gin.H{
		"current_tier":        string(loyalty.Tier),
		"current_points":      loyalty.Points,
		"cashback_percent":    loyalty.CashbackPercent,
		"progress_percent":    progress,
		"next_tier_at":        loyalty.NextTierAt,
		"tier_benefits":       config.Benefits,
	})
}

// ==================== REFERRAL ====================

// GetReferralInfo returns the customer's referral code and stats.
func GetReferralInfo(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	stats, err := users.GetReferralStats(database.DB, customerID)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	config := users.DefaultReferralConfig()
	stats["config"] = gin.H{
		"referrer_points_per_referral": config.ReferrerPointsPerReferral,
		"referred_points_on_signup":    config.ReferredPointsOnSignup,
		"referred_discount_first_order": config.ReferredDiscountFirstOrder,
		"min_order_amount":             config.MinOrderAmount,
		"referral_validity_days":       config.ReferralValidityDays,
	}

	c.JSON(http.StatusOK, gin.H{"data": stats})
}

// GetReferralHistory returns paginated referral history.
func GetReferralHistory(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	referrals, total, err := users.GetReferralHistory(database.DB, customerID, page, limit)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(referrals))
	for _, r := range referrals {
		items = append(items, referralToResponse(r))
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// ApplyReferralCode applies a referral code during signup (called from auth).
func ApplyReferralCode(c *gin.Context) {
	// This is typically called during OTP verification/signup
	// The customer_auth.go handler already handles this
	// This endpoint is for manual application if needed
	customerID := middleware.GetUserID(c)

	var req struct {
		ReferralCode string `json:"referral_code" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Find referrer by code
	var referrer users.Customer
	if err := database.DB.Where("referral_code = ?", strings.ToUpper(req.ReferralCode)).First(&referrer).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "invalid referral code"})
		return
	}

	if referrer.ID == customerID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot use own referral code"})
		return
	}

	// Check if already referred
	var existing users.CustomerReferral
	if err := database.DB.Where("referred_id = ?", customerID).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "referral code already applied"})
		return
	}

	config := users.DefaultReferralConfig()
	referral, err := users.CreateReferral(database.DB, referrer.ID, customerID, req.ReferralCode, config)
	if err != nil {
		if errors.Is(err, gorm.ErrInvalidData) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "referrer has reached max referrals"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":  "referral code applied successfully",
		"referral": referralToResponse(*referral),
	})
}

// GetReferredBy returns who referred this customer.
func GetReferredBy(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	referral, err := users.GetReferredBy(database.DB, customerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not referred by anyone"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": referralToResponse(*referral)})
}

// ==================== RESPONSE HELPERS ====================

func loyaltyToResponse(l *users.CustomerLoyalty, config users.TierConfig, progress float64) gin.H {
	return gin.H{
		"id":                  l.ID,
		"points":              l.Points,
		"tier":                string(l.Tier),
		"tier_name":           config.Name,
		"cashback_percent":    l.CashbackPercent,
		"total_spent":         l.TotalSpent,
		"orders_count":        l.OrdersCount,
		"progress_percent":    progress,
		"next_tier_at":        l.NextTierAt,
		"tier_benefits":       config.Benefits,
		"referral_code":       l.ReferralCode,
		"referral_count":      l.ReferralCount,
		"referral_earned":     l.ReferralEarned,
		"tier_updated_at":     l.TierUpdatedAt,
		"created_at":          l.CreatedAt,
	}
}

func loyaltyTransactionToResponse(t *users.LoyaltyTransaction) gin.H {
	return gin.H{
		"id":               t.ID,
		"type":             string(t.Type),
		"points":           t.Points,
		"balance_after":    t.BalanceAfter,
		"reference_id":     t.ReferenceID,
		"reference_type":   t.ReferenceType,
		"description":      t.Description,
		"expires_at":       t.ExpiresAt,
		"created_at":       t.CreatedAt,
	}
}

func referralToResponse(r users.CustomerReferral) gin.H {
	referredName := ""
	referredPhone := ""
	if r.Referred != nil {
		referredName = r.Referred.FullName()
		referredPhone = r.Referred.Phone
	}

	return gin.H{
		"id":                      r.ID,
		"referral_code":           r.ReferralCode,
		"status":                  string(r.Status),
		"referred_name":           referredName,
		"referred_phone":          referredPhone,
		"referred_orders_count":   r.ReferredOrdersCount,
		"referred_total_spent":    r.ReferredTotalSpent,
		"min_order_amount":        r.MinOrderAmount,
		"required_orders":         r.RequiredOrders,
		"referrer_reward_points":  r.ReferrerRewardPoints,
		"referrer_reward_amount":  r.ReferrerRewardAmount,
		"referred_reward_points":  r.ReferredRewardPoints,
		"referred_reward_amount":  r.ReferredRewardAmount,
		"qualified_at":            r.QualifiedAt,
		"rewarded_at":             r.RewardedAt,
		"expires_at":              r.ExpiresAt,
		"created_at":              r.CreatedAt,
	}
}

func loyaltyTransactionsToResponse(txns []users.LoyaltyTransaction) []gin.H {
	result := make([]gin.H, 0, len(txns))
	for _, t := range txns {
		result = append(result, loyaltyTransactionToResponse(&t))
	}
	return result
}