package handlers

import (
	"caravan/pkg/models/ads"
	"caravan/pkg/models/feedback"
	"caravan/pkg/models/location"
	"caravan/pkg/models/notifications"
	"caravan/pkg/models/subscriptions"
	"caravan/pkg/models/system"

	"github.com/gin-gonic/gin"
)

// ==================== Subscriptions ====================

func GetSubscriptionPlan(c *gin.Context)               { getModelByID[subscriptions.SubscriptionPlan](c) }
func GetBusinessSubscription(c *gin.Context)           { getModelByID[subscriptions.BusinessSubscription](c, "Business", "Plan", "Invoices") }
func GetSubscriptionInvoice(c *gin.Context)            { getModelByID[subscriptions.SubscriptionInvoice](c, "Business", "Subscription", "Plan") }
func GetDeliveryAgentSubscriptionPlan(c *gin.Context)  { getModelByID[subscriptions.DeliveryAgentSubscriptionPlan](c) }
func GetDeliveryAgentSubscription(c *gin.Context)      { getModelByID[subscriptions.DeliveryAgentSubscription](c, "DeliveryAgent", "Plan", "Invoices") }
func GetDeliveryAgentSubscriptionInvoice(c *gin.Context) { getModelByID[subscriptions.DeliveryAgentSubscriptionInvoice](c, "DeliveryAgent", "Subscription", "Plan") }

// ==================== Advertisements ====================

func GetAdPlacement(c *gin.Context)   { getModelByID[ads.AdPlacement](c) }
func GetAdvertisement(c *gin.Context) { getModelByID[ads.Advertisement](c, "Placement", "Placements", "AdvertiserBusiness", "TargetProduct", "TargetBusiness", "TargetCategory", "Country", "City") }
func GetAdInteraction(c *gin.Context) { getModelByID[ads.AdInteraction](c, "Advertisement", "Placement") }

// ==================== Feedback ====================

func GetReview(c *gin.Context)           { getModelByID[feedback.Review](c, "Product", "Business", "Driver", "Order", "Customer") }
func GetPlatformFeedback(c *gin.Context) { getModelByID[feedback.PlatformFeedback](c) }

// ==================== Location & Currencies ====================

func GetCurrency(c *gin.Context)     { getModelByID[location.Currency](c) }
func GetCurrencyRate(c *gin.Context) { getModelByID[location.CurrencyRate](c, "From", "To") }
func GetCountry(c *gin.Context)      { getModelByID[location.Country](c, "Currency") }
func GetState(c *gin.Context)        { getModelByID[location.State](c, "Country") }
func GetCity(c *gin.Context)         { getModelByID[location.City](c, "Country", "State") }
func GetDistrict(c *gin.Context)     { getModelByID[location.District](c, "State", "City") }
func GetVillage(c *gin.Context)      { getModelByID[location.Village](c, "District") }
func GetStreet(c *gin.Context)       { getModelByID[location.Street](c) }
func GetLocation(c *gin.Context)     { getModelByID[location.Location](c) }

// ==================== Notifications ====================

func GetNotification(c *gin.Context)           { getModelByID[notifications.Notification](c) }
func GetNotificationPreference(c *gin.Context) { getModelByID[notifications.NotificationPreference](c) }

// ==================== System & Audit ====================

func GetActivityLog(c *gin.Context) { getModelByID[system.ActivityLog](c) }
func GetActiveOTP(c *gin.Context)   { getModelByID[system.ActiveOTP](c) }
