package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/ads"
	"caravan/shared/pkg/models/feedback"
	"caravan/shared/pkg/models/finance"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/notifications"
	"caravan/shared/pkg/models/subscriptions"
	"caravan/shared/pkg/models/system"
	"caravan/shared/pkg/models/users"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// GetSubscriptionOverview returns analytics for business subscriptions and delivery_agent agent subscriptions.
func GetSubscriptionOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	targetCurrency := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("currency_code", defaultDashboardCurrency)))
	var rates []location.CurrencyRate
	_ = database.DB.Where("is_active = ?", true).Find(&rates).Error
	conv := newCurrencyConverter(targetCurrency, rates)

	nearDays, _ := strconv.Atoi(c.DefaultQuery("near_expiry_days", "14"))
	if nearDays < 1 || nearDays > 365 {
		nearDays = 14
	}
	now := time.Now().UTC()
	nearDeadline := now.AddDate(0, 0, nearDays)

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}

	var bizPlansCount, bizNearExpiry int64
	_ = database.DB.Model(&subscriptions.SubscriptionPlan{}).Count(&bizPlansCount).Error
	_ = database.DB.Model(&subscriptions.BusinessSubscription{}).
		Where("status = ? AND end_date >= ? AND end_date <= ?", subscriptions.StatusActive, now, nearDeadline).
		Count(&bizNearExpiry).Error

	var bizByStatus []kvCount
	_ = database.DB.Model(&subscriptions.BusinessSubscription{}).
		Select("status AS key, COUNT(*) AS count").Group("status").Order("count DESC").Scan(&bizByStatus).Error

	type invBucket struct {
		CurrencyCode string
		Status       string
		Count        int64
		Amount       float64
	}
	var bizInvBuckets, daInvBuckets []invBucket
	_ = database.DB.Model(&subscriptions.SubscriptionInvoice{}).
		Select("COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code, status, COUNT(*) AS count, COALESCE(SUM(amount), 0) AS amount").
		Group("COALESCE(NULLIF(currency_code, ''), 'TMT'), status").Scan(&bizInvBuckets).Error

	var bizPaidRev, bizPendingRev float64
	var bizPaidCount int64
	for _, b := range bizInvBuckets {
		amt := conv.convert(b.Amount, b.CurrencyCode)
		if b.Status == string(subscriptions.InvoicePaid) {
			bizPaidRev += amt
			bizPaidCount += b.Count
		} else if b.Status == string(subscriptions.InvoicePending) {
			bizPendingRev += amt
		}
	}

	var daPlansCount int64
	_ = database.DB.Model(&subscriptions.DeliveryAgentSubscriptionPlan{}).Count(&daPlansCount).Error
	var daByPlanType, daByStatus []kvCount
	_ = database.DB.Model(&subscriptions.DeliveryAgentSubscription{}).
		Select("plan_type AS key, COUNT(*) AS count").Group("plan_type").Order("count DESC").Scan(&daByPlanType).Error
	_ = database.DB.Model(&subscriptions.DeliveryAgentSubscription{}).
		Select("status AS key, COUNT(*) AS count").Group("status").Order("count DESC").Scan(&daByStatus).Error

	_ = database.DB.Model(&subscriptions.DeliveryAgentSubscriptionInvoice{}).
		Select("COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code, status, COUNT(*) AS count, COALESCE(SUM(amount), 0) AS amount").
		Group("COALESCE(NULLIF(currency_code, ''), 'TMT'), status").Scan(&daInvBuckets).Error

	var daPaidRev float64
	var daPaidCount int64
	for _, b := range daInvBuckets {
		if b.Status == string(subscriptions.InvoicePaid) {
			daPaidRev += conv.convert(b.Amount, b.CurrencyCode)
			daPaidCount += b.Count
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"currency_code": conv.target,
		"business_subscriptions": gin.H{
			"plans_count":       bizPlansCount,
			"near_expiry_count": bizNearExpiry,
			"by_status":         bizByStatus,
			"paid_invoices":     bizPaidCount,
			"paid_revenue":      round2(bizPaidRev),
			"pending_revenue":   round2(bizPendingRev),
		},
		"delivery_agent_subscriptions": gin.H{
			"plans_count":   daPlansCount,
			"by_plan_type":  daByPlanType,
			"by_status":     daByStatus,
			"paid_invoices": daPaidCount,
			"paid_revenue":  round2(daPaidRev),
		},
	})
}

