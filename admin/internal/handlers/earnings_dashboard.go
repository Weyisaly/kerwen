package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/ads"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/finance"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/subscriptions"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ordersEarningStats struct {
	TotalOrders          int64   `json:"total_orders"`
	CompletedOrders      int64   `json:"completed_orders"`
	PaidOrders           int64   `json:"paid_orders"`
	GrossTotalAmount     float64 `json:"gross_total_amount"`
	SubtotalAmount       float64 `json:"subtotal_amount"`
	DiscountAmount       float64 `json:"discount_amount"`
	OrderDeliveryFee     float64 `json:"order_delivery_fee"`
	DoorstepFee          float64 `json:"doorstep_fee"`
	RefundedAmount       float64 `json:"refunded_amount"`
	ApprovedClaimsCount  int64   `json:"approved_claims_count"`
	ApprovedClaimsAmount float64 `json:"approved_claims_amount"`
}

type orderTypeBreakdown struct {
	OrderType   string  `json:"order_type"`
	Count       int64   `json:"count"`
	TotalAmount float64 `json:"total_amount"`
}

type subscriptionEarningStats struct {
	PaidInvoicesCount    int64   `json:"paid_invoices_count"`
	PaidAmount           float64 `json:"paid_amount"`
	PendingInvoicesCount int64   `json:"pending_invoices_count"`
	PendingAmount        float64 `json:"pending_amount"`
	RefundedAmount       float64 `json:"refunded_amount"`
	ActiveSubscriptions  int64   `json:"active_subscriptions"`
	TrialSubscriptions   int64   `json:"trial_subscriptions"`
	SubscriptionsPaidSum float64 `json:"subscriptions_paid_sum"`
}

type adsEarningStats struct {
	TotalCampaigns      int64   `json:"total_campaigns"`
	ActiveCampaigns     int64   `json:"active_campaigns"`
	TotalBudget         float64 `json:"total_budget"`
	SpentAmount         float64 `json:"spent_amount"`
	ImpressionsCount    int64   `json:"impressions_count"`
	ClicksCount         int64   `json:"clicks_count"`
	ViewsCount          int64   `json:"views_count"`
	RewardsClaimedCount int64   `json:"rewards_claimed_count"`
}

type adPricingBreakdown struct {
	PricingModel string  `json:"pricing_model"`
	Campaigns    int64   `json:"campaigns"`
	SpentAmount  float64 `json:"spent_amount"`
	TotalBudget  float64 `json:"total_budget"`
}

type deliveryEarningStats struct {
	TotalCalls           int64   `json:"total_calls"`
	CompletedCalls       int64   `json:"completed_calls"`
	DeliveryFeeRevenue   float64 `json:"delivery_fee_revenue"`
	AgentNetEarnings     float64 `json:"agent_net_earnings"`
	PlatformMargin       float64 `json:"platform_margin"`
	CashCollected        float64 `json:"cash_collected"`
	TotalCustomerCollect float64 `json:"total_customer_collect"`
}

type deliveryBySubTypeBreakdown struct {
	SubscriptionType string  `json:"subscription_type"`
	CompletedCalls   int64   `json:"completed_calls"`
	DeliveryFee      float64 `json:"delivery_fee"`
	PlatformShare    float64 `json:"platform_share"`
	AgentShare       float64 `json:"agent_share"`
}

type deliveryAgentSubEarningStats struct {
	PaidInvoicesCount            int64   `json:"paid_invoices_count"`
	PaidMonthlyRevenue           float64 `json:"paid_monthly_revenue"`
	PendingMonthlyAmount         float64 `json:"pending_monthly_amount"`
	RefundedMonthlyAmount        float64 `json:"refunded_monthly_amount"`
	ActiveCommissionAgents       int64   `json:"active_commission_agents"`
	ActiveMonthlyAgents          int64   `json:"active_monthly_agents"`
	ActiveSalaryAgents           int64   `json:"active_salary_agents"`
	TotalMonthlySalaryObligation float64 `json:"total_monthly_salary_obligation"`
}

type b2bFinanceStats struct {
	ActiveAgreements int64   `json:"active_agreements"`
	TotalCreditLimit float64 `json:"total_credit_limit"`
	TotalUsedCredit  float64 `json:"total_used_credit"`
}

type operationsFinanceStats struct {
	PayrollRunsCount       int64   `json:"payroll_runs_count"`
	PayrollTotal           float64 `json:"payroll_total"`
	CashDrawerDiscrepancy  float64 `json:"cash_drawer_discrepancy"`
	ApprovedRefundOverride float64 `json:"approved_refund_override"`
}

