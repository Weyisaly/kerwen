package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/utils"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// GetProductOverview returns comprehensive catalog, stock, moderation, taxonomy, and ranking analytics.
func GetProductOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	nearDays, _ := strconv.Atoi(c.DefaultQuery("near_expiry_days", "30"))
	if nearDays < 1 || nearDays > 365 {
		nearDays = 30
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit < 1 || limit > 50 {
		limit = 10
	}

	now := time.Now().UTC()
	nearDeadline := now.AddDate(0, 0, nearDays)
	bizSub := geo.businessSubquery(database.DB)

	baseProd := database.DB.Model(&products.Product{})
	if geo.active() {
		baseProd = baseProd.Where("business_id IN (?)", bizSub)
	}

	var counts struct {
		TotalProducts        int64 `json:"total_products"`
		ActiveCount          int64 `json:"active_count"`
		AvailableCount       int64 `json:"available_count"`
		FeaturedCount        int64 `json:"featured_count"`
		B2BCount             int64 `json:"b2b_count"`
		RequiresPrescription int64 `json:"requires_prescription_count"`
		OutOfStockCount      int64 `json:"out_of_stock_count"`
		LowStockCount        int64 `json:"low_stock_count"`
		ExpiredCount         int64 `json:"expired_count"`
		NearExpiryCount      int64 `json:"near_expiry_count"`
	}
	if err := baseProd.Select(`
		COUNT(*) AS total_products,
		COALESCE(SUM(CASE WHEN is_active = true THEN 1 ELSE 0 END), 0) AS active_count,
		COALESCE(SUM(CASE WHEN is_available = true THEN 1 ELSE 0 END), 0) AS available_count,
		COALESCE(SUM(CASE WHEN is_featured = true THEN 1 ELSE 0 END), 0) AS featured_count,
		COALESCE(SUM(CASE WHEN is_b2b = true THEN 1 ELSE 0 END), 0) AS b2b_count,
		COALESCE(SUM(CASE WHEN requires_prescription = true THEN 1 ELSE 0 END), 0) AS requires_prescription,
		COALESCE(SUM(CASE WHEN stock_quantity <= 0 THEN 1 ELSE 0 END), 0) AS out_of_stock_count,
		COALESCE(SUM(CASE WHEN min_stock_alert > 0 AND stock_quantity > 0 AND stock_quantity <= min_stock_alert THEN 1 ELSE 0 END), 0) AS low_stock_count,
		COALESCE(SUM(CASE WHEN expiry_date IS NOT NULL AND expiry_date < ? THEN 1 ELSE 0 END), 0) AS expired_count,
		COALESCE(SUM(CASE WHEN expiry_date >= ? AND expiry_date <= ? THEN 1 ELSE 0 END), 0) AS near_expiry_count
	`, now, now, nearDeadline).Scan(&counts).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var byStatus []kvCount
	_ = baseProd.Select("status AS key, COUNT(*) AS count").Group("status").Order("count DESC").Scan(&byStatus).Error

	var byType, byCategory, byBrand []businessTaxonomyCount
	typeQ := database.DB.Table("products").
		Select("products.product_type_id AS id, COALESCE(product_types.name, 'Unassigned') AS name, COUNT(*) AS count").
		Joins("LEFT JOIN product_types ON product_types.id = products.product_type_id AND product_types.deleted_at IS NULL").
		Where("products.deleted_at IS NULL")
	catQ := database.DB.Table("products").
		Select("products.category_id AS id, COALESCE(product_categories.name, 'Unassigned') AS name, COUNT(*) AS count").
		Joins("LEFT JOIN product_categories ON product_categories.id = products.category_id AND product_categories.deleted_at IS NULL").
		Where("products.deleted_at IS NULL")
	brandQ := database.DB.Table("products").
		Select("products.brand_id AS id, COALESCE(brands.name, 'Unbranded') AS name, COUNT(*) AS count").
		Joins("LEFT JOIN brands ON brands.id = products.brand_id AND brands.deleted_at IS NULL").
		Where("products.deleted_at IS NULL")
	if geo.active() {
		typeQ = typeQ.Where("products.business_id IN (?)", bizSub)
		catQ = catQ.Where("products.business_id IN (?)", bizSub)
		brandQ = brandQ.Where("products.business_id IN (?)", bizSub)
	}
	_ = typeQ.Group("products.product_type_id, product_types.name").Order("count DESC").Scan(&byType).Error
	_ = catQ.Group("products.category_id, product_categories.name").Order("count DESC").Limit(limit).Scan(&byCategory).Error
	_ = brandQ.Group("products.brand_id, brands.name").Order("count DESC").Limit(limit).Scan(&byBrand).Error

	var rawRatings []businessRatingBucket
	_ = baseProd.Select(`CASE WHEN rating <= 0 THEN 0 WHEN rating < 2 THEN 1 WHEN rating < 3 THEN 2 WHEN rating < 4 THEN 3 WHEN rating < 5 THEN 4 ELSE 5 END AS stars, COUNT(*) AS count`).
		Group("stars").Scan(&rawRatings).Error
	ratingMap := make(map[int]int64, 6)
	for _, r := range rawRatings {
		ratingMap[r.Stars] = r.Count
	}
	byRating := make([]businessRatingBucket, 0, 6)
	for s := 1; s <= 5; s++ {
		byRating = append(byRating, businessRatingBucket{Stars: s, Count: ratingMap[s]})
	}
	byRating = append(byRating, businessRatingBucket{Stars: 0, Count: ratingMap[0]})

	var typesTotal, catsTotal, brandsTotal, attrsTotal, variantsTotal int64
	_ = database.DB.Model(&products.ProductType{}).Count(&typesTotal).Error
	_ = database.DB.Model(&products.ProductCategory{}).Count(&catsTotal).Error
	_ = database.DB.Model(&products.Brand{}).Count(&brandsTotal).Error
	_ = database.DB.Model(&products.ProductAttribute{}).Count(&attrsTotal).Error
	_ = database.DB.Model(&products.ProductVariant{}).Count(&variantsTotal).Error

	type rankedProduct struct {
		ID          uint    `json:"id"`
		Code        string  `json:"code"`
		Name        string  `json:"name"`
		BasePrice   float64 `json:"base_price"`
		SaleCount   int64   `json:"sale_count"`
		ViewCount   int64   `json:"view_count"`
		Rating      float64 `json:"rating"`
		ReviewCount int     `json:"review_count"`
	}
	var topSelling, mostViewed []rankedProduct
	_ = baseProd.Select("id, code, name, base_price, sale_count, view_count, rating, review_count").Order("sale_count DESC, view_count DESC").Limit(limit).Scan(&topSelling).Error
	_ = baseProd.Select("id, code, name, base_price, sale_count, view_count, rating, review_count").Order("view_count DESC, sale_count DESC").Limit(limit).Scan(&mostViewed).Error

	c.JSON(http.StatusOK, gin.H{
		"filters": gin.H{"geo": geo, "near_expiry_days": nearDays, "limit": limit},
		"counts":  counts,
		"taxonomy_counts": gin.H{
			"product_types":      typesTotal,
			"product_categories": catsTotal,
			"brands":             brandsTotal,
			"attributes":         attrsTotal,
			"variants":           variantsTotal,
		},
		"by_status":            byStatus,
		"by_product_type":      byType,
		"by_category":          byCategory,
		"by_brand":             byBrand,
		"by_rating":            byRating,
		"top_selling_products": topSelling,
		"most_viewed_products": mostViewed,
	})
}