// GetAdOverview returns analytics for advertisements, placements, budgets, spend, and engagement.
func GetAdOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	targetCurrency := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("currency_code", defaultDashboardCurrency)))
	var rates []location.CurrencyRate
	_ = database.DB.Where("is_active = ?", true).Find(&rates).Error
	conv := newCurrencyConverter(targetCurrency, rates)

	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit < 1 || limit > 50 {
		limit = 10
	}

	var placementsCount int64
	_ = database.DB.Model(&ads.AdPlacement{}).Count(&placementsCount).Error

	var counts struct {
		TotalCampaigns  int64 `json:"total_campaigns"`
		ActiveCampaigns int64 `json:"active_campaigns"`
		RewardedCount   int64 `json:"rewarded_campaigns_count"`
		Impressions     int64 `json:"impressions_count"`
		Clicks          int64 `json:"clicks_count"`
		Views           int64 `json:"views_count"`
		RewardsClaimed  int64 `json:"rewards_claimed_count"`
	}
	_ = database.DB.Model(&ads.Advertisement{}).Select(`
		COUNT(*) AS total_campaigns,
		COALESCE(SUM(CASE WHEN status = 'ACTIVE' AND is_active = true THEN 1 ELSE 0 END), 0) AS active_campaigns,
		COALESCE(SUM(CASE WHEN is_rewarded = true THEN 1 ELSE 0 END), 0) AS rewarded_count,
		COALESCE(SUM(impressions_count), 0) AS impressions,
		COALESCE(SUM(clicks_count), 0) AS clicks,
		COALESCE(SUM(views_count), 0) AS views,
		COALESCE(SUM(rewards_claimed_count), 0) AS rewards_claimed
	`).Scan(&counts).Error

	ctr := 0.0
	if counts.Impressions > 0 {
		ctr = round2(float64(counts.Clicks) / float64(counts.Impressions) * 100.0)
	}

	type adFinBucket struct {
		CurrencyCode string
		Budget       float64
		Spent        float64
	}
	var finBuckets []adFinBucket
	_ = database.DB.Model(&ads.Advertisement{}).
		Select("COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code, COALESCE(SUM(total_budget), 0) AS budget, COALESCE(SUM(spent_amount), 0) AS spent").
		Group("COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&finBuckets).Error
	var totalBudget, totalSpent float64
	for _, b := range finBuckets {
		totalBudget += conv.convert(b.Budget, b.CurrencyCode)
		totalSpent += conv.convert(b.Spent, b.CurrencyCode)
	}

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var byStatus, byFormat, byMediaType, byPricing, interactionsByType []kvCount
	_ = database.DB.Model(&ads.Advertisement{}).Select("status AS key, COUNT(*) AS count").Group("status").Order("count DESC").Scan(&byStatus).Error
	_ = database.DB.Model(&ads.Advertisement{}).Select("format AS key, COUNT(*) AS count").Group("format").Order("count DESC").Scan(&byFormat).Error
	_ = database.DB.Model(&ads.Advertisement{}).Select("media_type AS key, COUNT(*) AS count").Group("media_type").Order("count DESC").Scan(&byMediaType).Error
	_ = database.DB.Model(&ads.Advertisement{}).Select("pricing_model AS key, COUNT(*) AS count").Group("pricing_model").Order("count DESC").Scan(&byPricing).Error
	_ = database.DB.Model(&ads.AdInteraction{}).Select("type AS key, COUNT(*) AS count").Group("type").Order("count DESC").Scan(&interactionsByType).Error

	type topAd struct {
		ID          uint    `json:"id"`
		Code        string  `json:"code"`
		Title       string  `json:"title"`
		Format      string  `json:"format"`
		SpentAmount float64 `json:"spent_amount"`
		Impressions int64   `json:"impressions_count"`
		Clicks      int64   `json:"clicks_count"`
	}
	var topAds []topAd
	_ = database.DB.Model(&ads.Advertisement{}).
		Select("id, code, title, format, spent_amount, impressions_count, clicks_count").
		Order("clicks_count DESC, impressions_count DESC").Limit(limit).Scan(&topAds).Error

	c.JSON(http.StatusOK, gin.H{
		"currency_code":    conv.target,
		"placements_count": placementsCount,
		"counts":           counts,
		"ctr_percent":      ctr,
		"financials": gin.H{
			"total_budget": round2(totalBudget),
			"spent_amount": round2(totalSpent),
		},
		"by_status":            byStatus,
		"by_format":            byFormat,
		"by_media_type":        byMediaType,
		"by_pricing_model":     byPricing,
		"interactions_by_type": interactionsByType,
		"top_ads":              topAds,
	})
}

