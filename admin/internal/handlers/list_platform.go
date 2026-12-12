package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/ads"
	"caravan/shared/pkg/models/feedback"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/notifications"
	"caravan/shared/pkg/models/subscriptions"
	"caravan/shared/pkg/models/system"
	"caravan/shared/pkg/utils"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ==================== Subscriptions ====================

func ListSubscriptionPlans(c *gin.Context) {
	q := database.DB.Model(&subscriptions.SubscriptionPlan{})
	q = applySearchILIKE(q, c.Query("search"), "code", "name", "slug", "description")
	q = applyUpperInParam(c, q, "interval", "interval")
	q = applyStrParam(c, q, "currency_code", "currency_code")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyBoolParam(c, q, "is_popular", "is_popular")
	q = applyFloatRangeParams(c, q, "min_price", "max_price", "price")
	q = applyCreatedRangeParams(c, q, "created_at")
	// Filter by business_type_id
	if businessTypeID := c.Query("business_type_id"); businessTypeID != "" {
		q = q.Where("business_type_id = ?", businessTypeID)
	}
	utils.RespondPaginated[subscriptions.SubscriptionPlan](c, q, "id", "name", "price", "sort_order", "created_at")
}

func ListBusinessSubscriptions(c *gin.Context) {
	q := database.DB.Model(&subscriptions.BusinessSubscription{}).Preload("Business").Preload("Plan")
	q = applySearchILIKE(q, c.Query("search"), "code", "payment_reference", "notes")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "plan_id", "plan_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyStrParam(c, q, "currency_code", "currency_code")
	q = applyBoolParam(c, q, "auto_renew", "auto_renew")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[subscriptions.BusinessSubscription](c, q, "id", "status", "start_date", "end_date", "price_paid", "created_at")
}

func ListSubscriptionInvoices(c *gin.Context) {
	q := database.DB.Model(&subscriptions.SubscriptionInvoice{}).Preload("Business").Preload("Plan")
	q = applySearchILIKE(q, c.Query("search"), "invoice_number", "transaction_id", "notes")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "subscription_id", "subscription_id")
	q = applyUintParam(c, q, "plan_id", "plan_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyStrParam(c, q, "currency_code", "currency_code")
	q = applyFloatRangeParams(c, q, "min_amount", "max_amount", "amount")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[subscriptions.SubscriptionInvoice](c, q, "id", "amount", "status", "due_date", "paid_at", "created_at")
}

func ListDeliveryAgentSubscriptionPlans(c *gin.Context) {
	q := database.DB.Model(&subscriptions.DeliveryAgentSubscriptionPlan{})
	q = applySearchILIKE(q, c.Query("search"), "code", "name", "slug", "description")
	q = applyUpperInParam(c, q, "plan_type", "plan_type")
	q = applyUpperInParam(c, q, "interval", "interval")
	q = applyStrParam(c, q, "currency_code", "currency_code")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	// Filter by business_type_id
	if businessTypeID := c.Query("business_type_id"); businessTypeID != "" {
		q = q.Where("business_type_id = ?", businessTypeID)
	}
	utils.RespondPaginated[subscriptions.DeliveryAgentSubscriptionPlan](c, q, "id", "name", "price", "commission_percent", "salary_amount", "sort_order", "created_at")
}

func ListDeliveryAgentSubscriptions(c *gin.Context) {
	q := database.DB.Model(&subscriptions.DeliveryAgentSubscription{}).Preload("DeliveryAgent").Preload("Plan")
	q = applySearchILIKE(q, c.Query("search"), "code", "payment_reference", "notes")
	q = applyUintParam(c, q, "delivery_agent_id", "delivery_agent_id")
	q = applyUintParam(c, q, "plan_id", "plan_id")
	q = applyUpperInParam(c, q, "plan_type", "plan_type")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyStrParam(c, q, "currency_code", "currency_code")
	q = applyBoolParam(c, q, "auto_renew", "auto_renew")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[subscriptions.DeliveryAgentSubscription](c, q, "id", "plan_type", "status", "start_date", "end_date", "created_at")
}