// GetOrderOverview returns comprehensive order lifecycle, payment, financial, claims, and report analytics.
func GetOrderOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	fromTime, toTime, err := parseEarningDateRange(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	targetCurrency := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("currency_code", defaultDashboardCurrency)))
	var rates []location.CurrencyRate
	_ = database.DB.Where("is_active = ?", true).Find(&rates).Error
	conv := newCurrencyConverter(targetCurrency, rates)

	bizSub := geo.businessSubquery(database.DB)
	agentSub := geo.deliveryAgentSubquery(database.DB)

	baseOrd := applyDateRange(database.DB.Model(&orders.Order{}), "created_at", fromTime, toTime)
	if geo.active() {
		baseOrd = baseOrd.Where("business_id IN (?) OR delivery_agent_id IN (?)", bizSub, agentSub)
	}

	var counts struct {
		TotalOrders int64 `json:"total_orders"`
		PaidCount   int64 `json:"paid_count"`
		UnpaidCount int64 `json:"unpaid_count"`
		RushCount   int64 `json:"rush_count"`
		HeldCount   int64 `json:"held_count"`
		Doorstep    int64 `json:"doorstep_count"`
	}
	if err := baseOrd.Select(`
		COUNT(*) AS total_orders,
		COALESCE(SUM(CASE WHEN is_paid = true OR payment_status = 'PAID' THEN 1 ELSE 0 END), 0) AS paid_count,
		COALESCE(SUM(CASE WHEN is_paid = false AND payment_status <> 'PAID' THEN 1 ELSE 0 END), 0) AS unpaid_count,
		COALESCE(SUM(CASE WHEN is_rush = true THEN 1 ELSE 0 END), 0) AS rush_count,
		COALESCE(SUM(CASE WHEN is_held = true THEN 1 ELSE 0 END), 0) AS held_count,
		COALESCE(SUM(CASE WHEN is_doorstep_delivery = true THEN 1 ELSE 0 END), 0) AS doorstep
	`).Scan(&counts).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var byStatus, byType, byPaymentStatus, byPaymentMethod, bySettlement []kvCount
	_ = baseOrd.Select("status AS key, COUNT(*) AS count").Group("status").Order("count DESC").Scan(&byStatus).Error
	_ = baseOrd.Select("order_type AS key, COUNT(*) AS count").Group("order_type").Order("count DESC").Scan(&byType).Error
	_ = baseOrd.Select("payment_status AS key, COUNT(*) AS count").Group("payment_status").Order("count DESC").Scan(&byPaymentStatus).Error
	_ = baseOrd.Select("COALESCE(NULLIF(payment_method, ''), 'UNKNOWN') AS key, COUNT(*) AS count").Group("key").Order("count DESC").Scan(&byPaymentMethod).Error
	_ = baseOrd.Select("COALESCE(NULLIF(settlement_method, ''), 'DIRECT_CASH') AS key, COUNT(*) AS count").Group("key").Order("count DESC").Scan(&bySettlement).Error

	type finBucket struct {
		CurrencyCode   string
		GrossTotal     float64
		Subtotal       float64
		Discount       float64
		DeliveryFee    float64
		DoorstepFee    float64
		RefundedAmount float64
	}
	var finBuckets []finBucket
	_ = baseOrd.Select(`
		COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code,
		COALESCE(SUM(CASE WHEN status NOT IN ('CANCELLED','REFUNDED') THEN total_amount ELSE 0 END), 0) AS gross_total,
		COALESCE(SUM(CASE WHEN status NOT IN ('CANCELLED','REFUNDED') THEN subtotal_amount ELSE 0 END), 0) AS subtotal,
		COALESCE(SUM(CASE WHEN status NOT IN ('CANCELLED','REFUNDED') THEN discount_amount ELSE 0 END), 0) AS discount,
		COALESCE(SUM(CASE WHEN status NOT IN ('CANCELLED','REFUNDED') THEN delivery_fee ELSE 0 END), 0) AS delivery_fee,
		COALESCE(SUM(CASE WHEN status NOT IN ('CANCELLED','REFUNDED') THEN doorstep_fee ELSE 0 END), 0) AS doorstep_fee,
		COALESCE(SUM(CASE WHEN status = 'REFUNDED' OR payment_status = 'REFUNDED' THEN total_amount ELSE 0 END), 0) AS refunded_amount
	`).Group("COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&finBuckets).Error

	var grossTotal, subtotal, discount, delFee, doorFee, refunded float64
	for _, b := range finBuckets {
		grossTotal += conv.convert(b.GrossTotal, b.CurrencyCode)
		subtotal += conv.convert(b.Subtotal, b.CurrencyCode)
		discount += conv.convert(b.Discount, b.CurrencyCode)
		delFee += conv.convert(b.DeliveryFee, b.CurrencyCode)
		doorFee += conv.convert(b.DoorstepFee, b.CurrencyCode)
		refunded += conv.convert(b.RefundedAmount, b.CurrencyCode)
	}

	var claimsTotal, reportsTotal, recurringTotal int64
	_ = database.DB.Model(&orders.OrderClaim{}).Count(&claimsTotal).Error
	_ = database.DB.Model(&orders.CustomerReport{}).Count(&reportsTotal).Error
	_ = database.DB.Model(&orders.RecurringList{}).Count(&recurringTotal).Error

	c.JSON(http.StatusOK, gin.H{
		"currency_code": conv.target,
		"filters":       gin.H{"period": c.DefaultQuery("period", "all"), "from": fromTime, "to": toTime, "geo": geo},
		"counts":        counts,
		"financials": gin.H{
			"gross_total_amount": round2(grossTotal),
			"subtotal_amount":    round2(subtotal),
			"discount_amount":    round2(discount),
			"delivery_fee":       round2(delFee),
			"doorstep_fee":       round2(doorFee),
			"refunded_amount":    round2(refunded),
		},
		"by_status":            byStatus,
		"by_order_type":        byType,
		"by_payment_status":    byPaymentStatus,
		"by_payment_method":    byPaymentMethod,
		"by_settlement_method": bySettlement,
		"related_counts": gin.H{
			"order_claims":     claimsTotal,
			"customer_reports": reportsTotal,
			"recurring_lists":  recurringTotal,
		},
	})
}