// GetFeedbackOverview returns analytics for customer reviews and platform feedback tickets.
func GetFeedbackOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	var reviewCounts struct {
		TotalReviews     int64   `json:"total_reviews"`
		ApprovedCount    int64   `json:"approved_count"`
		HiddenCount      int64   `json:"hidden_count"`
		VerifiedPurchase int64   `json:"verified_purchase_count"`
		AverageRating    float64 `json:"average_rating"`
	}
	_ = database.DB.Model(&feedback.Review{}).Select(`
		COUNT(*) AS total_reviews,
		COALESCE(SUM(CASE WHEN is_approved = true THEN 1 ELSE 0 END), 0) AS approved_count,
		COALESCE(SUM(CASE WHEN is_hidden = true THEN 1 ELSE 0 END), 0) AS hidden_count,
		COALESCE(SUM(CASE WHEN is_verified_purchase = true THEN 1 ELSE 0 END), 0) AS verified_purchase,
		COALESCE(AVG(rating), 0) AS average_rating
	`).Scan(&reviewCounts).Error
	reviewCounts.AverageRating = round2(reviewCounts.AverageRating)

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var reviewsByTarget, pfByType, pfByStatus, pfByUserType []kvCount
	_ = database.DB.Model(&feedback.Review{}).Select("target_type AS key, COUNT(*) AS count").Group("target_type").Order("count DESC").Scan(&reviewsByTarget).Error

	var rawRatings []businessRatingBucket
	_ = database.DB.Model(&feedback.Review{}).
		Select(`CASE WHEN rating < 2 THEN 1 WHEN rating < 3 THEN 2 WHEN rating < 4 THEN 3 WHEN rating < 5 THEN 4 ELSE 5 END AS stars, COUNT(*) AS count`).
		Group("stars").Scan(&rawRatings).Error
	ratingMap := make(map[int]int64, 5)
	for _, r := range rawRatings {
		ratingMap[r.Stars] = r.Count
	}
	reviewsByRating := make([]businessRatingBucket, 0, 5)
	for s := 1; s <= 5; s++ {
		reviewsByRating = append(reviewsByRating, businessRatingBucket{Stars: s, Count: ratingMap[s]})
	}

	var pfTotal int64
	var pfAvgRating float64
	_ = database.DB.Model(&feedback.PlatformFeedback{}).Select("COUNT(*), COALESCE(AVG(rating), 0)").Row().Scan(&pfTotal, &pfAvgRating)
	_ = database.DB.Model(&feedback.PlatformFeedback{}).Select("type AS key, COUNT(*) AS count").Group("type").Order("count DESC").Scan(&pfByType).Error
	_ = database.DB.Model(&feedback.PlatformFeedback{}).Select("status AS key, COUNT(*) AS count").Group("status").Order("count DESC").Scan(&pfByStatus).Error
	_ = database.DB.Model(&feedback.PlatformFeedback{}).Select("user_type AS key, COUNT(*) AS count").Group("user_type").Order("count DESC").Scan(&pfByUserType).Error

	c.JSON(http.StatusOK, gin.H{
		"reviews": gin.H{
			"counts":         reviewCounts,
			"by_target_type": reviewsByTarget,
			"by_rating":      reviewsByRating,
		},
		"platform_feedback": gin.H{
			"total":          pfTotal,
			"average_rating": round2(pfAvgRating),
			"by_type":        pfByType,
			"by_status":      pfByStatus,
			"by_user_type":   pfByUserType,
		},
	})
}

