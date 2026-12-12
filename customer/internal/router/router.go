package router

import (
	"caravan/internal/handlers"
	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

// Setup configures the Gin router with registerCustomerRoutes authentication, RBAC permission-protected
// endpoints, WebSocket endpoint, and core middleware.
func Setup() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(corsMiddleware())
	r.Use(middleware.RequestID())
	r.Use(middleware.AccessLog())

	if database.DB != nil {
		activityLogger := middleware.NewActivityLogger(database.DB)
		r.Use(middleware.ActivityLogMiddleware(activityLogger))
	}

	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "uploads"
	}
	r.Static("/uploads", uploadDir)

	registerCustomerRoutes := func(group *gin.RouterGroup) {
		group.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "caravan-customer-api"})
		})

		group.GET("/ws", handleWebSocket)
		group.GET("/ws/tracking", handlers.HandleCustomerTrackingWebSocket)

		// Public Customer OTP Auth endpoints
		group.POST("/customer/otp/send", handlers.CustomerSendOTP)
		group.POST("/customer/otp/verify", handlers.CustomerVerifyOTP)
		group.POST("/customer/refresh", handlers.RefreshTokenHandler)
		group.POST("/auth/otp/send", handlers.CustomerSendOTP)
		group.POST("/auth/otp/verify", handlers.CustomerVerifyOTP)
		group.POST("/auth/refresh-token", handlers.RefreshTokenHandler)

		// Public Terms & Conditions (for Customer, Business, Delivery apps)
		group.GET("/public/terms-and-conditions", handlers.PublicListTermsAndConditions)
		group.GET("/public/terms-and-conditions/:audience/html", handlers.PublicRenderTermsHTML)

		// Public Catalog endpoints
		group.GET("/businesses", handlers.ListBusinesses)
		group.GET("/businesses/:id", handlers.GetBusiness)
		group.GET("/businesses/:id/products", handlers.ListBusinessProducts)
		group.GET("/products", handlers.ListPublicProducts)
		group.GET("/products/:id", handlers.GetProduct)
		group.GET("/search", handlers.SearchProducts)
		group.GET("/search/suggestions", handlers.GetSearchSuggestions)
		group.GET("/search/trending", handlers.GetTrendingSearches)
		group.GET("/featured", handlers.GetFeaturedProducts)
		group.GET("/nearby", handlers.GetNearbyBusinesses)

		// Public approved-business category listing
		group.GET("/businesses/:id/categories", handlers.ListPublicBusinessCategories)

		// Public Promo validation (no auth required for checking)
		group.POST("/promos/validate", handlers.ValidatePromoCode)

		// Public Gift Card balance check
		group.GET("/gift-cards/:code/balance", handlers.CheckGiftCardBalance)

		// Public Delivery Slots (for checkout)
		group.GET("/delivery/slots", handlers.GetAvailableDeliverySlots)

		// Public Webhook Event Receiver (for external services)
		group.POST("/webhooks/receive", handlers.ReceiveWebhook)

		// Public Available Webhook Events
		group.GET("/webhooks/events", handlers.ListAvailableEvents)

		// Protected Customer routes
		cust := group.Group("/customer")
		cust.Use(middleware.RequireAuth(), middleware.RequireCustomer())
		{
			// Profile
			cust.GET("/me", handlers.CustomerMe)
			cust.PUT("/me", handlers.CustomerUpdateMe)
			cust.PATCH("/me", handlers.CustomerUpdateMe)
			cust.POST("/logout", handlers.CustomerLogout)

			// Addresses
			cust.GET("/addresses", handlers.ListAddresses)
			cust.GET("/addresses/default", handlers.GetDefaultAddress)
			cust.POST("/addresses", handlers.CreateAddress)
			cust.GET("/addresses/:id", handlers.GetAddress)
			cust.PUT("/addresses/:id", handlers.UpdateAddress)
			cust.DELETE("/addresses/:id", handlers.DeleteAddress)
			cust.PUT("/addresses/:id/default", handlers.SetDefaultAddress)

			// Cart
			cust.GET("/cart", handlers.GetCart)
			cust.GET("/cart/count", handlers.GetCartItemCount)
			cust.POST("/cart", handlers.AddToCart)
			cust.PUT("/cart/items/:id", handlers.UpdateCartItem)
			cust.DELETE("/cart/items/:id", handlers.RemoveCartItem)
			cust.DELETE("/cart", handlers.ClearCart)
			cust.POST("/cart/promo", handlers.ApplyPromoToCart)
			cust.DELETE("/cart/promo", handlers.RemovePromoFromCart)
			cust.POST("/cart/validate", handlers.ValidateCart)
			cust.POST("/cart/reorder/:id", handlers.ReorderFromOrder)

			// Checkout
			cust.POST("/checkout/quote", handlers.CustomerCheckoutQuote)
			cust.POST("/checkout", handlers.CustomerCheckoutConfirm)
			cust.POST("/checkout/promo", handlers.ApplyPromoToCheckout)

			// Orders
			cust.GET("/orders", handlers.ListOrders)
			cust.GET("/orders/active", handlers.GetActiveOrders)
			cust.GET("/orders/:id", handlers.GetOrder)
			cust.GET("/orders/:id/timeline", handlers.GetOrderTimeline)
			cust.GET("/orders/:id/invoice", handlers.GetOrderInvoice)
			cust.POST("/orders/:id/cancel", handlers.CancelOrder)
			cust.POST("/orders/:id/reorder", handlers.ReorderOrder)
			cust.POST("/orders/:id/rate", handlers.RateOrder)
			cust.POST("/orders/:id/tip", handlers.TipDeliveryAgent)

			// Tracking
			cust.GET("/tracking/:id", handlers.GetOrderTracking)
			cust.GET("/tracking/:id/history", handlers.GetOrderTrackingHistory)
			cust.GET("/tracking/subscribe", handlers.SubscribeToTracking)
			cust.GET("/tracking/proof/:id", handlers.GetDeliveryProof)

			// Wallet
			cust.GET("/wallet", handlers.GetWallet)
			cust.GET("/wallet/balance", handlers.GetWalletBalance)
			cust.GET("/wallet/transactions", handlers.GetWalletTransactions)
			cust.POST("/wallet/topup", handlers.TopupWallet)
			cust.POST("/wallet/topup/:id/confirm", handlers.ConfirmTopup)

			// Loyalty
			cust.GET("/loyalty", handlers.GetLoyalty)
			cust.GET("/loyalty/tiers", handlers.GetLoyaltyTiers)
			cust.GET("/loyalty/progress", handlers.GetLoyaltyProgress)
			cust.GET("/loyalty/transactions", handlers.GetLoyaltyTransactions)
			cust.POST("/loyalty/redeem", handlers.RedeemLoyaltyPoints)

			// Referral
			cust.GET("/referral", handlers.GetReferralInfo)
			cust.GET("/referral/history", handlers.GetReferralHistory)
			cust.POST("/referral/apply", handlers.ApplyReferralCode)
			cust.GET("/referral/referred-by", handlers.GetReferredBy)

			// Promo Codes
			cust.GET("/promos", handlers.GetAvailablePromos)
			cust.GET("/promos/:id", handlers.GetPromoDetails)

			// Saved Payment Methods
			cust.GET("/payment-methods", handlers.ListPaymentMethods)
			cust.GET("/payment-methods/default", handlers.GetDefaultPaymentMethod)
			cust.POST("/payment-methods", handlers.SavePaymentMethod)
			cust.GET("/payment-methods/:id", handlers.GetPaymentMethod)
			cust.PUT("/payment-methods/:id", handlers.UpdatePaymentMethod)
			cust.DELETE("/payment-methods/:id", handlers.DeletePaymentMethod)
			cust.PUT("/payment-methods/:id/default", handlers.SetDefaultPaymentMethod)

			// Payment Gateways & Intents
			cust.GET("/payment/gateways", handlers.GetPaymentGateways)
			cust.POST("/payment/intents", handlers.CreatePaymentIntent)
			cust.GET("/payment/intents", handlers.GetPaymentIntentHistory)
			cust.GET("/payment/intents/:id", handlers.GetPaymentIntent)
			cust.POST("/payment/intents/:id/confirm", handlers.ConfirmPaymentIntent)
			cust.POST("/payment/intents/:id/cancel", handlers.CancelPaymentIntent)
			cust.POST("/payment/intents/:id/refund", handlers.RefundPayment)

			// ==================== PHASE 3: SMART FEATURES ====================

			// Push Notifications
			cust.POST("/push/devices", handlers.RegisterPushDevice)
			cust.DELETE("/push/devices", handlers.UnregisterPushDevice)
			cust.GET("/push/devices", handlers.GetPushDevices)
			cust.GET("/push/templates", handlers.GetNotificationTemplates)
			cust.POST("/push/test", handlers.SendTestNotification)
			cust.GET("/push/history", handlers.GetNotificationHistory)
			cust.PUT("/push/history/:id/read", handlers.MarkNotificationAsRead)

			// Recommendations
			cust.GET("/recommendations", handlers.GetRecommendations)
			cust.GET("/recommendations/by-type", handlers.GetRecommendationsByType)
			cust.POST("/recommendations/impression", handlers.TrackRecommendationImpression)
			cust.POST("/recommendations/:id/click", handlers.TrackRecommendationClick)
			cust.POST("/recommendations/:id/add-to-cart", handlers.TrackRecommendationAddToCart)
			cust.POST("/recommendations/:id/purchase", handlers.TrackRecommendationPurchase)
			cust.GET("/recommendations/stats", handlers.GetRecommendationStats)
			cust.POST("/recommendations/refresh", handlers.RefreshRecommendations)

			// A/B Testing Experiments
			cust.GET("/experiments/:id/variant", handlers.GetExperimentVariant)
			cust.GET("/experiments/active", handlers.GetActiveExperiments)
			cust.POST("/experiments/exposure", handlers.RecordExperimentExposure)
			cust.POST("/experiments/conversion", handlers.RecordExperimentConversion)

			// Analytics & Events
			cust.POST("/analytics/events", handlers.TrackEvent)
			cust.POST("/analytics/events/batch", handlers.TrackEvents)
			cust.GET("/analytics/events", handlers.GetEventHistory)
			cust.GET("/analytics/events/counts", handlers.GetEventCounts)
			cust.GET("/analytics/funnel", handlers.GetFunnelAnalytics)
			cust.GET("/analytics/revenue", handlers.GetRevenueAnalytics)
			cust.GET("/analytics/engagement", handlers.GetEngagementAnalytics)
			cust.GET("/analytics/retention", handlers.GetRetentionAnalytics)
			cust.GET("/analytics/ltv", handlers.GetLTVAnalytics)

			// Segmentation
			cust.GET("/segments", handlers.GetSegments)
			cust.GET("/segments/:id", handlers.GetSegment)
			cust.POST("/segments/:id/compute", handlers.ComputeSegmentMembers)

			// Reports
			cust.GET("/reports", handlers.GetReports)
			cust.GET("/reports/:id", handlers.GetReport)
			cust.POST("/reports/:id/run", handlers.RunReport)

			// ==================== ADVANCED ORDER TYPES ====================

			// Subscription Orders
			cust.GET("/subscription-orders", handlers.ListSubscriptionOrders)
			cust.GET("/subscription-orders/:id", handlers.GetSubscriptionOrder)
			cust.POST("/subscription-orders", handlers.CreateSubscriptionOrder)
			cust.POST("/subscription-orders/:id/skip", handlers.SkipNextOrder)
			cust.POST("/subscription-orders/:id/pause", handlers.PauseSubscription)
			cust.POST("/subscription-orders/:id/resume", handlers.ResumeSubscription)
			cust.POST("/subscription-orders/:id/cancel", handlers.CancelSubscription)
			cust.PUT("/subscription-orders/:id", handlers.UpdateSubscriptionOrder)

			// Group Orders
			cust.GET("/group-orders", handlers.ListGroupOrders)
			cust.GET("/group-orders/:id", handlers.GetGroupOrder)
			cust.POST("/group-orders", handlers.CreateGroupOrder)
			cust.POST("/group-orders/:id/items", handlers.AddItemToGroupOrder)
			cust.PUT("/group-orders/:id/items/:itemId", handlers.UpdateGroupOrderItem)
			cust.DELETE("/group-orders/:id/items/:itemId", handlers.RemoveGroupOrderItem)
			cust.POST("/group-orders/:id/join", handlers.JoinGroupOrder)
			cust.POST("/group-orders/:id/invite", handlers.InviteToGroupOrder)
			cust.POST("/group-orders/:id/leave", handlers.LeaveGroupOrder)
			cust.POST("/group-orders/:id/submit", handlers.SubmitGroupOrder)
			cust.POST("/group-orders/:id/cancel", handlers.CancelGroupOrder)
			cust.PUT("/group-orders/items/:itemId", handlers.UpdateGroupOrderItem)
			cust.DELETE("/group-orders/items/:itemId", handlers.RemoveGroupOrderItem)

			// Gift Cards
			cust.POST("/gift-cards", handlers.PurchaseGiftCard)
			cust.GET("/gift-cards", handlers.GetGiftCards)
			cust.GET("/gift-cards/:id", handlers.GetGiftCard)
			cust.GET("/gift-cards/:id/transactions", handlers.GetGiftCardTransactions)
			cust.GET("/gift-cards/designs", handlers.GetGiftCardDesigns)
			cust.GET("/gift-cards/:id/balance", handlers.GetGiftCardBalance)
			cust.POST("/gift-cards/redeem", handlers.RedeemGiftCard)

			// Scheduled Delivery
			cust.GET("/delivery/slots", handlers.GetAvailableDeliverySlots)
			cust.POST("/delivery/schedule", handlers.CreateScheduledDelivery)
			cust.GET("/delivery/scheduled/:id", handlers.GetScheduledDelivery)
			cust.GET("/delivery/scheduled", handlers.GetCustomerScheduledDeliveries)
			cust.POST("/delivery/scheduled/:id/reschedule", handlers.RescheduleDelivery)
			cust.POST("/delivery/scheduled/:id/cancel", handlers.CancelScheduledDelivery)

			// ==================== A/B TESTING EXPERIMENTS (Customer-facing) ====================
			cust.GET("/experiments/:id/variant", handlers.GetExperimentVariant)
			cust.GET("/experiments/active", handlers.GetActiveExperiments)
			cust.POST("/experiments/exposure", handlers.RecordExperimentExposure)
			cust.POST("/experiments/conversion", handlers.RecordExperimentConversion)

			// Webhooks
			cust.POST("/webhooks", handlers.RegisterWebhook)
			cust.GET("/webhooks", handlers.ListWebhooks)
			cust.GET("/webhooks/:id", handlers.GetWebhook)
			cust.PUT("/webhooks/:id", handlers.UpdateWebhook)
			cust.DELETE("/webhooks/:id", handlers.DeleteWebhook)
			cust.GET("/webhooks/:id/deliveries", handlers.GetWebhookDeliveries)
			cust.POST("/webhooks/:id/deliveries/:deliveryId/retry", handlers.RetryWebhookDelivery)
			cust.POST("/webhooks/:id/test", handlers.TestWebhook)
			cust.GET("/webhooks/events", handlers.ListAvailableEvents)
		}

		// Admin routes
		admin := group.Group("/admin")
		admin.Use(middleware.RequireAuth(), middleware.RequireAdmin())
		{
			// Promo Management
			admin.POST("/promos", handlers.AdminCreatePromo)
			admin.GET("/promos", handlers.AdminListPromos)
			admin.GET("/promos/:id", handlers.GetPromoDetails)
			admin.PUT("/promos/:id", handlers.AdminUpdatePromo)
			admin.DELETE("/promos/:id", handlers.AdminDeletePromo)

			// A/B Testing Experiments Management
			admin.POST("/experiments", handlers.AdminCreateExperiment)
			admin.GET("/experiments", handlers.AdminListExperiments)
			admin.GET("/experiments/:id", handlers.AdminGetExperiment)
			admin.POST("/experiments/:id/start", handlers.AdminStartExperiment)
			admin.POST("/experiments/:id/pause", handlers.AdminPauseExperiment)
			admin.POST("/experiments/:id/resume", handlers.AdminResumeExperiment)
			admin.POST("/experiments/:id/complete", handlers.AdminCompleteExperiment)
			admin.GET("/experiments/:id/assignments", handlers.AdminGetExperimentAssignments)

			// Real-time Analytics
			admin.GET("/analytics/realtime", handlers.GetRealTimeMetrics)

			// Segmentation Management
			admin.POST("/segments", handlers.AdminCreateSegment)
			admin.PUT("/segments/:id", handlers.AdminUpdateSegment)
			admin.DELETE("/segments/:id", handlers.AdminDeleteSegment)
			admin.POST("/segments/:id/compute", handlers.ComputeSegmentMembers)

			// Reports Management
			admin.POST("/reports", handlers.AdminCreateReport)
			admin.GET("/reports", handlers.AdminListReports)
			admin.GET("/reports/:id", handlers.AdminGetReport)
			admin.POST("/reports/:id/run", handlers.AdminRunReport)

			// Delivery Time Slot Management
			admin.POST("/delivery/slots", handlers.AdminCreateTimeSlot)
			admin.PUT("/delivery/slots/:id", handlers.AdminUpdateTimeSlot)
			admin.DELETE("/delivery/slots/:id", handlers.AdminDeleteTimeSlot)
		}
	}

	// Mount on both /api (used by desktop admin client) and /api/v1.
	registerCustomerRoutes(r.Group("/api"))
	registerCustomerRoutes(r.Group("/api/v1"))

	return r
}

func handleWebSocket(c *gin.Context) {
	conn, err := auth.Upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	auth.GlobalManager.Register(conn)
	defer auth.GlobalManager.Unregister(conn)

	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