// GetDeliveryOverview returns analytics for delivery_agent calls, zones, rates, fail reasons, and courier splits.
func GetDeliveryOverview(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	fromTime, toTime, err := parseEarningDateRange(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	targetCurrency := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("currency_code", defaultDashboardCurrency)))
	var rates []location.CurrencyRate
	_ = database.DB.Where("is_active = ?", true).Find(&rates).Error
	conv := newCurrencyConverter(targetCurrency, rates)

	bizSub := geo.businessSubquery(database.DB)
	agentSub := geo.deliveryAgentSubquery(database.DB)

	baseDel := applyDateRange(database.DB.Model(&delivery.DeliveryCall{}), "created_at", fromTime, toTime)
	if geo.active() {
		baseDel = baseDel.Where("driver_id IN (?) OR business_id IN (?)", agentSub, bizSub)
	}

	var counts struct {
		TotalCalls      int64 `json:"total_calls"`
		NightDeliveries int64 `json:"night_deliveries_count"`
		WithPackaging   int64 `json:"with_packaging_count"`
		Doorstep        int64 `json:"doorstep_count"`
	}
	_ = baseDel.Select(`
		COUNT(*) AS total_calls,
		COALESCE(SUM(CASE WHEN is_night_delivery = true THEN 1 ELSE 0 END), 0) AS night_deliveries,
		COALESCE(SUM(CASE WHEN has_packaging = true THEN 1 ELSE 0 END), 0) AS with_packaging,
		COALESCE(SUM(CASE WHEN is_doorstep_delivery = true THEN 1 ELSE 0 END), 0) AS doorstep
	`).Scan(&counts).Error

	type kvCount struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	var byStatus, byTier, bySubType, topFailReasons []kvCount
	_ = baseDel.Select("status AS key, COUNT(*) AS count").Group("status").Order("count DESC").Scan(&byStatus).Error
	_ = baseDel.Select("COALESCE(NULLIF(tier, ''), 'STANDARD') AS key, COUNT(*) AS count").Group("key").Order("count DESC").Scan(&byTier).Error
	_ = baseDel.Select("COALESCE(NULLIF(subscription_type, ''), 'COMMISSION') AS key, COUNT(*) AS count").Group("key").Order("count DESC").Scan(&bySubType).Error
	_ = baseDel.Where("fail_reason IS NOT NULL AND fail_reason <> ''").Select("fail_reason AS key, COUNT(*) AS count").Group("key").Order("count DESC").Limit(10).Scan(&topFailReasons).Error

	type delFinBucket struct {
		CurrencyCode string
		FeeRevenue   float64
		AgentEarn    float64
		Margin       float64
	}
	var buckets []delFinBucket
	_ = baseDel.Where("status = ?", delivery.DeliveryCallStatusCompleted).Select(`
		COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code,
		COALESCE(SUM(delivery_fee), 0) AS fee_revenue,
		COALESCE(SUM(agent_net_earnings), 0) AS agent_earn,
		COALESCE(SUM(delivery_fee - agent_net_earnings), 0) AS margin
	`).Group("COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&buckets).Error

	var feeRev, agentEarn, margin float64
	for _, b := range buckets {
		feeRev += conv.convert(b.FeeRevenue, b.CurrencyCode)
		agentEarn += conv.convert(b.AgentEarn, b.CurrencyCode)
		margin += conv.convert(b.Margin, b.CurrencyCode)
	}

	var zonesCount, ratesCount, agentZonesCount, bizZonesCount int64
	_ = database.DB.Model(&delivery.DeliveryZone{}).Count(&zonesCount).Error
	_ = database.DB.Model(&delivery.DeliveryRate{}).Count(&ratesCount).Error
	_ = database.DB.Model(&delivery.DeliveryAgentZone{}).Count(&agentZonesCount).Error
	_ = database.DB.Model(&delivery.BusinessDeliveryZone{}).Count(&bizZonesCount).Error

	c.JSON(http.StatusOK, gin.H{
		"currency_code": conv.target,
		"filters":       gin.H{"period": c.DefaultQuery("period", "all"), "from": fromTime, "to": toTime, "geo": geo},
		"counts":        counts,
		"financials": gin.H{
			"delivery_fee_revenue": round2(feeRev),
			"agent_net_earnings":   round2(agentEarn),
			"platform_margin":      round2(margin),
		},
		"by_status":            byStatus,
		"by_tier":              byTier,
		"by_subscription_type": bySubType,
		"top_fail_reasons":     topFailReasons,
		"infrastructure_counts": gin.H{
			"delivery_zones":          zonesCount,
			"delivery_rates":          ratesCount,
			"delivery_agent_zones":    agentZonesCount,
			"business_delivery_zones": bizZonesCount,
		},
	})
}
