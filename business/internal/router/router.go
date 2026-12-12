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

// vendorGroupMiddleware applies authentication + active business (vendor) access.
func vendorGroupMiddleware() []gin.HandlerFunc {
	return []gin.HandlerFunc{middleware.RequireAuth(), middleware.RequireVendor()}
}

// Setup configures the Gin router with business authentication, RBAC permission-protected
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

	registerBusinessRoutes := func(group *gin.RouterGroup) {
		group.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "caravan-business-api"})
		})

		group.GET("/ws", handleWebSocket)

		// Public Business Auth endpoints
		group.POST("/business/login", handlers.BusinessLogin)
		group.POST("/business/refresh", handlers.RefreshTokenHandler)
		group.POST("/business/password/forgot", handlers.BusinessForgotPassword)
		group.POST("/business/password/verify-otp", handlers.BusinessVerifyResetOTP)
		group.POST("/business/password/reset", handlers.BusinessResetPassword)

		group.POST("/auth/login", handlers.BusinessLogin)
		group.POST("/auth/refresh-token", handlers.RefreshTokenHandler)
		group.POST("/auth/password/forgot", handlers.BusinessForgotPassword)
		group.POST("/auth/password/verify-otp", handlers.BusinessVerifyResetOTP)
		group.POST("/auth/password/reset", handlers.BusinessResetPassword)

		// Public Terms & Conditions (for Customer, Business, Delivery apps)
		group.GET("/public/terms-and-conditions", handlers.PublicListTermsAndConditions)
		group.GET("/public/terms-and-conditions/:audience/html", handlers.PublicRenderTermsHTML)

		// Public Subscription Plans (no auth required - reference data)
		group.GET("/public/subscription-plans", handlers.PublicSubscriptionPlanList)
		group.GET("/public/subscription-plans/:id_or_slug", handlers.PublicSubscriptionPlanGet)
		group.GET("/public/subscription-plans/business-type/:business_type_id", handlers.PublicSubscriptionPlanByBusinessType)
		group.GET("/public/subscription-plans/business-types", handlers.PublicSubscriptionPlanBusinessTypes)

		// Protected Business routes
		biz := group.Group("/business")
		biz.Use(middleware.RequireAuth(), middleware.RequireBusiness())
		{
			biz.GET("/me", handlers.BusinessMe)
			biz.PUT("/me/password", handlers.BusinessChangePassword)
			biz.POST("/logout", handlers.BusinessLogout)
		}

		// ---------------------------------------------------------------
		// Vendor / Seller Panel (scoped to the authenticated business)
		// ---------------------------------------------------------------
		vendor := group.Group("/business/vendor")
		vendor.Use(vendorGroupMiddleware()...)
		{
			// Onboarding & KYC
			vendor.POST("/applications", handlers.VendorApply)
			vendor.GET("/applications", handlers.VendorApplicationList)
			vendor.GET("/applications/:id", handlers.VendorApplicationGet)
			vendor.POST("/applications/:id/documents", handlers.VendorDocumentUpload)
			vendor.GET("/applications/:id/documents", handlers.VendorDocumentList)

			// Profile & settings
			vendor.GET("/me", handlers.VendorMe)
			vendor.PUT("/profile", handlers.VendorProfileUpdate)
			vendor.POST("/media", handlers.VendorMediaUpdate)
			vendor.PUT("/working-hours", handlers.VendorWorkingHoursUpdate)
			vendor.PUT("/settings", handlers.VendorSettingsUpdate)
			vendor.GET("/status", handlers.VendorStatus)
			vendor.POST("/status", handlers.VendorStatusToggle)

			// Branches (multi-location)
			vendor.GET("/branches", handlers.VendorBranchList)
			vendor.POST("/branches", handlers.VendorBranchCreate)
			vendor.GET("/branches/:id", handlers.VendorBranchGet)
			vendor.PUT("/branches/:id", handlers.VendorBranchUpdate)
			vendor.DELETE("/branches/:id", handlers.VendorBranchDelete)
			vendor.POST("/branches/:id/toggle", handlers.VendorBranchToggle)
			vendor.GET("/branches/:id/employees", handlers.VendorBranchEmployees)

			// Employees (staff)
			vendor.GET("/employees", handlers.VendorEmployeeList)
			vendor.POST("/employees", handlers.VendorEmployeeCreate)
			vendor.GET("/employees/:id", handlers.VendorEmployeeGet)
			vendor.PUT("/employees/:id", handlers.VendorEmployeeUpdate)
			vendor.DELETE("/employees/:id", handlers.VendorEmployeeDelete)
			vendor.POST("/employees/:id/toggle", handlers.VendorEmployeeToggle)
			vendor.POST("/employees/:id/shift/start", handlers.VendorEmployeeShiftStart)
			vendor.POST("/employees/:id/shift/end", handlers.VendorEmployeeShiftEnd)

			// Product catalog
			vendor.GET("/products", handlers.VendorProductList)
			vendor.POST("/products", handlers.VendorProductCreate)
			vendor.GET("/products/:id", handlers.VendorProductGet)
			vendor.PUT("/products/:id", handlers.VendorProductUpdate)
			vendor.DELETE("/products/:id", handlers.VendorProductDelete)
			vendor.POST("/products/:id/archive", handlers.VendorProductArchive)
			vendor.POST("/products/:id/unarchive", handlers.VendorProductUnarchive)

			// Bulk product operations
			vendor.POST("/products/bulk-update", handlers.VendorBulkUpdate)
			vendor.POST("/inventory/bulk-stock", handlers.VendorBulkStockUpdate)

			// Variants
			vendor.GET("/products/:product_id/variants", handlers.VendorVariantList)
			vendor.POST("/products/:product_id/variants", handlers.VendorVariantCreate)
			vendor.PUT("/products/:product_id/variants/:id", handlers.VendorVariantUpdate)
			vendor.DELETE("/products/:product_id/variants/:id", handlers.VendorVariantDelete)

			// Inventory
			vendor.GET("/inventory", handlers.VendorInventoryList)
			vendor.POST("/inventory/adjust", handlers.VendorStockAdjustment)
			vendor.GET("/inventory/low-stock", handlers.VendorLowStockAlerts)

			// Market/Store Inventory Extensions (Phase 1)
			vendor.GET("/inventory/expiring", handlers.VendorExpiringProducts)
			vendor.GET("/inventory/reorder-needed", handlers.VendorReorderNeeded)

			// Orders
			vendor.GET("/orders", handlers.VendorOrderList)
			vendor.GET("/orders/:id", handlers.VendorOrderGet)
			vendor.POST("/orders/simple", handlers.VendorOrderSimpleCreate)
			vendor.PUT("/orders/:id/status", handlers.VendorOrderStatusUpdate)

			// Order items (kitchen/display workflow)
			vendor.GET("/orders/:order_id/items", handlers.VendorOrderItemList)
			vendor.PUT("/orders/:order_id/items/:item_id", handlers.VendorOrderItemUpdate)
			vendor.POST("/orders/:order_id/items/:item_id/fire", handlers.VendorOrderItemFire)
			vendor.POST("/orders/:order_id/items/:item_id/prepare", handlers.VendorOrderItemPrepare)
			vendor.POST("/orders/:order_id/items/:item_id/ready", handlers.VendorOrderItemReady)
			vendor.POST("/orders/:order_id/items/:item_id/serve", handlers.VendorOrderItemServe)
			vendor.POST("/orders/:order_id/items/:item_id/void", handlers.VendorOrderItemVoid)

			// Order claims/disputes
			vendor.GET("/claims", handlers.VendorClaimList)
			vendor.GET("/claims/:id", handlers.VendorClaimGet)
			vendor.POST("/claims/:id/respond", handlers.VendorClaimRespond)
			vendor.PUT("/claims/:id/resolve", handlers.VendorClaimResolve)

			// Finance: earnings & payouts
			vendor.GET("/finance/summary", handlers.VendorEarningsSummary)
			vendor.GET("/finance/earnings", handlers.VendorEarningsList)
			vendor.POST("/finance/payouts", handlers.VendorPayoutCreate)
			vendor.GET("/finance/payouts", handlers.VendorPayoutList)
			vendor.GET("/finance/payouts/:id", handlers.VendorPayoutGet)

			// Coupons
			vendor.GET("/coupons", handlers.VendorCouponList)
			vendor.POST("/coupons", handlers.VendorCouponCreate)
			vendor.GET("/coupons/:id", handlers.VendorCouponGet)
			vendor.PUT("/coupons/:id", handlers.VendorCouponUpdate)
			vendor.DELETE("/coupons/:id", handlers.VendorCouponDelete)
			vendor.GET("/coupons/usage", handlers.VendorCouponUsage)

			// Reviews
			vendor.GET("/reviews", handlers.VendorReviewList)
			vendor.GET("/reviews/:id", handlers.VendorReviewGet)
			vendor.POST("/reviews/:id/reply", handlers.VendorReviewReply)
			vendor.PUT("/reviews/:id/moderate", handlers.VendorReviewModerate)
			vendor.GET("/reviews/stats", handlers.VendorReviewStats)

			// Dashboard & analytics
			vendor.GET("/dashboard", handlers.VendorDashboard)
			vendor.GET("/dashboard/sales-trend", handlers.VendorSalesTrend)

			// Reports
			vendor.GET("/reports/sales", handlers.VendorSalesReport)
			vendor.GET("/reports/products", handlers.VendorProductPerformanceReport)
			vendor.GET("/reports/earnings", handlers.VendorEarningsReport)

			// Market/Store Inventory Reports (Phase 1)
			vendor.GET("/reports/inventory-valuation", handlers.VendorInventoryValuation)
			vendor.GET("/reports/stock-turnover", handlers.VendorStockTurnover)
			vendor.GET("/reports/expiring-products", handlers.VendorExpiringProducts)
			vendor.GET("/reports/reorder-needed", handlers.VendorReorderNeeded)

			// Staff roles
			vendor.GET("/staff/roles", handlers.VendorStaffRoleList)
			vendor.POST("/staff/roles", handlers.VendorStaffRoleCreate)
			vendor.GET("/staff/roles/:id", handlers.VendorStaffRoleGet)
			vendor.PUT("/staff/roles/:id", handlers.VendorStaffRoleUpdate)
			vendor.DELETE("/staff/roles/:id", handlers.VendorStaffRoleDelete)

			// API keys
			vendor.GET("/api-keys", handlers.VendorAPIKeyList)
			vendor.POST("/api-keys", handlers.VendorAPIKeyCreate)
			vendor.POST("/api-keys/:id/revoke", handlers.VendorAPIKeyRevoke)
			vendor.POST("/api-keys/:id/rotate", handlers.VendorAPIKeyRotate)

			// Returns / refunds
			vendor.GET("/returns", handlers.VendorReturnList)
			vendor.GET("/returns/:id", handlers.VendorReturnGet)
			vendor.PUT("/returns/:id/resolve", handlers.VendorReturnResolve)

			// Delivery origin, zones, rates, calls
			vendor.GET("/delivery/origin", handlers.VendorDeliveryOrigin)

			vendor.GET("/delivery/zones", handlers.VendorDeliveryZoneList)
			vendor.POST("/delivery/zones", handlers.VendorDeliveryZoneCreate)
			vendor.GET("/delivery/zones/:id", handlers.VendorDeliveryZoneGet)
			vendor.PUT("/delivery/zones/:id", handlers.VendorDeliveryZoneUpdate)
			vendor.DELETE("/delivery/zones/:id", handlers.VendorDeliveryZoneDelete)

			vendor.GET("/delivery/rates", handlers.VendorDeliveryRateList)
			vendor.POST("/delivery/rates", handlers.VendorDeliveryRateCreate)
			vendor.GET("/delivery/rates/:id", handlers.VendorDeliveryRateGet)
			vendor.PUT("/delivery/rates/:id", handlers.VendorDeliveryRateUpdate)
			vendor.DELETE("/delivery/rates/:id", handlers.VendorDeliveryRateDelete)
			vendor.POST("/delivery/rates/calculate", handlers.VendorDeliveryPriceCalculate)

			vendor.GET("/delivery/calls", handlers.VendorDeliveryCallList)
			vendor.POST("/delivery/calls", handlers.VendorDeliveryCallCreate)
			vendor.GET("/delivery/calls/:id", handlers.VendorDeliveryCallGet)
			vendor.PUT("/delivery/calls/:id/status", handlers.VendorDeliveryCallUpdateStatus)

			// Delivery agents (courier control)
			vendor.GET("/delivery/agents", handlers.VendorDeliveryAgentList)
			vendor.POST("/delivery/agents", handlers.VendorDeliveryAgentCreate)
			vendor.GET("/delivery/agents/:id", handlers.VendorDeliveryAgentGet)
			vendor.PUT("/delivery/agents/:id", handlers.VendorDeliveryAgentUpdate)
			vendor.PUT("/delivery/agents/:id/status", handlers.VendorDeliveryAgentStatusUpdate)
			vendor.DELETE("/delivery/agents/:id", handlers.VendorDeliveryAgentDelete)
			vendor.PUT("/delivery/agents/:id/location", handlers.VendorDeliveryAgentLocationUpdate)
			vendor.POST("/delivery/agents/assign", handlers.VendorDeliveryAgentAssign)
			vendor.POST("/delivery/agents/:id/unassign", handlers.VendorDeliveryAgentUnassign)
			vendor.GET("/delivery/agents/:id/stats", handlers.VendorDeliveryAgentStats)

			// Logistics businesses (IsLogistics=true) - delivery rates & calls
			vendor.GET("/delivery/logistics-businesses", handlers.VendorLogisticsBusinessRateList)
			vendor.POST("/delivery/logistics-businesses/:logisticsBusinessId/calls", handlers.VendorLogisticsDeliveryCallCreate)

			// Subscription & billing
			vendor.GET("/subscription", handlers.VendorSubscriptionGet)
			vendor.GET("/subscription/plans", handlers.VendorSubscriptionPlans)
			vendor.POST("/subscription", handlers.VendorSubscriptionRequest)
			vendor.POST("/subscription/cancel", handlers.VendorSubscriptionCancel)
			vendor.GET("/subscription/invoices", handlers.VendorSubscriptionInvoices)
			vendor.POST("/subscription/switch", handlers.VendorSubscriptionSwitch)

			// Platform delivery rate calculation (no business scope - platform rates only)
			group.POST("/delivery/rates/calculate", handlers.PlatformDeliveryPriceCalculate)

			// Reference data: locations (GET only)
			vendor.GET("/locations/countries", handlers.VendorCountryList)
			vendor.GET("/locations/countries/:id", handlers.VendorCountryGet)
			vendor.GET("/locations/states", handlers.VendorStateList)
			vendor.GET("/locations/states/:id", handlers.VendorStateGet)
			vendor.GET("/locations/cities", handlers.VendorCityList)
			vendor.GET("/locations/cities/:id", handlers.VendorCityGet)
			vendor.GET("/locations/districts", handlers.VendorDistrictList)
			vendor.GET("/locations/districts/:id", handlers.VendorDistrictGet)
			vendor.GET("/locations/villages", handlers.VendorVillageList)
			vendor.GET("/locations/villages/:id", handlers.VendorVillageGet)
			vendor.GET("/locations/streets", handlers.VendorStreetList)
			vendor.GET("/locations/streets/:id", handlers.VendorStreetGet)
			vendor.GET("/locations/locations", handlers.VendorLocationList)
			vendor.GET("/locations/locations/:id", handlers.VendorLocationGet)

			// Reference data: currencies & rates (GET only)
			vendor.GET("/currencies", handlers.VendorCurrencyList)
			vendor.GET("/currencies/:id", handlers.VendorCurrencyGet)
			vendor.GET("/currency-rates", handlers.VendorCurrencyRateList)
			vendor.GET("/currency-rates/:id", handlers.VendorCurrencyRateGet)

			// Notifications (business-scoped, GET only)
			vendor.GET("/notifications", handlers.VendorNotificationList)
			vendor.GET("/notifications/:id", handlers.VendorNotificationGet)
			vendor.GET("/notifications/preferences", handlers.VendorNotificationPreferenceGet)
		}

		// ---------------------------------------------------------------
		// Admin: vendor payout processing (admin only)
		// ---------------------------------------------------------------
		adminVendor := group.Group("/admin/vendor")
		adminVendor.Use(middleware.RequireAuth(), middleware.RequireAdmin())
		{
			adminVendor.GET("/payouts", handlers.AdminVendorPayoutList)
			adminVendor.PUT("/payouts/:id/process", handlers.AdminVendorPayoutProcess)
		}

		// ---------------------------------------------------------------
		// Admin: cron job management (admin only)
		// ---------------------------------------------------------------
		adminCron := group.Group("/admin/cron")
		adminCron.Use(middleware.RequireAuth(), middleware.RequireAdmin())
		{
			adminCron.GET("/", handlers.AdminCronList)
			adminCron.POST("/:name/enable", handlers.AdminCronEnable)
			adminCron.POST("/:name/disable", handlers.AdminCronDisable)
			adminCron.POST("/:name/run", handlers.AdminCronRun)
		}
	}

	// Mount on both /api (used by desktop business client) and /api/v1.
	registerBusinessRoutes(r.Group("/api"))
	registerBusinessRoutes(r.Group("/api/v1"))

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