func ListDeliveryAgentSubscriptionInvoices(c *gin.Context) {
	q := database.DB.Model(&subscriptions.DeliveryAgentSubscriptionInvoice{}).Preload("DeliveryAgent").Preload("Plan")
	q = applySearchILIKE(q, c.Query("search"), "invoice_number", "transaction_id", "notes")
	q = applyUintParam(c, q, "delivery_agent_id", "delivery_agent_id")
	q = applyUintParam(c, q, "subscription_id", "subscription_id")
	q = applyUintParam(c, q, "plan_id", "plan_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyStrParam(c, q, "currency_code", "currency_code")
	q = applyFloatRangeParams(c, q, "min_amount", "max_amount", "amount")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[subscriptions.DeliveryAgentSubscriptionInvoice](c, q, "id", "amount", "status", "due_date", "paid_at", "created_at")
}

// ==================== Advertisements ====================

func ListAdPlacements(c *gin.Context) {
	q := database.DB.Model(&ads.AdPlacement{})
	q = applySearchILIKE(q, c.Query("search"), "name", "slug", "description")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[ads.AdPlacement](c, q, "id", "name", "created_at")
}

func ListAdvertisements(c *gin.Context) {
	q := database.DB.Model(&ads.Advertisement{}).Preload("Placement").Preload("AdvertiserBusiness")
	q = applySearchILIKE(q, c.Query("search"), "code", "title", "subtitle", "description")
	q = applyUintParam(c, q, "placement_id", "placement_id")
	q = applyUintParam(c, q, "advertiser_business_id", "advertiser_business_id")
	q = applyUintParam(c, q, "country_id", "country_id")
	q = applyUintParam(c, q, "city_id", "city_id")
	q = applyUpperInParam(c, q, "format", "format")
	q = applyUpperInParam(c, q, "media_type", "media_type")
	q = applyUpperInParam(c, q, "pricing_model", "pricing_model")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyBoolParam(c, q, "is_rewarded", "is_rewarded")
	q = applyFloatRangeParams(c, q, "min_spent", "max_spent", "spent_amount")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[ads.Advertisement](c, q, "id", "title", "priority", "spent_amount", "impressions_count", "clicks_count", "created_at")
}

func ListAdInteractions(c *gin.Context) {
	q := database.DB.Model(&ads.AdInteraction{})
	q = applyUintParam(c, q, "advertisement_id", "advertisement_id")
	q = applyUintParam(c, q, "placement_id", "placement_id")
	q = applyUintParam(c, q, "user_id", "user_id")
	q = applyUintParam(c, q, "city_id", "city_id")
	q = applyUpperInParam(c, q, "type", "type")
	q = applyStrParam(c, q, "platform", "platform")
	q = applyCreatedRangeParams(c, q, "occurred_at")
	utils.RespondPaginated[ads.AdInteraction](c, q, "id", "type", "occurred_at", "created_at")
}

// ==================== Feedback ====================

func ListReviews(c *gin.Context) {
	q := database.DB.Model(&feedback.Review{}).Preload("Customer").Preload("Product").Preload("Business")
	q = applySearchILIKE(q, c.Query("search"), "code", "title", "comment", "pros", "cons")
	q = applyUpperInParam(c, q, "target_type", "target_type")
	q = applyUintParam(c, q, "target_id", "target_id")
	q = applyUintParam(c, q, "product_id", "product_id")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "driver_id", "driver_id")
	q = applyUintParam(c, q, "customer_id", "customer_id")
	q = applyBoolParam(c, q, "is_approved", "is_approved")
	q = applyBoolParam(c, q, "is_hidden", "is_hidden")
	q = applyBoolParam(c, q, "is_verified_purchase", "is_verified_purchase")
	q = applyFloatRangeParams(c, q, "min_rating", "max_rating", "rating")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[feedback.Review](c, q, "id", "rating", "is_approved", "created_at")
}

func ListPlatformFeedbacks(c *gin.Context) {
	q := database.DB.Model(&feedback.PlatformFeedback{})
	q = applySearchILIKE(q, c.Query("search"), "code", "name", "phone", "email", "subject", "message")
	q = applyUpperInParam(c, q, "user_type", "user_type")
	q = applyUintParam(c, q, "user_id", "user_id")
	q = applyUpperInParam(c, q, "type", "type")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyFloatRangeParams(c, q, "min_rating", "max_rating", "rating")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[feedback.PlatformFeedback](c, q, "id", "type", "status", "rating", "created_at")
}

// ==================== Location & Currencies ====================

func ListCurrencies(c *gin.Context) {
	q := database.DB.Model(&location.Currency{})
	q = applySearchILIKE(q, c.Query("search"), "code", "name", "symbol")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[location.Currency](c, q, "id", "code", "name", "created_at")
}

func ListCurrencyRates(c *gin.Context) {
	q := database.DB.Model(&location.CurrencyRate{})
	q = applySearchILIKE(q, c.Query("search"), "from_currency", "to_currency", "notes")
	q = applyStrParam(c, q, "from_currency", "from_currency")
	q = applyStrParam(c, q, "to_currency", "to_currency")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[location.CurrencyRate](c, q, "id", "from_currency", "to_currency", "rate", "created_at")
}

