package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/subscriptions"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type businessCoreCounts struct {
	TotalBusinesses    int64 `json:"total_businesses"`
	VerifiedCount      int64 `json:"verified_count"`
	UnverifiedCount    int64 `json:"unverified_count"`
	B2BCount           int64 `json:"b2b_count"`
	NonB2BCount        int64 `json:"non_b2b_count"`
	LogisticsCount     int64 `json:"logistics_count"`
	DeliveryEnabled    int64 `json:"delivery_enabled_count"`
	OpenCount          int64 `json:"open_count"`
	BusyCount          int64 `json:"busy_count"`
	WithAPIKeyCount    int64 `json:"with_api_key_count"`
	WithoutAPIKeyCount int64 `json:"without_api_key_count"`
	ExpiredCount       int64 `json:"expired_count"`
	NearExpiryCount    int64 `json:"near_expiry_count"`
}

type businessCountryCount struct {
	CountryID   *uint  `json:"country_id"`
	CountryCode string `json:"country_code"`
	CountryName string `json:"country_name"`
	Count       int64  `json:"count"`
}

type businessStateCount struct {
	StateID   *uint  `json:"state_id"`
	StateCode string `json:"state_code"`
	StateName string `json:"state_name"`
	Count     int64  `json:"count"`
}

type businessCityCount struct {
	CityID     *uint  `json:"city_id"`
	PostalCode string `json:"postal_code"`
	CityName   string `json:"city_name"`
	Count      int64  `json:"count"`
}