type earningSummary struct {
	TotalGrossVolume      float64 `json:"total_gross_volume"`
	DirectPlatformRevenue float64 `json:"direct_platform_revenue"`
	TotalRefundsAndClaims float64 `json:"total_refunds_and_claims"`
	TotalCourierPayouts   float64 `json:"total_courier_payouts"`
	TotalCourierSalaries  float64 `json:"total_courier_salaries"`
	NetPlatformEarnings   float64 `json:"net_platform_earnings"`
}

// GetEarningDashboard aggregates platform-wide earnings across orders, subscriptions,
// delivery_agent agent subscriptions, advertisements, delivery_agent calls, B2B credit agreements,
// and merchant operations.
//
// Query params:
//   - currency_code (or currency): target currency for conversion via CurrencyRate (default: TMT)
//   - country_code: filter earnings by business_accounts & delivery_agents country code (or ID)
//   - state_code: filter earnings by business_accounts & delivery_agents state code (or ID)
//   - city_code: filter earnings by business_accounts & delivery_agents city postal_code/name/ID
//   - period: 7d | 30d | 90d | month | year | all (default: all)
//   - from, to: YYYY-MM-DD or RFC3339 timestamps (override period)
func GetEarningDashboard(c *gin.Context) {
	if database.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}

	fromTime, toTime, err := parseEarningDateRange(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	targetCurrency := strings.ToUpper(strings.TrimSpace(c.Query("currency_code")))
	if targetCurrency == "" {
		targetCurrency = strings.ToUpper(strings.TrimSpace(c.Query("currency")))
	}
	if targetCurrency == "" {
		targetCurrency = defaultDashboardCurrency
	}

	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var rates []location.CurrencyRate
	if err := database.DB.Where("is_active = ?", true).Find(&rates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	conv := newCurrencyConverter(targetCurrency, rates)

	bizSub := geo.businessSubquery(database.DB)
	agentSub := geo.deliveryAgentSubquery(database.DB)

	// 1. Orders & Claims (grouped by currency_code, converted to targetCurrency)
	type ordCurrRow struct {
		CurrencyCode     string
		TotalOrders      int64
		CompletedOrders  int64
		PaidOrders       int64
		GrossTotalAmount float64
		SubtotalAmount   float64
		DiscountAmount   float64
		OrderDeliveryFee float64
		DoorstepFee      float64
		RefundedAmount   float64
	}
	ordBase := applyDateRange(database.DB.Model(&orders.Order{}), "created_at", fromTime, toTime)
	if geo.active() {
		ordBase = ordBase.Where("business_id IN (?) OR delivery_agent_id IN (?)", bizSub, agentSub)
	}
	var ordBuckets []ordCurrRow
	if err := ordBase.Select(`
		COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code,
		COUNT(*) AS total_orders,
		COALESCE(SUM(CASE WHEN status IN ('DELIVERED','COMPLETED') THEN 1 ELSE 0 END), 0) AS completed_orders,
		COALESCE(SUM(CASE WHEN is_paid = true OR payment_status = 'PAID' THEN 1 ELSE 0 END), 0) AS paid_orders,
		COALESCE(SUM(CASE WHEN status NOT IN ('CANCELLED','REFUNDED') THEN total_amount ELSE 0 END), 0) AS gross_total_amount,
		COALESCE(SUM(CASE WHEN status NOT IN ('CANCELLED','REFUNDED') THEN subtotal_amount ELSE 0 END), 0) AS subtotal_amount,
		COALESCE(SUM(CASE WHEN status NOT IN ('CANCELLED','REFUNDED') THEN discount_amount ELSE 0 END), 0) AS discount_amount,
		COALESCE(SUM(CASE WHEN status NOT IN ('CANCELLED','REFUNDED') THEN delivery_fee ELSE 0 END), 0) AS order_delivery_fee,
		COALESCE(SUM(CASE WHEN status NOT IN ('CANCELLED','REFUNDED') THEN doorstep_fee ELSE 0 END), 0) AS doorstep_fee,
		COALESCE(SUM(CASE WHEN status = 'REFUNDED' OR payment_status = 'REFUNDED' THEN total_amount ELSE 0 END), 0) AS refunded_amount
	`).Group("COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&ordBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	var ordStats ordersEarningStats
	for _, b := range ordBuckets {
		ordStats.TotalOrders += b.TotalOrders
		ordStats.CompletedOrders += b.CompletedOrders
		ordStats.PaidOrders += b.PaidOrders
		ordStats.GrossTotalAmount += conv.convert(b.GrossTotalAmount, b.CurrencyCode)
		ordStats.SubtotalAmount += conv.convert(b.SubtotalAmount, b.CurrencyCode)
		ordStats.DiscountAmount += conv.convert(b.DiscountAmount, b.CurrencyCode)
		ordStats.OrderDeliveryFee += conv.convert(b.OrderDeliveryFee, b.CurrencyCode)
		ordStats.DoorstepFee += conv.convert(b.DoorstepFee, b.CurrencyCode)
		ordStats.RefundedAmount += conv.convert(b.RefundedAmount, b.CurrencyCode)
	}

	type claimCurrRow struct {
		CurrencyCode string
		Count        int64
		Amount       float64
	}
	claimQ := database.DB.Table("order_claims").
		Joins("JOIN orders ON orders.id = order_claims.order_id").
		Where("order_claims.deleted_at IS NULL AND order_claims.status = ?", "APPROVED")
	if fromTime != nil {
		claimQ = claimQ.Where("order_claims.created_at >= ?", *fromTime)
	}
	if toTime != nil {
		claimQ = claimQ.Where("order_claims.created_at <= ?", *toTime)
	}
	if geo.active() {
		claimQ = claimQ.Where("orders.business_id IN (?) OR orders.delivery_agent_id IN (?)", bizSub, agentSub)
	}
	var claimBuckets []claimCurrRow
	if err := claimQ.Select(`
		COALESCE(NULLIF(orders.currency_code, ''), 'TMT') AS currency_code,
		COUNT(*) AS count,
		COALESCE(SUM(order_claims.amount), 0) AS amount
	`).Group("COALESCE(NULLIF(orders.currency_code, ''), 'TMT')").Scan(&claimBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	for _, b := range claimBuckets {
		ordStats.ApprovedClaimsCount += b.Count
		ordStats.ApprovedClaimsAmount += conv.convert(b.Amount, b.CurrencyCode)
	}
	ordStats.GrossTotalAmount = round2(ordStats.GrossTotalAmount)
	ordStats.SubtotalAmount = round2(ordStats.SubtotalAmount)
	ordStats.DiscountAmount = round2(ordStats.DiscountAmount)
	ordStats.OrderDeliveryFee = round2(ordStats.OrderDeliveryFee)
	ordStats.DoorstepFee = round2(ordStats.DoorstepFee)
	ordStats.RefundedAmount = round2(ordStats.RefundedAmount)
	ordStats.ApprovedClaimsAmount = round2(ordStats.ApprovedClaimsAmount)

	type ordTypeCurrRow struct {
		OrderType    string
		CurrencyCode string
		Count        int64
		TotalAmount  float64
	}
	ordTypeQ := applyDateRange(database.DB.Model(&orders.Order{}), "created_at", fromTime, toTime).
		Where("status NOT IN ?", []string{string(orders.StatusCancelled), string(orders.StatusRefunded)})
	if geo.active() {
		ordTypeQ = ordTypeQ.Where("business_id IN (?) OR delivery_agent_id IN (?)", bizSub, agentSub)
	}
	var ordTypeBuckets []ordTypeCurrRow
	if err := ordTypeQ.Select(`
		order_type,
		COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code,
		COUNT(*) AS count,
		COALESCE(SUM(total_amount), 0) AS total_amount
	`).Group("order_type, COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&ordTypeBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	ordByTypeMap := make(map[string]*orderTypeBreakdown)
	for _, b := range ordTypeBuckets {
		entry, ok := ordByTypeMap[b.OrderType]
		if !ok {
			entry = &orderTypeBreakdown{OrderType: b.OrderType}
			ordByTypeMap[b.OrderType] = entry
		}
		entry.Count += b.Count
		entry.TotalAmount += conv.convert(b.TotalAmount, b.CurrencyCode)
	}
	ordByType := make([]orderTypeBreakdown, 0, len(ordByTypeMap))
	for _, entry := range ordByTypeMap {
		entry.TotalAmount = round2(entry.TotalAmount)
		ordByType = append(ordByType, *entry)
	}

	// 2. Business Subscriptions & Invoices
	type subInvCurrRow struct {
		CurrencyCode         string
		PaidInvoicesCount    int64
		PaidAmount           float64
		PendingInvoicesCount int64
		PendingAmount        float64
		RefundedAmount       float64
	}
	invQ := applyDateRange(database.DB.Model(&subscriptions.SubscriptionInvoice{}), "created_at", fromTime, toTime)
	if geo.active() {
		invQ = invQ.Where("business_id IN (?)", bizSub)
	}
	var invBuckets []subInvCurrRow
	if err := invQ.Select(`
		COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code,
		COALESCE(SUM(CASE WHEN status = 'PAID' THEN 1 ELSE 0 END), 0) AS paid_invoices_count,
		COALESCE(SUM(CASE WHEN status = 'PAID' THEN amount ELSE 0 END), 0) AS paid_amount,
		COALESCE(SUM(CASE WHEN status = 'PENDING' THEN 1 ELSE 0 END), 0) AS pending_invoices_count,
		COALESCE(SUM(CASE WHEN status = 'PENDING' THEN amount ELSE 0 END), 0) AS pending_amount,
		COALESCE(SUM(CASE WHEN status = 'REFUNDED' THEN amount ELSE 0 END), 0) AS refunded_amount
	`).Group("COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&invBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	var subStats subscriptionEarningStats
	for _, b := range invBuckets {
		subStats.PaidInvoicesCount += b.PaidInvoicesCount
		subStats.PaidAmount += conv.convert(b.PaidAmount, b.CurrencyCode)
		subStats.PendingInvoicesCount += b.PendingInvoicesCount
		subStats.PendingAmount += conv.convert(b.PendingAmount, b.CurrencyCode)
		subStats.RefundedAmount += conv.convert(b.RefundedAmount, b.CurrencyCode)
	}

	type subCurrRow struct {
		CurrencyCode string
		ActiveCount  int64
		TrialCount   int64
		PricePaid    float64
	}
	subQ := applyDateRange(database.DB.Model(&subscriptions.BusinessSubscription{}), "created_at", fromTime, toTime)
	if geo.active() {
		subQ = subQ.Where("business_id IN (?)", bizSub)
	}
	var subBuckets []subCurrRow
	if err := subQ.Select(`
		COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code,
		COALESCE(SUM(CASE WHEN status = 'ACTIVE' THEN 1 ELSE 0 END), 0) AS active_count,
		COALESCE(SUM(CASE WHEN status = 'TRIAL' THEN 1 ELSE 0 END), 0) AS trial_count,
		COALESCE(SUM(price_paid), 0) AS price_paid
	`).Group("COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&subBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	for _, b := range subBuckets {
		subStats.ActiveSubscriptions += b.ActiveCount
		subStats.TrialSubscriptions += b.TrialCount
		subStats.SubscriptionsPaidSum += conv.convert(b.PricePaid, b.CurrencyCode)
	}
	subStats.PaidAmount = round2(subStats.PaidAmount)
	subStats.PendingAmount = round2(subStats.PendingAmount)
	subStats.RefundedAmount = round2(subStats.RefundedAmount)
	subStats.SubscriptionsPaidSum = round2(subStats.SubscriptionsPaidSum)

	// 3. Advertisements
	type adCurrRow struct {
		CurrencyCode        string
		TotalCampaigns      int64
		ActiveCampaigns     int64
		TotalBudget         float64
		SpentAmount         float64
		ImpressionsCount    int64
		ClicksCount         int64
		ViewsCount          int64
		RewardsClaimedCount int64
	}
	adQ := applyDateRange(database.DB.Model(&ads.Advertisement{}), "created_at", fromTime, toTime)
	if geo.active() {
		adQ = adQ.Where("advertiser_business_id IN (?)", bizSub)
	}
	var adBuckets []adCurrRow
	if err := adQ.Select(`
		COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code,
		COUNT(*) AS total_campaigns,
		COALESCE(SUM(CASE WHEN status = 'ACTIVE' AND is_active = true THEN 1 ELSE 0 END), 0) AS active_campaigns,
		COALESCE(SUM(total_budget), 0) AS total_budget,
		COALESCE(SUM(spent_amount), 0) AS spent_amount,
		COALESCE(SUM(impressions_count), 0) AS impressions_count,
		COALESCE(SUM(clicks_count), 0) AS clicks_count,
		COALESCE(SUM(views_count), 0) AS views_count,
		COALESCE(SUM(rewards_claimed_count), 0) AS rewards_claimed_count
	`).Group("COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&adBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	var adStats adsEarningStats
	for _, b := range adBuckets {
		adStats.TotalCampaigns += b.TotalCampaigns
		adStats.ActiveCampaigns += b.ActiveCampaigns
		adStats.TotalBudget += conv.convert(b.TotalBudget, b.CurrencyCode)
		adStats.SpentAmount += conv.convert(b.SpentAmount, b.CurrencyCode)
		adStats.ImpressionsCount += b.ImpressionsCount
		adStats.ClicksCount += b.ClicksCount
		adStats.ViewsCount += b.ViewsCount
		adStats.RewardsClaimedCount += b.RewardsClaimedCount
	}
	adStats.TotalBudget = round2(adStats.TotalBudget)
	adStats.SpentAmount = round2(adStats.SpentAmount)

	type adPricingCurrRow struct {
		PricingModel string
		CurrencyCode string
		Campaigns    int64
		SpentAmount  float64
		TotalBudget  float64
	}
	adPricingQ := applyDateRange(database.DB.Model(&ads.Advertisement{}), "created_at", fromTime, toTime)
	if geo.active() {
		adPricingQ = adPricingQ.Where("advertiser_business_id IN (?)", bizSub)
	}
	var adPricingBuckets []adPricingCurrRow
	if err := adPricingQ.Select(`
		pricing_model,
		COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code,
		COUNT(*) AS campaigns,
		COALESCE(SUM(spent_amount), 0) AS spent_amount,
		COALESCE(SUM(total_budget), 0) AS total_budget
	`).Group("pricing_model, COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&adPricingBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	adsByPricingMap := make(map[string]*adPricingBreakdown)
	for _, b := range adPricingBuckets {
		entry, ok := adsByPricingMap[b.PricingModel]
		if !ok {
			entry = &adPricingBreakdown{PricingModel: b.PricingModel}
			adsByPricingMap[b.PricingModel] = entry
		}
		entry.Campaigns += b.Campaigns
		entry.SpentAmount += conv.convert(b.SpentAmount, b.CurrencyCode)
		entry.TotalBudget += conv.convert(b.TotalBudget, b.CurrencyCode)
	}
	adsByPricing := make([]adPricingBreakdown, 0, len(adsByPricingMap))
	for _, entry := range adsByPricingMap {
		entry.SpentAmount = round2(entry.SpentAmount)
		entry.TotalBudget = round2(entry.TotalBudget)
		adsByPricing = append(adsByPricing, *entry)
	}

	// 4. Delivery Calls
	type delCurrRow struct {
		CurrencyCode         string
		TotalCalls           int64
		CompletedCalls       int64
		DeliveryFeeRevenue   float64
		AgentNetEarnings     float64
		PlatformMargin       float64
		CashCollected        float64
		TotalCustomerCollect float64
	}
	delQ := applyDateRange(database.DB.Model(&delivery.DeliveryCall{}), "created_at", fromTime, toTime)
	if geo.active() {
		delQ = delQ.Where("driver_id IN (?) OR business_id IN (?)", agentSub, bizSub)
	}
	var delBuckets []delCurrRow
	if err := delQ.Select(`
		COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code,
		COUNT(*) AS total_calls,
		COALESCE(SUM(CASE WHEN status = 'completed' THEN 1 ELSE 0 END), 0) AS completed_calls,
		COALESCE(SUM(CASE WHEN status = 'completed' THEN delivery_fee ELSE 0 END), 0) AS delivery_fee_revenue,
		COALESCE(SUM(CASE WHEN status = 'completed' THEN agent_net_earnings ELSE 0 END), 0) AS agent_net_earnings,
		COALESCE(SUM(CASE WHEN status = 'completed' THEN (delivery_fee - agent_net_earnings) ELSE 0 END), 0) AS platform_margin,
		COALESCE(SUM(CASE WHEN status = 'completed' THEN cash_collected_from_customer ELSE 0 END), 0) AS cash_collected,
		COALESCE(SUM(CASE WHEN status = 'completed' THEN total_customer_collect ELSE 0 END), 0) AS total_customer_collect
	`).Group("COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&delBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	var delStats deliveryEarningStats
	for _, b := range delBuckets {
		delStats.TotalCalls += b.TotalCalls
		delStats.CompletedCalls += b.CompletedCalls
		delStats.DeliveryFeeRevenue += conv.convert(b.DeliveryFeeRevenue, b.CurrencyCode)
		delStats.AgentNetEarnings += conv.convert(b.AgentNetEarnings, b.CurrencyCode)
		delStats.PlatformMargin += conv.convert(b.PlatformMargin, b.CurrencyCode)
		delStats.CashCollected += conv.convert(b.CashCollected, b.CurrencyCode)
		delStats.TotalCustomerCollect += conv.convert(b.TotalCustomerCollect, b.CurrencyCode)
	}
	delStats.DeliveryFeeRevenue = round2(delStats.DeliveryFeeRevenue)
	delStats.AgentNetEarnings = round2(delStats.AgentNetEarnings)
	delStats.PlatformMargin = round2(delStats.PlatformMargin)
	delStats.CashCollected = round2(delStats.CashCollected)
	delStats.TotalCustomerCollect = round2(delStats.TotalCustomerCollect)

	type delSubTypeCurrRow struct {
		SubscriptionType string
		CurrencyCode     string
		CompletedCalls   int64
		DeliveryFee      float64
		PlatformShare    float64
		AgentShare       float64
	}
	delSubQ := applyDateRange(database.DB.Model(&delivery.DeliveryCall{}), "created_at", fromTime, toTime).
		Where("status = ?", delivery.DeliveryCallStatusCompleted)
	if geo.active() {
		delSubQ = delSubQ.Where("driver_id IN (?) OR business_id IN (?)", agentSub, bizSub)
	}
	var delSubBuckets []delSubTypeCurrRow
	if err := delSubQ.Select(`
		COALESCE(NULLIF(subscription_type, ''), 'COMMISSION') AS subscription_type,
		COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code,
		COUNT(*) AS completed_calls,
		COALESCE(SUM(delivery_fee), 0) AS delivery_fee,
		COALESCE(SUM(delivery_fee - agent_net_earnings), 0) AS platform_share,
		COALESCE(SUM(agent_net_earnings), 0) AS agent_share
	`).Group("COALESCE(NULLIF(subscription_type, ''), 'COMMISSION'), COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&delSubBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	delBySubMap := make(map[string]*deliveryBySubTypeBreakdown)
	for _, b := range delSubBuckets {
		entry, ok := delBySubMap[b.SubscriptionType]
		if !ok {
			entry = &deliveryBySubTypeBreakdown{SubscriptionType: b.SubscriptionType}
			delBySubMap[b.SubscriptionType] = entry
		}
		entry.CompletedCalls += b.CompletedCalls
		entry.DeliveryFee += conv.convert(b.DeliveryFee, b.CurrencyCode)
		entry.PlatformShare += conv.convert(b.PlatformShare, b.CurrencyCode)
		entry.AgentShare += conv.convert(b.AgentShare, b.CurrencyCode)
	}
	delBySubType := make([]deliveryBySubTypeBreakdown, 0, len(delBySubMap))
	for _, entry := range delBySubMap {
		entry.DeliveryFee = round2(entry.DeliveryFee)
		entry.PlatformShare = round2(entry.PlatformShare)
		entry.AgentShare = round2(entry.AgentShare)
		delBySubType = append(delBySubType, *entry)
	}

	// 4b. Delivery Agent Subscriptions (COMMISSION, MONTHLY, SALARY)
	type daInvCurrRow struct {
		CurrencyCode          string
		PaidInvoicesCount     int64
		PaidMonthlyRevenue    float64
		PendingMonthlyAmount  float64
		RefundedMonthlyAmount float64
	}
	daInvQ := applyDateRange(database.DB.Model(&subscriptions.DeliveryAgentSubscriptionInvoice{}), "created_at", fromTime, toTime)
	if geo.active() {
		daInvQ = daInvQ.Where("delivery_agent_id IN (?)", agentSub)
	}
	var daInvBuckets []daInvCurrRow
	if err := daInvQ.Select(`
		COALESCE(NULLIF(currency_code, ''), 'TMT') AS currency_code,
		COALESCE(SUM(CASE WHEN status = 'PAID' THEN 1 ELSE 0 END), 0) AS paid_invoices_count,
		COALESCE(SUM(CASE WHEN status = 'PAID' THEN amount ELSE 0 END), 0) AS paid_monthly_revenue,
		COALESCE(SUM(CASE WHEN status = 'PENDING' THEN amount ELSE 0 END), 0) AS pending_monthly_amount,
		COALESCE(SUM(CASE WHEN status = 'REFUNDED' THEN amount ELSE 0 END), 0) AS refunded_monthly_amount
	`).Group("COALESCE(NULLIF(currency_code, ''), 'TMT')").Scan(&daInvBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	var agentSubStats deliveryAgentSubEarningStats
	for _, b := range daInvBuckets {
		agentSubStats.PaidInvoicesCount += b.PaidInvoicesCount
		agentSubStats.PaidMonthlyRevenue += conv.convert(b.PaidMonthlyRevenue, b.CurrencyCode)
		agentSubStats.PendingMonthlyAmount += conv.convert(b.PendingMonthlyAmount, b.CurrencyCode)
		agentSubStats.RefundedMonthlyAmount += conv.convert(b.RefundedMonthlyAmount, b.CurrencyCode)
	}

	type daAgentCurrRow struct {
		SalaryCurrency   string
		CommissionAgents int64
		MonthlyAgents    int64
		SalaryAgents     int64
		SalarySum        float64
	}
	daAgentQ := geo.applyToDeliveryAgentQuery(database.DB, database.DB.Model(&users.DeliveryAgent{}).Where("status != ?", "inactive"))
	var daAgentBuckets []daAgentCurrRow
	if err := daAgentQ.Select(`
		COALESCE(NULLIF(salary_currency, ''), 'TMT') AS salary_currency,
		COALESCE(SUM(CASE WHEN COALESCE(NULLIF(subscription_type, ''), 'COMMISSION') = 'COMMISSION' THEN 1 ELSE 0 END), 0) AS commission_agents,
		COALESCE(SUM(CASE WHEN subscription_type = 'MONTHLY' THEN 1 ELSE 0 END), 0) AS monthly_agents,
		COALESCE(SUM(CASE WHEN subscription_type = 'SALARY' THEN 1 ELSE 0 END), 0) AS salary_agents,
		COALESCE(SUM(CASE WHEN subscription_type = 'SALARY' THEN salary_amount ELSE 0 END), 0) AS salary_sum
	`).Group("COALESCE(NULLIF(salary_currency, ''), 'TMT')").Scan(&daAgentBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	for _, b := range daAgentBuckets {
		agentSubStats.ActiveCommissionAgents += b.CommissionAgents
		agentSubStats.ActiveMonthlyAgents += b.MonthlyAgents
		agentSubStats.ActiveSalaryAgents += b.SalaryAgents
		agentSubStats.TotalMonthlySalaryObligation += conv.convert(b.SalarySum, b.SalaryCurrency)
	}
	agentSubStats.PaidMonthlyRevenue = round2(agentSubStats.PaidMonthlyRevenue)
	agentSubStats.PendingMonthlyAmount = round2(agentSubStats.PendingMonthlyAmount)
	agentSubStats.RefundedMonthlyAmount = round2(agentSubStats.RefundedMonthlyAmount)
	agentSubStats.TotalMonthlySalaryObligation = round2(agentSubStats.TotalMonthlySalaryObligation)

	// 5. B2B Credit Agreements
	type b2bCurrRow struct {
		Currency         string
		ActiveAgreements int64
		TotalCreditLimit float64
		TotalUsedCredit  float64
	}
	b2bQ := applyDateRange(database.DB.Model(&finance.B2BCreditAgreement{}), "created_at", fromTime, toTime).
		Where("status = ? AND is_active = ?", "ACTIVE", true)
	if geo.active() {
		b2bQ = b2bQ.Where("supplier_business_id IN (?) OR buyer_business_id IN (?)", bizSub, bizSub)
	}
	var b2bBuckets []b2bCurrRow
	if err := b2bQ.Select(`
		COALESCE(NULLIF(currency, ''), 'TMT') AS currency,
		COUNT(*) AS active_agreements,
		COALESCE(SUM(credit_limit), 0) AS total_credit_limit,
		COALESCE(SUM(used_credit), 0) AS total_used_credit
	`).Group("COALESCE(NULLIF(currency, ''), 'TMT')").Scan(&b2bBuckets).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	var b2bStats b2bFinanceStats
	for _, b := range b2bBuckets {
		b2bStats.ActiveAgreements += b.ActiveAgreements
		b2bStats.TotalCreditLimit += conv.convert(b.TotalCreditLimit, b.Currency)
		b2bStats.TotalUsedCredit += conv.convert(b.TotalUsedCredit, b.Currency)
	}
	b2bStats.TotalCreditLimit = round2(b2bStats.TotalCreditLimit)
	b2bStats.TotalUsedCredit = round2(b2bStats.TotalUsedCredit)

	// 6. Merchant Operations (Payroll, Cash Drawers, Manager Refund Overrides)
	var opsStats operationsFinanceStats
	payrollQ := applyDateRange(database.DB.Model(&users.PayrollRun{}), "paid_at", fromTime, toTime)
	if geo.active() {
		payrollQ = payrollQ.Where("business_id IN (?)", bizSub)
	}
	if err := payrollQ.Select("COUNT(*) AS payroll_runs_count, COALESCE(SUM(total), 0) AS payroll_total").
		Scan(&opsStats).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	opsStats.PayrollTotal = round2(conv.convert(opsStats.PayrollTotal, defaultDashboardCurrency))

	var drawerAgg struct {
		Discrepancy float64
	}
	drawerQ := applyDateRange(database.DB.Model(&users.CashDrawerSession{}), "opened_at", fromTime, toTime)
	if geo.active() {
		drawerQ = drawerQ.Where("business_id IN (?)", bizSub)
	}
	if err := drawerQ.Select("COALESCE(SUM(discrepancy), 0) AS discrepancy").
		Scan(&drawerAgg).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	opsStats.CashDrawerDiscrepancy = round2(conv.convert(drawerAgg.Discrepancy, defaultDashboardCurrency))

	var approvalAgg struct {
		Amount float64
	}
	approvalQ := applyDateRange(database.DB.Model(&users.ManagerApproval{}).Where("kind = ? AND status = ?", "REFUND", "APPROVED"), "created_at", fromTime, toTime)
	if geo.active() {
		approvalQ = approvalQ.Where("business_id IN (?)", bizSub)
	}
	if err := approvalQ.Select("COALESCE(SUM(amount), 0) AS amount").
		Scan(&approvalAgg).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	opsStats.ApprovedRefundOverride = round2(conv.convert(approvalAgg.Amount, defaultDashboardCurrency))

	// Combined Summary
	directPlatformRev := round2(subStats.PaidAmount + agentSubStats.PaidMonthlyRevenue + adStats.SpentAmount + delStats.PlatformMargin)
	totalRefunds := round2(ordStats.RefundedAmount + ordStats.ApprovedClaimsAmount + subStats.RefundedAmount + agentSubStats.RefundedMonthlyAmount)
	summary := earningSummary{
		TotalGrossVolume:      round2(ordStats.GrossTotalAmount + subStats.PaidAmount + agentSubStats.PaidMonthlyRevenue + adStats.SpentAmount + delStats.DeliveryFeeRevenue),
		DirectPlatformRevenue: directPlatformRev,
		TotalRefundsAndClaims: totalRefunds,
		TotalCourierPayouts:   delStats.AgentNetEarnings,
		TotalCourierSalaries:  agentSubStats.TotalMonthlySalaryObligation,
		NetPlatformEarnings:   round2(directPlatformRev - subStats.RefundedAmount - agentSubStats.RefundedMonthlyAmount - agentSubStats.TotalMonthlySalaryObligation),
	}

	missingRates := make([]string, 0, len(conv.missing))
	for code := range conv.missing {
		missingRates = append(missingRates, code)
	}

	c.JSON(http.StatusOK, gin.H{
		"currency_code":          conv.target,
		"exchange_rates_applied": conv.applied,
		"missing_exchange_rates": missingRates,
		"filters": gin.H{
			"period": c.DefaultQuery("period", "all"),
			"from":   fromTime,
			"to":     toTime,
			"geo":    geo,
		},
		"summary": summary,
		"orders": gin.H{
			"stats":   ordStats,
			"by_type": ordByType,
		},
		"subscriptions":                subStats,
		"delivery_agent_subscriptions": agentSubStats,
		"ads": gin.H{
			"stats":      adStats,
			"by_pricing": adsByPricing,
		},
		"delivery_agent": gin.H{
			"stats":                delStats,
			"by_subscription_type": delBySubType,
		},
		"b2b":        b2bStats,
		"operations": opsStats,
	})
}

func applyDateRange(q *gorm.DB, col string, from, to *time.Time) *gorm.DB {
	if from != nil {
		q = q.Where(col+" >= ?", *from)
	}
	if to != nil {
		q = q.Where(col+" <= ?", *to)
	}
	return q
}

func parseEarningDateRange(c *gin.Context) (*time.Time, *time.Time, error) {
	fromStr := strings.TrimSpace(c.Query("from"))
	toStr := strings.TrimSpace(c.Query("to"))

	var fromTime, toTime *time.Time
	if fromStr != "" {
		t, err := parseFlexibleTime(fromStr, false)
		if err != nil {
			return nil, nil, err
		}
		fromTime = &t
	}
	if toStr != "" {
		t, err := parseFlexibleTime(toStr, true)
		if err != nil {
			return nil, nil, err
		}
		toTime = &t
	}

	if fromTime != nil || toTime != nil {
		return fromTime, toTime, nil
	}

	period := strings.ToLower(strings.TrimSpace(c.DefaultQuery("period", "all")))
	now := time.Now().UTC()
	var start time.Time
	switch period {
	case "", "all":
		return nil, nil, nil
	case "7d":
		start = now.AddDate(0, 0, -7)
	case "30d":
		start = now.AddDate(0, 0, -30)
	case "90d":
		start = now.AddDate(0, 0, -90)
	case "month":
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	case "year":
		start = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	default:
		return nil, nil, &time.ParseError{Value: period, Message: "unsupported period (use 7d, 30d, 90d, month, year, or all)"}
	}
	return &start, &now, nil
}

func parseFlexibleTime(raw string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, err
	}
	if endOfDay {
		t = t.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	}
	return t, nil
}