func ListCountries(c *gin.Context) {
	q := database.DB.Model(&location.Country{})
	q = applySearchILIKE(q, c.Query("search"), "name", "code", "phone_code", "currency_code")
	q = applyStrParam(c, q, "currency_code", "currency_code")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[location.Country](c, q, "id", "name", "code", "created_at")
}

func ListStates(c *gin.Context) {
	q := database.DB.Model(&location.State{}).Preload("Country")
	q = applySearchILIKE(q, c.Query("search"), "name", "code")
	q = applyUintParam(c, q, "country_id", "country_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[location.State](c, q, "id", "name", "code", "created_at")
}

func ListCities(c *gin.Context) {
	q := database.DB.Model(&location.City{}).Preload("Country").Preload("State")
	q = applySearchILIKE(q, c.Query("search"), "name", "postal_code")
	q = applyUintParam(c, q, "country_id", "country_id")
	q = applyUintParam(c, q, "state_id", "state_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[location.City](c, q, "id", "name", "created_at")
}

func ListDistricts(c *gin.Context) {
	q := database.DB.Model(&location.District{}).Preload("State").Preload("City")
	q = applySearchILIKE(q, c.Query("search"), "name")
	q = applyUintParam(c, q, "state_id", "state_id")
	q = applyUintParam(c, q, "city_id", "city_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[location.District](c, q, "id", "name", "created_at")
}

func ListVillages(c *gin.Context) {
	q := database.DB.Model(&location.Village{}).Preload("District")
	q = applySearchILIKE(q, c.Query("search"), "name", "code", "postal_code")
	q = applyUintParam(c, q, "district_id", "district_id")
	q = applyUpperInParam(c, q, "type", "type")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[location.Village](c, q, "id", "name", "created_at")
}

func ListStreets(c *gin.Context) {
	q := database.DB.Model(&location.Street{})
	q = applySearchILIKE(q, c.Query("search"), "name")
	q = applyUintParam(c, q, "city_id", "city_id")
	q = applyUintParam(c, q, "district_id", "district_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[location.Street](c, q, "id", "name", "created_at")
}

func ListLocations(c *gin.Context) {
	q := database.DB.Model(&location.Location{})
	q = applySearchILIKE(q, c.Query("search"), "name", "address")
	q = applyUintParam(c, q, "country_id", "country_id")
	q = applyUintParam(c, q, "city_id", "city_id")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[location.Location](c, q, "id", "created_at")
}

// ==================== Notifications ====================

func ListNotifications(c *gin.Context) {
	q := database.DB.Model(&notifications.Notification{})
	q = applySearchILIKE(q, c.Query("search"), "code", "title", "subtitle", "body")
	q = applyUpperInParam(c, q, "recipient_type", "recipient_type")
	q = applyUintParam(c, q, "recipient_id", "recipient_id")
	q = applyUpperInParam(c, q, "channel", "channel")
	q = applyUpperInParam(c, q, "category", "category")
	q = applyBoolParam(c, q, "is_read", "is_read")
	q = applyBoolParam(c, q, "is_sent", "is_sent")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[notifications.Notification](c, q, "id", "is_sent", "is_read", "created_at")
}

func ListNotificationPreferences(c *gin.Context) {
	q := database.DB.Model(&notifications.NotificationPreference{})
	q = applyUpperInParam(c, q, "user_type", "user_type")
	q = applyUintParam(c, q, "user_id", "user_id")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[notifications.NotificationPreference](c, q, "id", "created_at")
}

// ==================== System & Audit ====================

func ListActivityLogs(c *gin.Context) {
	q := database.DB.Model(&system.ActivityLog{})
	q = applySearchILIKE(q, c.Query("search"), "path", "client_ip", "user_agent")
	q = applyUintParam(c, q, "user_id", "user_id")
	q = applyStrParam(c, q, "user_role", "user_role")
	q = applyUpperInParam(c, q, "method", "method")
	q = applyUintParam(c, q, "status_code", "response_status")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[system.ActivityLog](c, q, "id", "method", "response_status", "latency_ms", "created_at")
}

func ListActiveOTPs(c *gin.Context) {
	q := database.DB.Model(&system.ActiveOTP{})
	q = applySearchILIKE(q, c.Query("search"), "phone_number", "purpose", "entity_type")
	q = applyUpperInParam(c, q, "purpose", "purpose")
	q = applyUpperInParam(c, q, "entity_type", "entity_type")
	q = applyUintParam(c, q, "entity_id", "entity_id")
	if exp := strings.TrimSpace(c.Query("expired")); exp != "" {
		now := time.Now().UTC()
		if exp == "true" || exp == "1" {
			q = q.Where("expires_at <= ?", now)
		} else {
			q = q.Where("expires_at > ?", now)
		}
	}
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[system.ActiveOTP](c, q, "id", "expires_at", "created_at")
}
