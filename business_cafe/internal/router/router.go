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

// Setup configures the Gin router with business cafe authentication, RBAC permission-protected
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

	registerBusinessCafeRoutes := func(group *gin.RouterGroup) {
		group.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "caravan-business-cafe-api"})
		})

		group.GET("/ws", handleWebSocket)

		// Public Business Cafe Auth endpoints
		group.POST("/business-cafe/login", handlers.BusinessCafeLogin)
		group.POST("/business-cafe/refresh", handlers.RefreshTokenHandler)
		group.POST("/business-cafe/password/forgot", handlers.BusinessCafeForgotPassword)
		group.POST("/business-cafe/password/verify-otp", handlers.BusinessCafeVerifyResetOTP)
		group.POST("/business-cafe/password/reset", handlers.BusinessCafeResetPassword)

		group.POST("/auth/login", handlers.BusinessCafeLogin)
		group.POST("/auth/refresh-token", handlers.RefreshTokenHandler)
		group.POST("/auth/password/forgot", handlers.BusinessCafeForgotPassword)
		group.POST("/auth/password/verify-otp", handlers.BusinessCafeVerifyResetOTP)
		group.POST("/auth/password/reset", handlers.BusinessCafeResetPassword)

		// Public Terms & Conditions (for Customer, Business, Delivery apps)
		group.GET("/public/terms-and-conditions", handlers.PublicListTermsAndConditions)
		group.GET("/public/terms-and-conditions/:audience/html", handlers.PublicRenderTermsHTML)

		// Public Onboarding (vendor applications)
		group.POST("/business-cafe/applications", handlers.CafeApplicationCreate)
		group.POST("/auth/applications", handlers.CafeApplicationCreate)

		// Public Subscription Plans (no auth required - reference data)
		group.GET("/public/subscription-plans", handlers.PublicSubscriptionPlanList)
		group.GET("/public/subscription-plans/:id_or_slug", handlers.PublicSubscriptionPlanGet)
		group.GET("/public/subscription-plans/business-type/:business_type_id", handlers.PublicSubscriptionPlanByBusinessType)
		group.GET("/public/subscription-plans/business-types", handlers.PublicSubscriptionPlanBusinessTypes)

		// Protected Business Cafe routes
		cafe := group.Group("/business-cafe")
		cafe.Use(middleware.RequireAuth(), middleware.RequireBusinessCafe())
		{
			// Profile & Authentication
			cafe.GET("/me", handlers.BusinessCafeMe)
			cafe.PUT("/me/password", handlers.BusinessCafeChangePassword)
			cafe.POST("/logout", handlers.BusinessCafeLogout)

			// ---------------------------------------------------------------
			// Vendor / Seller Panel (scoped to the authenticated cafe)
			// ---------------------------------------------------------------
			vendor := cafe.Group("/vendor")
			{
				// Onboarding & KYC
				vendor.POST("/applications", handlers.CafeApplicationCreate)
				vendor.GET("/applications", handlers.CafeApplicationList)
				vendor.GET("/applications/:id", handlers.CafeApplicationGet)
				vendor.POST("/applications/:id/documents", handlers.CafeDocumentUpload)
				vendor.GET("/applications/:id/documents", handlers.CafeDocumentList)

				// Profile & settings
				vendor.GET("/me", handlers.CafeMe)
				vendor.PUT("/profile", handlers.CafeProfileUpdate)
				vendor.POST("/media", handlers.CafeMediaUpdate)
				vendor.PUT("/working-hours", handlers.CafeWorkingHoursUpdate)
				vendor.PUT("/settings", handlers.CafeSettingsUpdate)
				vendor.GET("/status", handlers.CafeStatus)
				vendor.POST("/status", handlers.CafeStatusToggle)

				// Branches (multi-location)
				vendor.GET("/branches", handlers.CafeBranchList)
				vendor.POST("/branches", handlers.CafeBranchCreate)
				vendor.GET("/branches/:id", handlers.CafeBranchGet)
				vendor.PUT("/branches/:id", handlers.CafeBranchUpdate)
				vendor.DELETE("/branches/:id", handlers.CafeBranchDelete)
				vendor.POST("/branches/:id/toggle", handlers.CafeBranchToggle)
				vendor.GET("/branches/:id/employees", handlers.CafeBranchEmployees)

				// Employees (staff)
				vendor.GET("/employees", handlers.CafeEmployeeList)
				vendor.POST("/employees", handlers.CafeEmployeeCreate)
				vendor.GET("/employees/:id", handlers.CafeEmployeeGet)
				vendor.PUT("/employees/:id", handlers.CafeEmployeeUpdate)
				vendor.DELETE("/employees/:id", handlers.CafeEmployeeDelete)
				vendor.POST("/employees/:id/toggle", handlers.CafeEmployeeToggle)
				vendor.POST("/employees/:id/shift/start", handlers.CafeEmployeeShiftStart)
				vendor.POST("/employees/:id/shift/end", handlers.CafeEmployeeShiftEnd)

				// Product catalog
				vendor.GET("/products", handlers.CafeProductList)
				vendor.POST("/products", handlers.CafeProductCreate)
				vendor.GET("/products/:id", handlers.CafeProductGet)
				vendor.PUT("/products/:id", handlers.CafeProductUpdate)
				vendor.DELETE("/products/:id", handlers.CafeProductDelete)
				vendor.POST("/products/:id/archive", handlers.CafeProductArchive)
				vendor.POST("/products/:id/unarchive", handlers.CafeProductUnarchive)

				// Bulk product operations
				vendor.POST("/products/bulk-update", handlers.CafeBulkUpdate)
				vendor.POST("/inventory/bulk-stock", handlers.CafeBulkStockUpdate)

				// Variants
				vendor.GET("/products/:product_id/variants", handlers.CafeVariantList)
				vendor.POST("/products/:product_id/variants", handlers.CafeVariantCreate)
				vendor.PUT("/products/:product_id/variants/:id", handlers.CafeVariantUpdate)
				vendor.DELETE("/products/:product_id/variants/:id", handlers.CafeVariantDelete)

				// Inventory
				vendor.GET("/inventory", handlers.CafeInventoryList)
				vendor.POST("/inventory/adjust", handlers.CafeStockAdjustment)
				vendor.GET("/inventory/low-stock", handlers.CafeLowStockAlerts)

				// Market/Store Inventory Extensions
				vendor.GET("/inventory/expiring", handlers.CafeExpiringProducts)
				vendor.GET("/inventory/reorder-needed", handlers.CafeReorderNeeded)

				// Orders
				vendor.GET("/orders", handlers.CafeOrderList)
				vendor.GET("/orders/:id", handlers.CafeOrderGet)
				vendor.POST("/orders/simple", handlers.CafeOrderSimpleCreate)
				vendor.PUT("/orders/:id/status", handlers.CafeOrderStatusUpdate)

				// Order items (kitchen/display workflow)
				vendor.GET("/orders/:order_id/items", handlers.CafeOrderItemList)
				vendor.PUT("/orders/:order_id/items/:item_id", handlers.CafeOrderItemUpdate)
				vendor.POST("/orders/:order_id/items/:item_id/fire", handlers.CafeOrderItemFire)
				vendor.POST("/orders/:order_id/items/:item_id/prepare", handlers.CafeOrderItemPrepare)
				vendor.POST("/orders/:order_id/items/:item_id/ready", handlers.CafeOrderItemReady)
				vendor.POST("/orders/:order_id/items/:item_id/serve", handlers.CafeOrderItemServe)
				vendor.POST("/orders/:order_id/items/:item_id/void", handlers.CafeOrderItemVoid)

				// Finance: earnings & payouts
				vendor.GET("/finance/summary", handlers.CafeEarningsSummary)
				vendor.GET("/finance/earnings", handlers.CafeEarningsList)
				vendor.POST("/finance/payouts", handlers.CafePayoutCreate)
				vendor.GET("/finance/payouts", handlers.CafePayoutList)
				vendor.GET("/finance/payouts/:id", handlers.CafePayoutGet)

				// Coupons
				vendor.GET("/coupons", handlers.CafeCouponList)
				vendor.POST("/coupons", handlers.CafeCouponCreate)
				vendor.GET("/coupons/:id", handlers.CafeCouponGet)
				vendor.PUT("/coupons/:id", handlers.CafeCouponUpdate)
				vendor.DELETE("/coupons/:id", handlers.CafeCouponDelete)
				vendor.GET("/coupons/usage", handlers.CafeCouponUsage)

				// Reviews
				vendor.GET("/reviews", handlers.CafeReviewList)
				vendor.GET("/reviews/:id", handlers.CafeReviewGet)
				vendor.POST("/reviews/:id/reply", handlers.CafeReviewReply)
				vendor.PUT("/reviews/:id/moderate", handlers.CafeReviewModerate)
				vendor.GET("/reviews/stats", handlers.CafeReviewStats)

				// Dashboard & analytics
				vendor.GET("/dashboard", handlers.CafeDashboard)
				vendor.GET("/dashboard/sales-trend", handlers.CafeSalesTrend)

				// Reports
				vendor.GET("/reports/sales", handlers.CafeSalesReport)
				vendor.GET("/reports/products", handlers.CafeProductPerformanceReport)
				vendor.GET("/reports/earnings", handlers.CafeEarningsReport)
				vendor.GET("/reports/inventory-valuation", handlers.CafeInventoryValuation)
				vendor.GET("/reports/stock-turnover", handlers.CafeStockTurnover)

				// Staff roles
				vendor.GET("/staff/roles", handlers.CafeStaffRoleList)
				vendor.POST("/staff/roles", handlers.CafeStaffRoleCreate)
				vendor.GET("/staff/roles/:id", handlers.CafeStaffRoleGet)
				vendor.PUT("/staff/roles/:id", handlers.CafeStaffRoleUpdate)
				vendor.DELETE("/staff/roles/:id", handlers.CafeStaffRoleDelete)

				// API keys
				vendor.GET("/api-keys", handlers.CafeAPIKeyList)
				vendor.POST("/api-keys", handlers.CafeAPIKeyCreate)
				vendor.POST("/api-keys/:id/revoke", handlers.CafeAPIKeyRevoke)
				vendor.POST("/api-keys/:id/rotate", handlers.CafeAPIKeyRotate)

				// Returns / refunds
				vendor.GET("/returns", handlers.CafeReturnList)
				vendor.GET("/returns/:id", handlers.CafeReturnGet)
				vendor.PUT("/returns/:id/resolve", handlers.CafeReturnRespond)

				// Delivery origin, zones, rates, calls
				vendor.GET("/delivery/origin", handlers.CafeDeliveryOrigin)
				vendor.POST("/delivery/origin", handlers.CafeDeliveryOrigin)

				vendor.GET("/delivery/zones", handlers.CafeDeliveryZoneList)
				vendor.GET("/delivery/zones/:id", handlers.CafeDeliveryZoneGet)

				vendor.GET("/delivery/rates", handlers.CafeDeliveryRateList)
				vendor.POST("/delivery/rates", handlers.CafeDeliveryRateCreate)
				vendor.GET("/delivery/rates/:id", handlers.CafeDeliveryRateGet)
				vendor.PUT("/delivery/rates/:id", handlers.CafeDeliveryRateUpdate)
				vendor.DELETE("/delivery/rates/:id", handlers.CafeDeliveryRateDelete)
				vendor.POST("/delivery/rates/calculate", handlers.CafeDeliveryPriceCalculate)

				vendor.GET("/delivery/calls", handlers.CafeDeliveryCallList)
				vendor.POST("/delivery/calls", handlers.CafeDeliveryCallCreate)
				vendor.GET("/delivery/calls/:id", handlers.CafeDeliveryCallGet)
				vendor.PUT("/delivery/calls/:id/status", handlers.CafeDeliveryCallUpdateStatus)

				// Delivery agents (courier control)
				vendor.GET("/delivery/agents", handlers.CafeDeliveryAgentList)
				vendor.POST("/delivery/agents", handlers.CafeDeliveryAgentCreate)
				vendor.GET("/delivery/agents/:id", handlers.CafeDeliveryAgentGet)
				vendor.PUT("/delivery/agents/:id", handlers.CafeDeliveryAgentUpdate)
				vendor.PUT("/delivery/agents/:id/status", handlers.CafeDeliveryAgentStatusUpdate)
				vendor.DELETE("/delivery/agents/:id", handlers.CafeDeliveryAgentDelete)
				vendor.PUT("/delivery/agents/:id/location", handlers.CafeDeliveryAgentLocationUpdate)
				vendor.POST("/delivery/agents/assign", handlers.CafeDeliveryAgentAssign)
				vendor.POST("/delivery/agents/:id/unassign", handlers.CafeDeliveryAgentUnassign)
				vendor.GET("/delivery/agents/:id/stats", handlers.CafeDeliveryAgentStats)

				// Logistics businesses (IsLogistics=true) - delivery rates & calls
				vendor.GET("/delivery/logistics-businesses", handlers.CafeLogisticsBusinessRateList)
				vendor.POST("/delivery/logistics-businesses/:logisticsBusinessId/calls", handlers.CafeLogisticsDeliveryCallCreate)

				// Subscription & billing
				vendor.GET("/subscription", handlers.CafeSubscriptionGet)
				vendor.GET("/subscription/plans", handlers.CafeSubscriptionPlans)
				vendor.POST("/subscription", handlers.CafeSubscriptionRequest)
				vendor.POST("/subscription/cancel", handlers.CafeSubscriptionCancel)
				vendor.GET("/subscription/invoices", handlers.CafeSubscriptionInvoices)
				vendor.POST("/subscription/switch", handlers.CafeSubscriptionSwitch)

				// Reference data: locations (GET only)
				vendor.GET("/locations/countries", handlers.CafeCountryList)
				vendor.GET("/locations/countries/:id", handlers.CafeCountryGet)
				vendor.GET("/locations/states", handlers.CafeStateList)
				vendor.GET("/locations/states/:id", handlers.CafeStateGet)
				vendor.GET("/locations/cities", handlers.CafeCityList)
				vendor.GET("/locations/cities/:id", handlers.CafeCityGet)
				vendor.GET("/locations/districts", handlers.CafeDistrictList)
				vendor.GET("/locations/districts/:id", handlers.CafeDistrictGet)
				vendor.GET("/locations/villages", handlers.CafeVillageList)
				vendor.GET("/locations/villages/:id", handlers.CafeVillageGet)
				vendor.GET("/locations/streets", handlers.CafeStreetList)
				vendor.GET("/locations/streets/:id", handlers.CafeStreetGet)
				vendor.GET("/locations/locations", handlers.CafeLocationList)
				vendor.GET("/locations/locations/:id", handlers.CafeLocationGet)

				// Reference data: currencies & rates (GET only)
				vendor.GET("/currencies", handlers.CafeCurrencyList)
				vendor.GET("/currencies/:id", handlers.CafeCurrencyGet)
				vendor.GET("/currency-rates", handlers.CafeCurrencyRateList)
				vendor.GET("/currency-rates/:id", handlers.CafeCurrencyRateGet)

				// Notifications (business-scoped, GET only)
				vendor.GET("/notifications", handlers.CafeNotificationList)
				vendor.GET("/notifications/:id", handlers.CafeNotificationGet)
				vendor.GET("/notifications/preferences", handlers.CafeNotificationPreferenceGet)
			}
		}
	}

	// Mount on both /api (used by desktop admin client) and /api/v1.
	registerBusinessCafeRoutes(r.Group("/api"))
	registerBusinessCafeRoutes(r.Group("/api/v1"))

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