// GetFinanceB2BOverview returns analytics for B2B credit agreements, RFQs, offers, and wholesale carts.
func GetFinanceB2BOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	targetCurrency := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("currency_code", defaultDashboardCurrency)))
	var rates []location.CurrencyRate
	_ = database.DB.Where("is_active = ?", true).Find(&rates).Error
	conv := newCurrencyConverter(targetCurrency, rates)

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var byStatus []kvCount
	_ = database.DB.Model(&finance.B2BCreditAgreement{}).Select("status AS key, COUNT(*) AS count").Group("status").Order("count DESC").Scan(&byStatus).Error

	type creditBucket struct {
		Currency    string
		Total       int64
		Active      int64
		CreditLimit float64
		UsedCredit  float64
	}
	var buckets []creditBucket
	_ = database.DB.Model(&finance.B2BCreditAgreement{}).Select(`
		COALESCE(NULLIF(currency, ''), 'TMT') AS currency,
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN status = 'ACTIVE' AND is_active = true THEN 1 ELSE 0 END), 0) AS active,
		COALESCE(SUM(credit_limit), 0) AS credit_limit,
		COALESCE(SUM(used_credit), 0) AS used_credit
	`).Group("COALESCE(NULLIF(currency, ''), 'TMT')").Scan(&buckets).Error

	var totalAgreements, activeAgreements int64
	var totalLimit, totalUsed float64
	for _, b := range buckets {
		totalAgreements += b.Total
		activeAgreements += b.Active
		totalLimit += conv.convert(b.CreditLimit, b.Currency)
		totalUsed += conv.convert(b.UsedCredit, b.Currency)
	}

	var cartItems, rfqsTotal, offersTotal int64
	var rfqByStatus, offerByStatus []kvCount
	_ = database.DB.Model(&users.B2BCartItem{}).Count(&cartItems).Error
	_ = database.DB.Model(&users.B2BRFQ{}).Count(&rfqsTotal).Error
	_ = database.DB.Model(&users.B2BOffer{}).Count(&offersTotal).Error
	_ = database.DB.Model(&users.B2BRFQ{}).Select("status AS key, COUNT(*) AS count").Group("status").Scan(&rfqByStatus).Error
	_ = database.DB.Model(&users.B2BOffer{}).Select("status AS key, COUNT(*) AS count").Group("status").Scan(&offerByStatus).Error

	c.JSON(http.StatusOK, gin.H{
		"currency_code": conv.target,
		"credit_agreements": gin.H{
			"total":            totalAgreements,
			"active":           activeAgreements,
			"total_limit":      round2(totalLimit),
			"total_used":       round2(totalUsed),
			"available_credit": round2(totalLimit - totalUsed),
			"by_status":        byStatus,
		},
		"b2b_trading": gin.H{
			"cart_items_count": cartItems,
			"rfqs_total":       rfqsTotal,
			"rfqs_by_status":   rfqByStatus,
			"offers_total":     offersTotal,
			"offers_by_status": offerByStatus,
		},
	})
}

// GetLocationOverview returns counts across all geographic hierarchy tables and currencies/rates.
func GetLocationOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	var countries, states, cities, districts, villages, streets, locations, currencies, activeRates, totalRates int64
	_ = database.DB.Model(&location.Country{}).Count(&countries).Error
	_ = database.DB.Model(&location.State{}).Count(&states).Error
	_ = database.DB.Model(&location.City{}).Count(&cities).Error
	_ = database.DB.Model(&location.District{}).Count(&districts).Error
	_ = database.DB.Model(&location.Village{}).Count(&villages).Error
	_ = database.DB.Model(&location.Street{}).Count(&streets).Error
	_ = database.DB.Model(&location.Location{}).Count(&locations).Error
	_ = database.DB.Model(&location.Currency{}).Count(&currencies).Error
	_ = database.DB.Model(&location.CurrencyRate{}).Count(&totalRates).Error
	_ = database.DB.Model(&location.CurrencyRate{}).Where("is_active = ?", true).Count(&activeRates).Error

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var villagesByType []kvCount
	_ = database.DB.Model(&location.Village{}).Select("type AS key, COUNT(*) AS count").Group("type").Scan(&villagesByType).Error

	c.JSON(http.StatusOK, gin.H{
		"counts": gin.H{
			"countries":             countries,
			"states":                states,
			"cities":                cities,
			"districts":             districts,
			"villages":              villages,
			"streets":               streets,
			"locations":             locations,
			"currencies":            currencies,
			"currency_rates_total":  totalRates,
			"currency_rates_active": activeRates,
		},
		"villages_by_type": villagesByType,
	})
}

