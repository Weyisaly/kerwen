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

	registerBusinessPharmacyRoutes := func(group *gin.RouterGroup) {
		group.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "caravan-business-pharmacy-api"})
		})

		group.GET("/ws", handleWebSocket)

		// Public Business Pharmacy Auth endpoints
		group.POST("/business-pharmacy/login", handlers.BusinessPharmacyLogin)
		group.POST("/business-pharmacy/refresh", handlers.RefreshTokenHandler)
		group.POST("/business-pharmacy/password/forgot", handlers.BusinessPharmacyForgotPassword)
		group.POST("/business-pharmacy/password/verify-otp", handlers.BusinessPharmacyVerifyResetOTP)
		group.POST("/business-pharmacy/password/reset", handlers.BusinessPharmacyResetPassword)

		group.POST("/auth/login", handlers.BusinessPharmacyLogin)
		group.POST("/auth/refresh-token", handlers.RefreshTokenHandler)
		group.POST("/auth/password/forgot", handlers.BusinessPharmacyForgotPassword)
		group.POST("/auth/password/verify-otp", handlers.BusinessPharmacyVerifyResetOTP)
		group.POST("/auth/password/reset", handlers.BusinessPharmacyResetPassword)

		// Public Terms & Conditions (for Customer, Business, Delivery apps)
		group.GET("/public/terms-and-conditions", handlers.PublicListTermsAndConditions)
		group.GET("/public/terms-and-conditions/:audience/html", handlers.PublicRenderTermsHTML)

		// Public Onboarding (vendor applications)
		group.POST("/business-pharmacy/applications", handlers.PharmacyApplicationCreate)
		group.POST("/auth/applications", handlers.PharmacyApplicationCreate)

		// Public Subscription Plans (no auth required - reference data)
		group.GET("/public/subscription-plans", handlers.PublicSubscriptionPlanList)
		group.GET("/public/subscription-plans/:id_or_slug", handlers.PublicSubscriptionPlanGet)
		group.GET("/public/subscription-plans/business-type/:business_type_id", handlers.PublicSubscriptionPlanByBusinessType)
		group.GET("/public/subscription-plans/business-types", handlers.PublicSubscriptionPlanBusinessTypes)

		// Protected Business Pharmacy routes
		pharmacy := group.Group("/business-pharmacy")
		pharmacy.Use(middleware.RequireAuth(), middleware.RequireBusinessPharmacy())
		{
			// Profile & Authentication
			pharmacy.GET("/me", handlers.BusinessPharmacyMe)
			pharmacy.PUT("/me/password", handlers.BusinessPharmacyChangePassword)
			pharmacy.POST("/logout", handlers.BusinessPharmacyLogout)

			// ---------------------------------------------------------------
			// Vendor / Seller Panel (scoped to the authenticated pharmacy)
			// ---------------------------------------------------------------
			vendor := pharmacy.Group("/vendor")
			{
				// Onboarding & KYC
				vendor.POST("/applications", handlers.PharmacyApplicationCreate)
				vendor.GET("/applications", handlers.PharmacyApplicationList)
				vendor.GET("/applications/:id", handlers.PharmacyApplicationGet)
				vendor.POST("/applications/:id/documents", handlers.PharmacyDocumentUpload)
				vendor.GET("/applications/:id/documents", handlers.PharmacyDocumentList)

				// Profile & settings
				vendor.GET("/me", handlers.PharmacyMe)
				vendor.PUT("/profile", handlers.PharmacyProfileUpdate)
				vendor.POST("/media", handlers.PharmacyMediaUpdate)
				vendor.PUT("/working-hours", handlers.PharmacyWorkingHoursUpdate)
				vendor.PUT("/settings", handlers.PharmacySettingsUpdate)
				vendor.GET("/status", handlers.PharmacyStatus)
				vendor.POST("/status", handlers.PharmacyStatusToggle)

				// Branches (multi-location)
				vendor.GET("/branches", handlers.PharmacyBranchList)
				vendor.POST("/branches", handlers.PharmacyBranchCreate)
				vendor.GET("/branches/:id", handlers.PharmacyBranchGet)
				vendor.PUT("/branches/:id", handlers.PharmacyBranchUpdate)
				vendor.DELETE("/branches/:id", handlers.PharmacyBranchDelete)
				vendor.POST("/branches/:id/toggle", handlers.PharmacyBranchToggle)
				vendor.GET("/branches/:id/employees", handlers.PharmacyBranchEmployees)

				// Employees (staff)
				vendor.GET("/employees", handlers.PharmacyEmployeeList)
				vendor.POST("/employees", handlers.PharmacyEmployeeCreate)
				vendor.GET("/employees/:id", handlers.PharmacyEmployeeGet)
				vendor.PUT("/employees/:id", handlers.PharmacyEmployeeUpdate)
				vendor.DELETE("/employees/:id", handlers.PharmacyEmployeeDelete)
				vendor.POST("/employees/:id/toggle", handlers.PharmacyEmployeeToggle)
				vendor.POST("/employees/:id/shift/start", handlers.PharmacyEmployeeShiftStart)
				vendor.POST("/employees/:id/shift/end", handlers.PharmacyEmployeeShiftEnd)

				// Product catalog
				vendor.GET("/products", handlers.PharmacyProductList)
				vendor.POST("/products", handlers.PharmacyProductCreate)
				vendor.GET("/products/:id", handlers.PharmacyProductGet)
				vendor.PUT("/products/:id", handlers.PharmacyProductUpdate)
				vendor.DELETE("/products/:id", handlers.PharmacyProductDelete)
				vendor.POST("/products/:id/archive", handlers.PharmacyProductArchive)
				vendor.POST("/products/:id/unarchive", handlers.PharmacyProductUnarchive)

				// Bulk product operations
				vendor.POST("/products/bulk-update", handlers.PharmacyBulkUpdate)
				vendor.POST("/inventory/bulk-stock", handlers.PharmacyBulkStockUpdate)

				// Variants
				vendor.GET("/products/:product_id/variants", handlers.PharmacyVariantList)
				vendor.POST("/products/:product_id/variants", handlers.PharmacyVariantCreate)
				vendor.PUT("/products/:product_id/variants/:id", handlers.PharmacyVariantUpdate)
				vendor.DELETE("/products/:product_id/variants/:id", handlers.PharmacyVariantDelete)

				// Inventory
				vendor.GET("/inventory", handlers.PharmacyInventoryList)
				vendor.POST("/inventory/adjust", handlers.PharmacyStockAdjustment)
				vendor.GET("/inventory/low-stock", handlers.PharmacyLowStockAlerts)

				// Market/Store Inventory Extensions
				vendor.GET("/inventory/expiring", handlers.PharmacyExpiringProducts)
				vendor.GET("/inventory/reorder-needed", handlers.PharmacyReorderNeeded)

				// Orders
				vendor.GET("/orders", handlers.PharmacyOrderList)
				vendor.GET("/orders/:id", handlers.PharmacyOrderGet)
				vendor.POST("/orders/simple", handlers.PharmacyOrderSimpleCreate)
				vendor.PUT("/orders/:id/status", handlers.PharmacyOrderStatusUpdate)

				// Order items (kitchen/display workflow)
				vendor.GET("/orders/:order_id/items", handlers.PharmacyOrderItemList)
				vendor.GET("/orders/:order_id/items/:id", handlers.PharmacyOrderItemGet)
				vendor.POST("/orders/:order_id/items", handlers.PharmacyOrderItemCreate)
				vendor.PUT("/orders/:order_id/items/:id", handlers.PharmacyOrderItemUpdate)
				vendor.POST("/orders/:order_id/items/:id/fire", handlers.PharmacyOrderItemFire)
				vendor.POST("/orders/:order_id/items/:id/prepare", handlers.PharmacyOrderItemPrepare)
				vendor.POST("/orders/:order_id/items/:id/ready", handlers.PharmacyOrderItemReady)
				vendor.POST("/orders/:order_id/items/:id/serve", handlers.PharmacyOrderItemServe)
				vendor.POST("/orders/:order_id/items/:id/void", handlers.PharmacyOrderItemVoid)

				// Finance: earnings & payouts
				vendor.GET("/finance/summary", handlers.PharmacyEarningsSummary)
				vendor.GET("/finance/earnings", handlers.PharmacyEarningsList)
				vendor.POST("/finance/payouts", handlers.PharmacyPayoutCreate)
				vendor.GET("/finance/payouts", handlers.PharmacyPayoutList)
				vendor.GET("/finance/payouts/:id", handlers.PharmacyPayoutGet)

				// Coupons
				vendor.GET("/coupons", handlers.PharmacyCouponList)
				vendor.POST("/coupons", handlers.PharmacyCouponCreate)
				vendor.GET("/coupons/:id", handlers.PharmacyCouponGet)
				vendor.PUT("/coupons/:id", handlers.PharmacyCouponUpdate)
				vendor.DELETE("/coupons/:id", handlers.PharmacyCouponDelete)
				vendor.GET("/coupons/usage", handlers.PharmacyCouponUsage)

				// Reviews
				vendor.GET("/reviews", handlers.PharmacyReviewList)
				vendor.GET("/reviews/:id", handlers.PharmacyReviewGet)
				vendor.POST("/reviews/:id/reply", handlers.PharmacyReviewReply)
				vendor.PUT("/reviews/:id/moderate", handlers.PharmacyReviewModerate)
				vendor.GET("/reviews/stats", handlers.PharmacyReviewStats)

				// Dashboard & analytics
				vendor.GET("/dashboard", handlers.PharmacyDashboard)
				vendor.GET("/dashboard/sales-trend", handlers.PharmacySalesTrend)

				// Reports
				vendor.GET("/reports/sales", handlers.PharmacySalesReport)
				vendor.GET("/reports/products", handlers.PharmacyProductPerformanceReport)
				vendor.GET("/reports/earnings", handlers.PharmacyEarningsReport)
				vendor.GET("/reports/inventory-valuation", handlers.PharmacyInventoryValuation)
				vendor.GET("/reports/stock-turnover", handlers.PharmacyStockTurnover)

				// Staff roles
				vendor.GET("/staff/roles", handlers.PharmacyStaffRoleList)
				vendor.POST("/staff/roles", handlers.PharmacyStaffRoleCreate)
				vendor.GET("/staff/roles/:id", handlers.PharmacyStaffRoleGet)
				vendor.PUT("/staff/roles/:id", handlers.PharmacyStaffRoleUpdate)
				vendor.DELETE("/staff/roles/:id", handlers.PharmacyStaffRoleDelete)

				// API keys
				vendor.GET("/api-keys", handlers.PharmacyAPIKeyList)
				vendor.POST("/api-keys", handlers.PharmacyAPIKeyCreate)
				vendor.POST("/api-keys/:id/revoke", handlers.PharmacyAPIKeyRevoke)
				vendor.POST("/api-keys/:id/rotate", handlers.PharmacyAPIKeyRotate)

				// Returns / refunds
				vendor.GET("/returns", handlers.PharmacyReturnList)
				vendor.GET("/returns/:id", handlers.PharmacyReturnGet)
				vendor.PUT("/returns/:id/resolve", handlers.PharmacyReturnRespond)

				// Delivery origin, zones, rates, calls
				vendor.GET("/delivery/origin", handlers.PharmacyDeliveryOrigin)
				vendor.POST("/delivery/origin", handlers.PharmacyDeliveryOrigin)

				vendor.GET("/delivery/zones", handlers.PharmacyDeliveryZoneList)
				vendor.GET("/delivery/zones/:id", handlers.PharmacyDeliveryZoneGet)

				vendor.GET("/delivery/rates", handlers.PharmacyDeliveryRateList)
				vendor.POST("/delivery/rates", handlers.PharmacyDeliveryRateCreate)
				vendor.GET("/delivery/rates/:id", handlers.PharmacyDeliveryRateGet)
				vendor.PUT("/delivery/rates/:id", handlers.PharmacyDeliveryRateUpdate)
				vendor.DELETE("/delivery/rates/:id", handlers.PharmacyDeliveryRateDelete)
				vendor.POST("/delivery/rates/calculate", handlers.PharmacyDeliveryPriceCalculate)

				vendor.GET("/delivery/calls", handlers.PharmacyDeliveryCallList)
				vendor.POST("/delivery/calls", handlers.PharmacyDeliveryCallCreate)
				vendor.GET("/delivery/calls/:id", handlers.PharmacyDeliveryCallGet)
				vendor.PUT("/delivery/calls/:id/status", handlers.PharmacyDeliveryCallUpdateStatus)

				// Delivery agents (courier control)
				vendor.GET("/delivery/agents", handlers.PharmacyDeliveryAgentList)
				vendor.POST("/delivery/agents", handlers.PharmacyDeliveryAgentCreate)
				vendor.GET("/delivery/agents/:id", handlers.PharmacyDeliveryAgentGet)
				vendor.PUT("/delivery/agents/:id", handlers.PharmacyDeliveryAgentUpdate)
				vendor.PUT("/delivery/agents/:id/status", handlers.PharmacyDeliveryAgentStatusUpdate)
				vendor.DELETE("/delivery/agents/:id", handlers.PharmacyDeliveryAgentDelete)
				vendor.PUT("/delivery/agents/:id/location", handlers.PharmacyDeliveryAgentLocationUpdate)
				vendor.POST("/delivery/agents/assign", handlers.PharmacyDeliveryAgentAssign)
				vendor.POST("/delivery/agents/:id/unassign", handlers.PharmacyDeliveryAgentUnassign)
				vendor.GET("/delivery/agents/:id/stats", handlers.PharmacyDeliveryAgentStats)

				// Logistics businesses (IsLogistics=true) - delivery rates & calls
				vendor.GET("/delivery/logistics-businesses", handlers.PharmacyLogisticsBusinessRateList)
				vendor.POST("/delivery/logistics-businesses/:logisticsBusinessId/calls", handlers.PharmacyLogisticsDeliveryCallCreate)

				// Subscription & billing
				vendor.GET("/subscription", handlers.PharmacySubscriptionGet)
				vendor.GET("/subscription/plans", handlers.PharmacySubscriptionPlans)
				vendor.POST("/subscription", handlers.PharmacySubscriptionRequest)
				vendor.POST("/subscription/cancel", handlers.PharmacySubscriptionCancel)
				vendor.GET("/subscription/invoices", handlers.PharmacySubscriptionInvoices)
				vendor.POST("/subscription/switch", handlers.PharmacySubscriptionSwitch)

				// Reference data: locations (GET only)
				vendor.GET("/locations/countries", handlers.PharmacyCountryList)
				vendor.GET("/locations/countries/:id", handlers.PharmacyCountryGet)
				vendor.GET("/locations/states", handlers.PharmacyStateList)
				vendor.GET("/locations/states/:id", handlers.PharmacyStateGet)
				vendor.GET("/locations/cities", handlers.PharmacyCityList)
				vendor.GET("/locations/cities/:id", handlers.PharmacyCityGet)
				vendor.GET("/locations/districts", handlers.PharmacyDistrictList)
				vendor.GET("/locations/districts/:id", handlers.PharmacyDistrictGet)
				vendor.GET("/locations/villages", handlers.PharmacyVillageList)
				vendor.GET("/locations/villages/:id", handlers.PharmacyVillageGet)
				vendor.GET("/locations/streets", handlers.PharmacyStreetList)
				vendor.GET("/locations/streets/:id", handlers.PharmacyStreetGet)
				vendor.GET("/locations/locations", handlers.PharmacyLocationList)
				vendor.GET("/locations/locations/:id", handlers.PharmacyLocationGet)

				// Reference data: currencies & rates (GET only)
				vendor.GET("/currencies", handlers.PharmacyCurrencyList)
				vendor.GET("/currencies/:id", handlers.PharmacyCurrencyGet)
				vendor.GET("/currency-rates", handlers.PharmacyCurrencyRateList)
				vendor.GET("/currency-rates/:id", handlers.PharmacyCurrencyRateGet)

				// Notifications (business-scoped, GET only)
				vendor.GET("/notifications", handlers.PharmacyNotificationList)
				vendor.GET("/notifications/:id", handlers.PharmacyNotificationGet)
				vendor.GET("/notifications/preferences", handlers.PharmacyNotificationPreferenceGet)
			}
		}
	}

	// Mount on both /api (used by desktop admin client) and /api/v1.
	registerBusinessPharmacyRoutes(r.Group("/api"))
	registerBusinessPharmacyRoutes(r.Group("/api/v1"))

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