type businessTaxonomyCount struct {
	ID    *uint  `json:"id"`
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

type businessStatusCount struct {
	Status string `json:"status"`
	Count  int64  `json:"count"`
}

type businessPlanCount struct {
	PlanID            uint   `json:"plan_id"`
	PlanCode          string `json:"plan_code"`
	PlanName          string `json:"plan_name"`
	ActiveBusinesses  int64  `json:"active_businesses"`
	TotalSubscription int64  `json:"total_subscriptions"`
}

type businessRatingBucket struct {
	Stars int   `json:"stars"` // 1..5 (0 = unrated)
	Count int64 `json:"count"`
}

type businessClaimsStats struct {
	TotalClaims        int64   `json:"total_claims"`
	OpenClaims         int64   `json:"open_claims"`
	ApprovedClaims     int64   `json:"approved_claims"`
	RejectedClaims     int64   `json:"rejected_claims"`
	TotalClaimsAmount  float64 `json:"total_claims_amount"`
	ApprovedClaimValue float64 `json:"approved_claims_amount"`
}

type rankedBusinessItem struct {
	ID             uint      `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Logo           string    `json:"logo"`
	Status         string    `json:"status"`
	Rating         float64   `json:"rating"`
	ReviewCount    int       `json:"review_count"`
	OrdersCount    int64     `json:"orders_count,omitempty"`
	TotalRevenue   float64   `json:"total_revenue,omitempty"`
	ClaimsCount    int64     `json:"claims_count,omitempty"`
	LowRatingCount int64     `json:"low_rating_reviews_count,omitempty"`
	ExpireDate     time.Time `json:"expire_date,omitempty"`
	IsVerified     bool      `json:"is_verified"`
}

// GetBusinessOverview returns a comprehensive analytics overview of BusinessAccount records.
//
// Query params:
//   - country_code: scopes businesses, states, and cities to the selected country
//   - state_code: scopes businesses and cities to the selected state
//   - city_code: scopes businesses to the selected city
//   - currency_code (default TMT): target currency for subscription earnings & claim values
//   - near_expiry_days (default 14): window in days for near-expiry businesses
//   - limit (default 10, max 50): number of items in top_hated / top_popular / expiry lists
func GetBusinessOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	targetCurrency := strings.ToUpper(strings.TrimSpace(c.Query("currency_code")))
	if targetCurrency == "" {
		targetCurrency = defaultDashboardCurrency
	}

	var rates []location.CurrencyRate
	if err := database.DB.Where("is_active = ?", true).Find(&rates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	conv := newCurrencyConverter(targetCurrency, rates)

	nearDays, _ := strconv.Atoi(c.DefaultQuery("near_expiry_days", "14"))
	if nearDays < 1 || nearDays > 365 {
		nearDays = 14
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit < 1 || limit > 50 {
		limit = 10
	}

	now := time.Now().UTC()
	nearDeadline := now.AddDate(0, 0, nearDays)
	zeroSentinel := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)

	baseBiz := func() *gorm.DB {
		q := database.DB.Model(&users.BusinessAccount{})
		if geo.CountryID != nil {
			q = q.Where("business_accounts.country_id = ?", *geo.CountryID)
		}
		if geo.StateID != nil {
			q = q.Where("business_accounts.state_id = ?", *geo.StateID)
		}
		if geo.CityID != nil {
			q = q.Where("business_accounts.city_id = ?", *geo.CityID)
		}
		return q
	}

	// 1. Core Boolean, Expiry & API Key Counts
	var core businessCoreCounts
	if err := baseBiz().Select(`
		COUNT(*) AS total_businesses,
		COALESCE(SUM(CASE WHEN is_verified = true THEN 1 ELSE 0 END), 0) AS verified_count,
		COALESCE(SUM(CASE WHEN is_verified = false THEN 1 ELSE 0 END), 0) AS unverified_count,
		COALESCE(SUM(CASE WHEN b2b = true THEN 1 ELSE 0 END), 0) AS b2b_count,
		COALESCE(SUM(CASE WHEN b2b = false THEN 1 ELSE 0 END), 0) AS non_b2b_count,
		COALESCE(SUM(CASE WHEN is_logistics = true THEN 1 ELSE 0 END), 0) AS logistics_count,
		COALESCE(SUM(CASE WHEN delivery_agent = true THEN 1 ELSE 0 END), 0) AS delivery_enabled,
		COALESCE(SUM(CASE WHEN is_open = true THEN 1 ELSE 0 END), 0) AS open_count,
		COALESCE(SUM(CASE WHEN is_busy = true THEN 1 ELSE 0 END), 0) AS busy_count,
		COALESCE(SUM(CASE WHEN EXISTS (
			SELECT 1 FROM api_keys
			WHERE api_keys.business_id = business_accounts.id
				AND api_keys.deleted_at IS NULL
				AND api_keys.is_active = true
				AND api_keys.revoked_at IS NULL
				AND (api_keys.expires_at IS NULL OR api_keys.expires_at > ?)
		) THEN 1 ELSE 0 END), 0) AS with_api_key_count,
		COALESCE(SUM(CASE WHEN expire_date > ? AND expire_date < ? THEN 1 ELSE 0 END), 0) AS expired_count,
		COALESCE(SUM(CASE WHEN expire_date >= ? AND expire_date <= ? THEN 1 ELSE 0 END), 0) AS near_expiry_count
	`, now, zeroSentinel, now, now, nearDeadline).Scan(&core).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	core.WithoutAPIKeyCount = core.TotalBusinesses - core.WithAPIKeyCount

	// 2. Counts by Country (always global across countries so overview shows country distribution)
	var byCountry []businessCountryCount
	if err := database.DB.Table("business_accounts").
		Select("business_accounts.country_id, COALESCE(countries.code, '') AS country_code, COALESCE(countries.name, 'Unassigned') AS country_name, COUNT(*) AS count").
		Joins("LEFT JOIN countries ON countries.id = business_accounts.country_id AND countries.deleted_at IS NULL").
		Where("business_accounts.deleted_at IS NULL").
		Group("business_accounts.country_id, countries.code, countries.name").
		Order("count DESC").
		Scan(&byCountry).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// 3. Counts by State (scoped to selected country_code if provided)
	var byState []businessStateCount
	stateQ := database.DB.Table("business_accounts").
		Select("business_accounts.state_id, COALESCE(states.code, '') AS state_code, COALESCE(states.name, 'Unassigned') AS state_name, COUNT(*) AS count").
		Joins("LEFT JOIN states ON states.id = business_accounts.state_id AND states.deleted_at IS NULL").
		Where("business_accounts.deleted_at IS NULL")
	if geo.CountryID != nil {
		stateQ = stateQ.Where("business_accounts.country_id = ?", *geo.CountryID)
	}
	if err := stateQ.Group("business_accounts.state_id, states.code, states.name").
		Order("count DESC").
		Scan(&byState).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// 4. Counts by City (scoped to selected country_code / state_code if provided)
	var byCity []businessCityCount
	cityQ := database.DB.Table("business_accounts").
		Select("business_accounts.city_id, COALESCE(cities.postal_code, '') AS postal_code, COALESCE(cities.name, 'Unassigned') AS city_name, COUNT(*) AS count").
		Joins("LEFT JOIN cities ON cities.id = business_accounts.city_id AND cities.deleted_at IS NULL").
		Where("business_accounts.deleted_at IS NULL")
	if geo.CountryID != nil {
		cityQ = cityQ.Where("business_accounts.country_id = ?", *geo.CountryID)
	}
	if geo.StateID != nil {
		cityQ = cityQ.Where("business_accounts.state_id = ?", *geo.StateID)
	}
	if err := cityQ.Group("business_accounts.city_id, cities.postal_code, cities.name").
		Order("count DESC").
		Scan(&byCity).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// 5. Business Type & Category Counts + Breakdowns
	var typeTotal, typeActive, catTotal, catActive int64
	_ = database.DB.Model(&users.BusinessType{}).Count(&typeTotal).Error
	_ = database.DB.Model(&users.BusinessType{}).Where("is_active = ?", true).Count(&typeActive).Error
	_ = database.DB.Model(&users.BusinessCategory{}).Count(&catTotal).Error
	_ = database.DB.Model(&users.BusinessCategory{}).Where("is_active = ?", true).Count(&catActive).Error

	var byType []businessTaxonomyCount
	if err := baseBiz().
		Select("business_accounts.business_type_id AS id, COALESCE(business_types.name, 'Unassigned') AS name, COUNT(*) AS count").
		Joins("LEFT JOIN business_types ON business_types.id = business_accounts.business_type_id AND business_types.deleted_at IS NULL").
		Group("business_accounts.business_type_id, business_types.name").
		Order("count DESC").
		Scan(&byType).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	var byCategory []businessTaxonomyCount
	if err := baseBiz().
		Select("business_accounts.business_category_id AS id, COALESCE(business_categories.name, 'Unassigned') AS name, COUNT(*) AS count").
		Joins("LEFT JOIN business_categories ON business_categories.id = business_accounts.business_category_id AND business_categories.deleted_at IS NULL").
		Group("business_accounts.business_category_id, business_categories.name").
		Order("count DESC").
		Scan(&byCategory).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// 6. Counts by Status
	var byStatus []businessStatusCount
	if err := baseBiz().
		Select("status, COUNT(*) AS count").
		Group("status").
		Order("count DESC").
		Scan(&byStatus).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// 7. Business Counts per Subscription Plan
	var byPlan []businessPlanCount
	planQ := database.DB.Table("subscription_plans").
		Select(`
			subscription_plans.id AS plan_id,
			subscription_plans.code AS plan_code,
			subscription_plans.name AS plan_name,
			COUNT(DISTINCT CASE WHEN business_subscriptions.status = 'ACTIVE' THEN business_subscriptions.business_id END) AS active_businesses,
			COUNT(DISTINCT business_subscriptions.id) AS total_subscription
		`).
		Joins("LEFT JOIN business_subscriptions ON business_subscriptions.plan_id = subscription_plans.id AND business_subscriptions.deleted_at IS NULL").
		Where("subscription_plans.deleted_at IS NULL")
	if geo.active() {
		planQ = planQ.Where("business_subscriptions.id IS NULL OR business_subscriptions.business_id IN (?)", geo.businessSubquery(database.DB))
	}
	if err := planQ.Group("subscription_plans.id, subscription_plans.code, subscription_plans.name").
		Order("active_businesses DESC, subscription_plans.id ASC").
		Scan(&byPlan).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// 8. Business Counts by Rating (1 to 5 stars + unrated 0)
	var rawRatings []businessRatingBucket
	if err := baseBiz().Select(`
		CASE
			WHEN rating <= 0 THEN 0
			WHEN rating < 2 THEN 1
			WHEN rating < 3 THEN 2
			WHEN rating < 4 THEN 3
			WHEN rating < 5 THEN 4
			ELSE 5
		END AS stars,
		COUNT(*) AS count
	`).Group("stars").Scan(&rawRatings).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	ratingMap := make(map[int]int64, 6)
	for _, r := range rawRatings {
		ratingMap[r.Stars] = r.Count
	}
	byRating := make([]businessRatingBucket, 0, 6)
	for s := 1; s <= 5; s++ {
		byRating = append(byRating, businessRatingBucket{Stars: s, Count: ratingMap[s]})
	}
	byRating = append(byRating, businessRatingBucket{Stars: 0, Count: ratingMap[0]})

	// 9. Total Claims for Businesses
	type claimCurrAgg struct {
		CurrencyCode   string
		TotalClaims    int64
		OpenClaims     int64
		ApprovedClaims int64
		RejectedClaims int64
		TotalAmount    float64
		ApprovedAmount float64
	}
	claimQ := database.DB.Table("order_claims").
		Joins("JOIN orders ON orders.id = order_claims.order_id").
		Where("order_claims.deleted_at IS NULL")
	if geo.active() {
		claimQ = claimQ.Where("orders.business_id IN (?)", geo.businessSubquery(database.DB))
	}
	var claimBuckets []claimCurrAgg
	if err := claimQ.Select(`
		COALESCE(NULLIF(orders.currency_code, ''), 'TMT') AS currency_code,
		COUNT(*) AS total_claims,
		COALESCE(SUM(CASE WHEN order_claims.status = 'OPEN' THEN 1 ELSE 0 END), 0) AS open_claims,
		COALESCE(SUM(CASE WHEN order_claims.status = 'APPROVED' THEN 1 ELSE 0 END), 0) AS approved_claims,
		COALESCE(SUM(CASE WHEN order_claims.status = 'REJECTED' THEN 1 ELSE 0 END), 0) AS rejected_claims,
		COALESCE(SUM(order_claims.amount), 0) AS total_amount,
		COALESCE(SUM(CASE WHEN order_claims.status = 'APPROVED' THEN order_claims.amount ELSE 0 END), 0) AS approved_amount
	`).Group("COALESCE(NULLIF(orders.currency_code, ''), 'TMT')").Scan(&claimBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	var claimsStats businessClaimsStats
	for _, b := range claimBuckets {
		claimsStats.TotalClaims += b.TotalClaims
		claimsStats.OpenClaims += b.OpenClaims
		claimsStats.ApprovedClaims += b.ApprovedClaims
		claimsStats.RejectedClaims += b.RejectedClaims
		claimsStats.TotalClaimsAmount += conv.convert(b.TotalAmount, b.CurrencyCode)
		claimsStats.ApprovedClaimValue += conv.convert(b.ApprovedAmount, b.CurrencyCode)
	}
	claimsStats.TotalClaimsAmount = round2(claimsStats.TotalClaimsAmount)
	claimsStats.ApprovedClaimValue = round2(claimsStats.ApprovedClaimValue)

	// 10. Top Hated Businesses (most claims + low-rating reviews <= 2 + lowest rating)
	var topHated []rankedBusinessItem
	if err := baseBiz().
		Select(`
			business_accounts.id,
			business_accounts.code,
			business_accounts.name,
			business_accounts.logo,
			business_accounts.status,
			business_accounts.rating,
			business_accounts.review_count,
			business_accounts.is_verified,
			COALESCE(c.claims_count, 0) AS claims_count,
			COALESCE(rv.low_rating_count, 0) AS low_rating_count
		`).
		Joins(`LEFT JOIN (
			SELECT orders.business_id, COUNT(*) AS claims_count
			FROM order_claims
			JOIN orders ON orders.id = order_claims.order_id
			WHERE order_claims.deleted_at IS NULL
			GROUP BY orders.business_id
		) c ON c.business_id = business_accounts.id`).
		Joins(`LEFT JOIN (
			SELECT business_id, COUNT(*) AS low_rating_count
			FROM reviews
			WHERE deleted_at IS NULL AND business_id IS NOT NULL AND rating <= 2.0
			GROUP BY business_id
		) rv ON rv.business_id = business_accounts.id`).
		Where("COALESCE(c.claims_count, 0) > 0 OR COALESCE(rv.low_rating_count, 0) > 0 OR (business_accounts.review_count > 0 AND business_accounts.rating < 3.0)").
		Order("claims_count DESC, low_rating_count DESC, business_accounts.rating ASC").
		Limit(limit).
		Scan(&topHated).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// 11. Top Popular Businesses (most orders, highest rating & review count)
	var topPopular []rankedBusinessItem
	if err := baseBiz().
		Select(`
			business_accounts.id,
			business_accounts.code,
			business_accounts.name,
			business_accounts.logo,
			business_accounts.status,
			business_accounts.rating,
			business_accounts.review_count,
			business_accounts.is_verified,
			COALESCE(o.orders_count, 0) AS orders_count,
			COALESCE(o.total_revenue, 0) AS total_revenue
		`).
		Joins(`LEFT JOIN (
			SELECT business_id, COUNT(*) AS orders_count, COALESCE(SUM(total_amount), 0) AS total_revenue
			FROM orders
			WHERE deleted_at IS NULL AND status NOT IN ('CANCELLED','REFUNDED')
			GROUP BY business_id
		) o ON o.business_id = business_accounts.id`).
		Order("orders_count DESC, business_accounts.rating DESC, business_accounts.review_count DESC").
		Limit(limit).
		Scan(&topPopular).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// 12. Expired & Near-to-Expiry Businesses Lists
	var expiredList []rankedBusinessItem
	if err := baseBiz().
		Select("id, code, name, logo, status, rating, review_count, is_verified, expire_date").
		Where("expire_date > ? AND expire_date < ?", zeroSentinel, now).
		Order("expire_date DESC").
		Limit(limit).
		Scan(&expiredList).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	var nearExpiryList []rankedBusinessItem
	if err := baseBiz().
		Select("id, code, name, logo, status, rating, review_count, is_verified, expire_date").
		Where("expire_date >= ? AND expire_date <= ?", now, nearDeadline).
		Order("expire_date ASC").
		Limit(limit).
		Scan(&nearExpiryList).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// 13. Total Earning from Business Subscriptions (converted to targetCurrency)
	type subEarnRow struct {
		CurrencyCode string
		PaidCount    int64
		PaidAmount   float64
	}
	subEarnQ := database.DB.Model(&subscriptions.SubscriptionInvoice{}).Where("status = ?", subscriptions.InvoicePaid)
	if geo.active() {
		subEarnQ = subEarnQ.Where("business_id IN (?)", geo.businessSubquery(database.DB))
	}
	var subEarnBuckets []subEarnRow
	if err := subEarnQ.Select(`
		COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code,
		COUNT(*) AS paid_count,
		COALESCE(SUM(amount), 0) AS paid_amount
	`).Group("COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&subEarnBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	var totalSubEarning float64
	var paidSubInvoices int64
	for _, b := range subEarnBuckets {
		paidSubInvoices += b.PaidCount
		totalSubEarning += conv.convert(b.PaidAmount, b.CurrencyCode)
	}
	totalSubEarning = round2(totalSubEarning)

	c.JSON(http.StatusOK, gin.H{
		"currency_code": conv.target,
		"filters": gin.H{
			"geo":              geo,
			"near_expiry_days": nearDays,
			"limit":            limit,
		},
		"counts": core,
		"taxonomy_counts": gin.H{
			"business_types_total":       typeTotal,
			"business_types_active":      typeActive,
			"business_categories_total":  catTotal,
			"business_categories_active": catActive,
		},
		"by_country":           byCountry,
		"by_state":             byState,
		"by_city":              byCity,
		"by_business_type":     byType,
		"by_business_category": byCategory,
		"by_status":            byStatus,
		"by_subscription_plan": byPlan,
		"by_rating":            byRating,
		"claims":               claimsStats,
		"subscription_earnings": gin.H{
			"paid_invoices_count": paidSubInvoices,
			"total_earning":       totalSubEarning,
			"currency_code":       conv.target,
		},
		"top_hated_businesses":   topHated,
		"top_popular_businesses": topPopular,
		"expired_businesses":     expiredList,
		"near_expiry_businesses": nearExpiryList,
	})
}