// GetNotificationOverview returns analytics for notifications, channels, categories, and merchant broadcasts.
func GetNotificationOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	var counts struct {
		Total  int64 `json:"total_notifications"`
		Sent   int64 `json:"sent_count"`
		Unsent int64 `json:"unsent_count"`
		Read   int64 `json:"read_count"`
		Unread int64 `json:"unread_count"`
	}
	_ = database.DB.Model(&notifications.Notification{}).Select(`
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN is_sent = true THEN 1 ELSE 0 END), 0) AS sent,
		COALESCE(SUM(CASE WHEN is_sent = false THEN 1 ELSE 0 END), 0) AS unsent,
		COALESCE(SUM(CASE WHEN is_read = true THEN 1 ELSE 0 END), 0) AS read,
		COALESCE(SUM(CASE WHEN is_read = false THEN 1 ELSE 0 END), 0) AS unread
	`).Scan(&counts).Error

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var byChannel, byCategory, byRecipient []kvCount
	_ = database.DB.Model(&notifications.Notification{}).Select("channel AS key, COUNT(*) AS count").Group("channel").Order("count DESC").Scan(&byChannel).Error
	_ = database.DB.Model(&notifications.Notification{}).Select("category AS key, COUNT(*) AS count").Group("category").Order("count DESC").Scan(&byCategory).Error
	_ = database.DB.Model(&notifications.Notification{}).Select("recipient_type AS key, COUNT(*) AS count").Group("recipient_type").Order("count DESC").Scan(&byRecipient).Error

	var prefsCount, broadcastsCount, broadcastSentTotal int64
	_ = database.DB.Model(&notifications.NotificationPreference{}).Count(&prefsCount).Error
	_ = database.DB.Model(&users.MerchantBroadcast{}).Select("COUNT(*), COALESCE(SUM(sent_count), 0)").Row().Scan(&broadcastsCount, &broadcastSentTotal)

	c.JSON(http.StatusOK, gin.H{
		"counts":            counts,
		"by_channel":        byChannel,
		"by_category":       byCategory,
		"by_recipient_type": byRecipient,
		"preferences_count": prefsCount,
		"merchant_broadcasts": gin.H{
			"total_broadcasts": broadcastsCount,
			"total_recipients": broadcastSentTotal,
		},
	})
}

// GetSystemOverview returns analytics for HTTP activity audit logs and active OTP records.
func GetSystemOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	now := time.Now().UTC()
	var logCounts struct {
		TotalRequests int64   `json:"total_requests"`
		Success2xx    int64   `json:"success_2xx"`
		ClientErr4xx  int64   `json:"client_error_4xx"`
		ServerErr5xx  int64   `json:"server_error_5xx"`
		AvgLatencyMS  float64 `json:"avg_latency_ms"`
	}
	_ = database.DB.Model(&system.ActivityLog{}).Select(`
		COUNT(*) AS total_requests,
		COALESCE(SUM(CASE WHEN response_status >= 200 AND response_status < 300 THEN 1 ELSE 0 END), 0) AS success2xx,
		COALESCE(SUM(CASE WHEN response_status >= 400 AND response_status < 500 THEN 1 ELSE 0 END), 0) AS client_err4xx,
		COALESCE(SUM(CASE WHEN response_status >= 500 THEN 1 ELSE 0 END), 0) AS server_err5xx,
		COALESCE(AVG(latency_ms), 0) AS avg_latency_ms
	`).Scan(&logCounts).Error
	logCounts.AvgLatencyMS = round2(logCounts.AvgLatencyMS)

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var byMethod, byUserRole, topPaths []kvCount
	_ = database.DB.Model(&system.ActivityLog{}).Select("method AS key, COUNT(*) AS count").Group("method").Order("count DESC").Scan(&byMethod).Error
	_ = database.DB.Model(&system.ActivityLog{}).Select("COALESCE(NULLIF(user_role, ''), 'guest') AS key, COUNT(*) AS count").Group("key").Order("count DESC").Scan(&byUserRole).Error
	_ = database.DB.Model(&system.ActivityLog{}).Select("path AS key, COUNT(*) AS count").Group("path").Order("count DESC").Limit(10).Scan(&topPaths).Error

	var otpTotal, otpValid, otpExpired int64
	_ = database.DB.Model(&system.ActiveOTP{}).Count(&otpTotal).Error
	_ = database.DB.Model(&system.ActiveOTP{}).Where("expires_at > ?", now).Count(&otpValid).Error
	otpExpired = otpTotal - otpValid

	var otpByPurpose []kvCount
	_ = database.DB.Model(&system.ActiveOTP{}).Select("purpose AS key, COUNT(*) AS count").Group("purpose").Order("count DESC").Scan(&otpByPurpose).Error

	c.JSON(http.StatusOK, gin.H{
		"activity_logs": gin.H{
			"counts":       logCounts,
			"by_method":    byMethod,
			"by_user_role": byUserRole,
			"top_paths":    topPaths,
		},
		"active_otps": gin.H{
			"total":      otpTotal,
			"valid":      otpValid,
			"expired":    otpExpired,
			"by_purpose": otpByPurpose,
		},
	})
}
