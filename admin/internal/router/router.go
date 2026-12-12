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

// Setup configures the Gin router with admin authentication, RBAC permission-protected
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

	registerAdminRoutes := func(group *gin.RouterGroup) {
		group.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "caravan-admin-api"})
		})

		group.GET("/ws", handleWebSocket)

		// Public Admin Auth endpoints
		group.POST("/admin/login", handlers.AdminLogin)
		group.POST("/admin/refresh", handlers.RefreshTokenHandler)
		group.POST("/auth/refresh-token", handlers.RefreshTokenHandler)

		// Public Terms & Conditions (for Customer, Business, Delivery apps)
		group.GET("/public/terms-and-conditions", handlers.PublicListTermsAndConditions)
		group.GET("/public/terms-and-conditions/:audience/html", handlers.PublicRenderTermsHTML)

		// Protected Admin routes (requires valid JWT + active Admin in DB)
		admin := group.Group("/admin")
		admin.Use(middleware.RequireAuth(), middleware.RequireAdmin())
		{
			// Self-service authenticated admin endpoints
			admin.GET("/me", handlers.AdminMe)
			admin.PUT("/me/password", handlers.AdminChangePassword)
			admin.POST("/logout", handlers.AdminLogout)

			// Permissions & Role Presets (permission-gated)
			admin.GET("/permissions", middleware.RequireAdminPermission("permissions.read", "admins.read"), handlers.ListPermissions)
			admin.POST("/permissions", middleware.RequireAdminPermission("permissions.write"), handlers.CreatePermission)
			admin.PUT("/permissions/:id", middleware.RequireAdminPermission("permissions.write"), handlers.UpdatePermission)
			admin.DELETE("/permissions/:id", middleware.RequireAdminPermission("permissions.write"), handlers.DeletePermission)
			admin.GET("/roles/presets", middleware.RequireAdminPermission("permissions.read", "admins.read"), handlers.ListRolePresets)

			// Administrator Accounts & Permission Assignment (permission-gated)
			admin.GET("/admins", middleware.RequireAdminPermission("admins.read"), handlers.ListAdmins)
			admin.GET("/admins/:id", middleware.RequireAdminPermission("admins.read"), handlers.GetAdmin)
			admin.POST("/admins", middleware.RequireAdminPermission("admins.create"), handlers.CreateAdmin)
			admin.PUT("/admins/:id", middleware.RequireAdminPermission("admins.update"), handlers.UpdateAdmin)
			admin.PUT("/admins/:id/permissions", middleware.RequireAdminPermission("permissions.assign", "admins.update"), handlers.AssignAdminPermissions)

			// Finance & Earnings Dashboard (requires finance.read; super_admin & finance_manager)
			admin.GET("/dashboard/earnings", middleware.RequireAdminPermission("finance.read"), handlers.GetEarningDashboard)

			// Business Accounts & Overview (permission-gated)
			admin.GET("/businesses/overview", middleware.RequireAdminPermission("users.read"), handlers.GetBusinessOverview)
			admin.GET("/business-accounts", middleware.RequireAdminPermission("users.read"), handlers.ListBusinessAccounts)
			admin.GET("/business-accounts/:id", middleware.RequireAdminPermission("users.read"), handlers.GetBusinessAccount)
			admin.POST("/business-accounts", middleware.RequireAdminPermission("users.create"), handlers.CreateBusinessAccount)
			admin.PUT("/business-accounts/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateBusinessAccount)
			admin.DELETE("/business-accounts/:id", middleware.RequireAdminPermission("users.delete"), handlers.DeleteBusinessAccount)

			// Business Account API Keys (requires users.read / users.update)
			admin.GET("/api-keys", middleware.RequireAdminPermission("users.read"), handlers.ListBusinessAPIKeys)
			admin.GET("/business-accounts/:id/api-keys", middleware.RequireAdminPermission("users.read"), handlers.ListBusinessAPIKeys)
			admin.POST("/business-accounts/:id/api-keys", middleware.RequireAdminPermission("users.update"), handlers.CreateBusinessAPIKey)
			admin.PUT("/api-keys/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateBusinessAPIKey)
			admin.DELETE("/api-keys/:id", middleware.RequireAdminPermission("users.update"), handlers.DeleteBusinessAPIKey)

			// Domain Overviews (permission-gated)
			admin.GET("/admins/overview", middleware.RequireAdminPermission("admins.read"), handlers.GetAdminOverview)
			admin.GET("/customers/overview", middleware.RequireAdminPermission("users.read"), handlers.GetCustomerOverview)
			admin.GET("/delivery-agents/overview", middleware.RequireAdminPermission("users.read"), handlers.GetDeliveryAgentOverview)
			admin.GET("/business-branches/overview", middleware.RequireAdminPermission("users.read"), handlers.GetBusinessBranchOverview)
			admin.GET("/business-employees/overview", middleware.RequireAdminPermission("users.read"), handlers.GetBusinessEmployeeOverview)
			admin.GET("/products/overview", middleware.RequireAdminPermission("products.read"), handlers.GetProductOverview)
			admin.GET("/orders/overview", middleware.RequireAdminPermission("orders.read"), handlers.GetOrderOverview)
			admin.GET("/delivery/overview", middleware.RequireAdminPermission("delivery_agent.read"), handlers.GetDeliveryOverview)
			admin.GET("/subscriptions/overview", middleware.RequireAdminPermission("subscriptions.read"), handlers.GetSubscriptionOverview)
			admin.GET("/ads/overview", middleware.RequireAdminPermission("ads.read"), handlers.GetAdOverview)
			admin.GET("/feedback/overview", middleware.RequireAdminPermission("feedback.read"), handlers.GetFeedbackOverview)
			admin.GET("/finance/b2b/overview", middleware.RequireAdminPermission("finance.read"), handlers.GetFinanceB2BOverview)
			admin.GET("/location/overview", middleware.RequireAdminPermission("location.read"), handlers.GetLocationOverview)
			admin.GET("/notifications/overview", middleware.RequireAdminPermission("notifications.read"), handlers.GetNotificationOverview)
			admin.GET("/system/overview", middleware.RequireAdminPermission("system.read"), handlers.GetSystemOverview)
			admin.GET("/system/security-overview", middleware.RequireAdminPermission("system.read"), handlers.GetSystemSecurityOverview)

			// Paginated List Endpoints (uniform PaginatedResponse, per-model advanced filters)
			// Users & Staff
			admin.GET("/business-categories", middleware.RequireAdminPermission("users.read"), handlers.ListBusinessCategories)
			admin.GET("/business-types", middleware.RequireAdminPermission("users.read"), handlers.ListBusinessTypes)
			admin.GET("/business-branches", middleware.RequireAdminPermission("users.read"), handlers.ListBusinessBranches)
			admin.GET("/business-employees", middleware.RequireAdminPermission("users.read"), handlers.ListBusinessEmployees)
			admin.GET("/customers", middleware.RequireAdminPermission("users.read"), handlers.ListCustomers)
			admin.GET("/delivery-agents", middleware.RequireAdminPermission("users.read"), handlers.ListDeliveryAgents)
			admin.GET("/user-addresses", middleware.RequireAdminPermission("users.read"), handlers.ListUserAddresses)
			admin.GET("/customer-devices", middleware.RequireAdminPermission("users.read"), handlers.ListCustomerDevices)
			admin.GET("/family-members", middleware.RequireAdminPermission("users.read"), handlers.ListFamilyMembers)
			admin.GET("/shared-addresses", middleware.RequireAdminPermission("users.read"), handlers.ListSharedAddresses)
			admin.GET("/employee-shifts", middleware.RequireAdminPermission("users.read"), handlers.ListEmployeeShifts)
			admin.GET("/employee-breaks", middleware.RequireAdminPermission("users.read"), handlers.ListEmployeeBreaks)
			admin.GET("/employee-devices", middleware.RequireAdminPermission("users.read"), handlers.ListEmployeeDevices)
			admin.GET("/employee-offline-events", middleware.RequireAdminPermission("users.read"), handlers.ListEmployeeOfflineEvents)
			admin.GET("/dining-tables", middleware.RequireAdminPermission("users.read"), handlers.ListDiningTables)
			admin.GET("/kitchen-stations", middleware.RequireAdminPermission("users.read"), handlers.ListKitchenStations)
			admin.GET("/cash-drawer-sessions", middleware.RequireAdminPermission("users.read"), handlers.ListCashDrawerSessions)
			admin.GET("/cash-drawer-events", middleware.RequireAdminPermission("users.read"), handlers.ListCashDrawerEvents)
			admin.GET("/operator-callbacks", middleware.RequireAdminPermission("users.read"), handlers.ListOperatorCallbacks)
			admin.GET("/manager-approvals", middleware.RequireAdminPermission("users.read"), handlers.ListManagerApprovals)
			admin.GET("/loyalty-programs", middleware.RequireAdminPermission("users.read"), handlers.ListLoyaltyPrograms)
			admin.GET("/preferred-logistics", middleware.RequireAdminPermission("users.read"), handlers.ListPreferredLogistics)
			admin.GET("/support-ticket-replies", middleware.RequireAdminPermission("users.read"), handlers.ListSupportTicketReplies)
			admin.GET("/payroll-runs", middleware.RequireAdminPermission("users.read"), handlers.ListPayrollRuns)
			admin.GET("/payroll-items", middleware.RequireAdminPermission("users.read"), handlers.ListPayrollItems)
			admin.GET("/merchant-broadcasts", middleware.RequireAdminPermission("users.read"), handlers.ListMerchantBroadcasts)
			admin.GET("/b2b-cart-items", middleware.RequireAdminPermission("users.read"), handlers.ListB2BCartItems)
			admin.GET("/b2b-rfqs", middleware.RequireAdminPermission("users.read"), handlers.ListB2BRFQs)
			admin.GET("/b2b-offers", middleware.RequireAdminPermission("users.read"), handlers.ListB2BOffers)

			// Products
			admin.GET("/product-types", middleware.RequireAdminPermission("products.read"), handlers.ListProductTypes)
			admin.GET("/product-categories", middleware.RequireAdminPermission("products.read"), handlers.ListProductCategories)
			admin.GET("/product-attributes", middleware.RequireAdminPermission("products.read"), handlers.ListProductAttributes)
			admin.GET("/brands", middleware.RequireAdminPermission("products.read"), handlers.ListBrands)
			admin.GET("/products", middleware.RequireAdminPermission("products.read"), handlers.ListProducts)
			admin.GET("/product-variants", middleware.RequireAdminPermission("products.read"), handlers.ListProductVariants)

			// Orders
			admin.GET("/orders", middleware.RequireAdminPermission("orders.read"), handlers.ListOrders)
			admin.GET("/order-items", middleware.RequireAdminPermission("orders.read"), handlers.ListOrderItems)
			admin.GET("/order-status-histories", middleware.RequireAdminPermission("orders.read"), handlers.ListOrderStatusHistories)
			admin.GET("/recently-viewed", middleware.RequireAdminPermission("orders.read"), handlers.ListRecentlyViewed)
			admin.GET("/search-histories", middleware.RequireAdminPermission("orders.read"), handlers.ListSearchHistories)
			admin.GET("/product-alerts", middleware.RequireAdminPermission("orders.read"), handlers.ListProductAlerts)
			admin.GET("/recurring-lists", middleware.RequireAdminPermission("orders.read"), handlers.ListRecurringLists)
			admin.GET("/recurring-list-items", middleware.RequireAdminPermission("orders.read"), handlers.ListRecurringListItems)
			admin.GET("/saved-routes", middleware.RequireAdminPermission("orders.read"), handlers.ListSavedRoutes)
			admin.GET("/delivery-stops", middleware.RequireAdminPermission("orders.read"), handlers.ListDeliveryStops)
			admin.GET("/order-claims", middleware.RequireAdminPermission("orders.read"), handlers.ListOrderClaims)
			admin.GET("/customer-reports", middleware.RequireAdminPermission("orders.read"), handlers.ListCustomerReports)

			// Delivery
			admin.GET("/delivery-zones", middleware.RequireAdminPermission("delivery_agent.read"), handlers.ListDeliveryZones)
			admin.GET("/delivery-agent-zones", middleware.RequireAdminPermission("delivery_agent.read"), handlers.ListDeliveryAgentZones)
			admin.GET("/business-delivery-zones", middleware.RequireAdminPermission("delivery_agent.read"), handlers.ListBusinessDeliveryZones)
			admin.GET("/delivery-rates", middleware.RequireAdminPermission("delivery_agent.read"), handlers.ListDeliveryRates)
			admin.GET("/delivery-calls", middleware.RequireAdminPermission("delivery_agent.read"), handlers.ListDeliveryCalls)

			// Finance
			admin.GET("/b2b-credit-agreements", middleware.RequireAdminPermission("finance.read"), handlers.ListB2BCreditAgreements)

			// Subscriptions
			admin.GET("/subscription-plans", middleware.RequireAdminPermission("subscriptions.read"), handlers.ListSubscriptionPlans)
			admin.GET("/business-subscriptions", middleware.RequireAdminPermission("subscriptions.read"), handlers.ListBusinessSubscriptions)
			admin.GET("/subscription-invoices", middleware.RequireAdminPermission("subscriptions.read"), handlers.ListSubscriptionInvoices)
			admin.GET("/delivery-agent-subscription-plans", middleware.RequireAdminPermission("subscriptions.read"), handlers.ListDeliveryAgentSubscriptionPlans)
			admin.GET("/delivery-agent-subscriptions", middleware.RequireAdminPermission("subscriptions.read"), handlers.ListDeliveryAgentSubscriptions)
			admin.GET("/delivery-agent-subscription-invoices", middleware.RequireAdminPermission("subscriptions.read"), handlers.ListDeliveryAgentSubscriptionInvoices)

			// Advertisements
			admin.GET("/ad-placements", middleware.RequireAdminPermission("ads.read"), handlers.ListAdPlacements)
			admin.GET("/advertisements", middleware.RequireAdminPermission("ads.read"), handlers.ListAdvertisements)
			admin.GET("/ad-interactions", middleware.RequireAdminPermission("ads.read"), handlers.ListAdInteractions)

			// Feedback
			admin.GET("/reviews", middleware.RequireAdminPermission("feedback.read"), handlers.ListReviews)
			admin.GET("/platform-feedbacks", middleware.RequireAdminPermission("feedback.read"), handlers.ListPlatformFeedbacks)

			// Location & Currencies
			admin.GET("/currencies", middleware.RequireAdminPermission("location.read"), handlers.ListCurrencies)
			admin.GET("/currency-rates", middleware.RequireAdminPermission("location.read"), handlers.ListCurrencyRates)
			admin.GET("/countries", middleware.RequireAdminPermission("location.read"), handlers.ListCountries)
			admin.GET("/states", middleware.RequireAdminPermission("location.read"), handlers.ListStates)
			admin.GET("/cities", middleware.RequireAdminPermission("location.read"), handlers.ListCities)
			admin.GET("/districts", middleware.RequireAdminPermission("location.read"), handlers.ListDistricts)
			admin.GET("/villages", middleware.RequireAdminPermission("location.read"), handlers.ListVillages)
			admin.GET("/streets", middleware.RequireAdminPermission("location.read"), handlers.ListStreets)
			admin.GET("/locations", middleware.RequireAdminPermission("location.read"), handlers.ListLocations)

			// Notifications
			admin.GET("/notifications", middleware.RequireAdminPermission("notifications.read"), handlers.ListNotifications)
			admin.GET("/notification-preferences", middleware.RequireAdminPermission("notifications.read"), handlers.ListNotificationPreferences)

			// System
			admin.GET("/activity-logs", middleware.RequireAdminPermission("system.read"), handlers.ListActivityLogs)
			admin.GET("/active-otps", middleware.RequireAdminPermission("system.read"), handlers.ListActiveOTPs)

			// Create Endpoints (multipart/form-data + JSON, WebP images & HLS .m3u8 video conversion)
			// Users & Staff
			admin.POST("/business-categories", middleware.RequireAdminPermission("users.create"), handlers.CreateBusinessCategory)
			admin.POST("/business-types", middleware.RequireAdminPermission("users.create"), handlers.CreateBusinessType)
			admin.POST("/business-branches", middleware.RequireAdminPermission("users.create"), handlers.CreateBusinessBranch)
			admin.POST("/business-employees", middleware.RequireAdminPermission("users.create"), handlers.CreateBusinessEmployee)
			admin.POST("/customers", middleware.RequireAdminPermission("users.create"), handlers.CreateCustomer)
			admin.POST("/delivery-agents", middleware.RequireAdminPermission("users.create"), handlers.CreateDeliveryAgent)
			admin.POST("/user-addresses", middleware.RequireAdminPermission("users.create"), handlers.CreateUserAddress)
			admin.POST("/customer-devices", middleware.RequireAdminPermission("users.create"), handlers.CreateCustomerDevice)
			admin.POST("/family-members", middleware.RequireAdminPermission("users.create"), handlers.CreateFamilyMember)
			admin.POST("/shared-addresses", middleware.RequireAdminPermission("users.create"), handlers.CreateSharedAddress)
			admin.POST("/employee-shifts", middleware.RequireAdminPermission("users.create"), handlers.CreateEmployeeShift)
			admin.POST("/employee-breaks", middleware.RequireAdminPermission("users.create"), handlers.CreateEmployeeBreak)
			admin.POST("/employee-devices", middleware.RequireAdminPermission("users.create"), handlers.CreateEmployeeDevice)
			admin.POST("/employee-offline-events", middleware.RequireAdminPermission("users.create"), handlers.CreateEmployeeOfflineEvent)
			admin.POST("/dining-tables", middleware.RequireAdminPermission("users.create"), handlers.CreateDiningTable)
			admin.POST("/kitchen-stations", middleware.RequireAdminPermission("users.create"), handlers.CreateKitchenStation)
			admin.POST("/cash-drawer-sessions", middleware.RequireAdminPermission("users.create"), handlers.CreateCashDrawerSession)
			admin.POST("/cash-drawer-events", middleware.RequireAdminPermission("users.create"), handlers.CreateCashDrawerEvent)
			admin.POST("/operator-callbacks", middleware.RequireAdminPermission("users.create"), handlers.CreateOperatorCallback)
			admin.POST("/manager-approvals", middleware.RequireAdminPermission("users.create"), handlers.CreateManagerApproval)
			admin.POST("/loyalty-programs", middleware.RequireAdminPermission("users.create"), handlers.CreateLoyaltyProgram)
			admin.POST("/preferred-logistics", middleware.RequireAdminPermission("users.create"), handlers.CreatePreferredLogistics)
			admin.POST("/support-ticket-replies", middleware.RequireAdminPermission("users.create"), handlers.CreateSupportTicketReply)
			admin.POST("/payroll-runs", middleware.RequireAdminPermission("users.create"), handlers.CreatePayrollRun)
			admin.POST("/payroll-items", middleware.RequireAdminPermission("users.create"), handlers.CreatePayrollItem)
			admin.POST("/merchant-broadcasts", middleware.RequireAdminPermission("users.create"), handlers.CreateMerchantBroadcast)
			admin.POST("/b2b-cart-items", middleware.RequireAdminPermission("users.create"), handlers.CreateB2BCartItem)
			admin.POST("/b2b-rfqs", middleware.RequireAdminPermission("users.create"), handlers.CreateB2BRFQ)
			admin.POST("/b2b-offers", middleware.RequireAdminPermission("users.create"), handlers.CreateB2BOffer)

			// Products
			admin.POST("/product-types", middleware.RequireAdminPermission("products.create"), handlers.CreateProductType)
			admin.POST("/product-categories", middleware.RequireAdminPermission("products.create"), handlers.CreateProductCategory)
			admin.POST("/product-attributes", middleware.RequireAdminPermission("products.create"), handlers.CreateProductAttribute)
			admin.POST("/brands", middleware.RequireAdminPermission("products.create"), handlers.CreateBrand)
			admin.POST("/products", middleware.RequireAdminPermission("products.create"), handlers.CreateProduct)
			admin.POST("/product-variants", middleware.RequireAdminPermission("products.create"), handlers.CreateProductVariant)

			// Orders
			admin.POST("/orders", middleware.RequireAdminPermission("orders.create"), handlers.CreateOrder)
			admin.POST("/order-items", middleware.RequireAdminPermission("orders.create"), handlers.CreateOrderItem)
			admin.POST("/order-status-histories", middleware.RequireAdminPermission("orders.create"), handlers.CreateOrderStatusHistory)
			admin.POST("/recently-viewed", middleware.RequireAdminPermission("orders.create"), handlers.CreateRecentlyViewed)
			admin.POST("/search-histories", middleware.RequireAdminPermission("orders.create"), handlers.CreateSearchHistory)
			admin.POST("/product-alerts", middleware.RequireAdminPermission("orders.create"), handlers.CreateProductAlert)
			admin.POST("/recurring-lists", middleware.RequireAdminPermission("orders.create"), handlers.CreateRecurringList)
			admin.POST("/recurring-list-items", middleware.RequireAdminPermission("orders.create"), handlers.CreateRecurringListItem)
			admin.POST("/saved-routes", middleware.RequireAdminPermission("orders.create"), handlers.CreateSavedRoute)
			admin.POST("/delivery-stops", middleware.RequireAdminPermission("orders.create"), handlers.CreateDeliveryStop)
			admin.POST("/order-claims", middleware.RequireAdminPermission("orders.create"), handlers.CreateOrderClaim)
			admin.POST("/customer-reports", middleware.RequireAdminPermission("orders.create"), handlers.CreateCustomerReport)

			// Delivery
			admin.POST("/delivery-zones", middleware.RequireAdminPermission("delivery_agent.create"), handlers.CreateDeliveryZone)
			admin.POST("/delivery-agent-zones", middleware.RequireAdminPermission("delivery_agent.create"), handlers.CreateDeliveryAgentZone)
			admin.POST("/business-delivery-zones", middleware.RequireAdminPermission("delivery_agent.create"), handlers.CreateBusinessDeliveryZone)
			admin.POST("/delivery-rates", middleware.RequireAdminPermission("delivery_agent.create"), handlers.CreateDeliveryRate)
			admin.POST("/delivery-calls", middleware.RequireAdminPermission("delivery_agent.create"), handlers.CreateDeliveryCall)

			// Finance
			admin.POST("/b2b-credit-agreements", middleware.RequireAdminPermission("finance.create"), handlers.CreateB2BCreditAgreement)

			// Subscriptions
			admin.POST("/subscription-plans", middleware.RequireAdminPermission("subscriptions.create"), handlers.CreateSubscriptionPlan)
			admin.POST("/business-subscriptions", middleware.RequireAdminPermission("subscriptions.create"), handlers.CreateBusinessSubscription)
			admin.POST("/subscription-invoices", middleware.RequireAdminPermission("subscriptions.create"), handlers.CreateSubscriptionInvoice)
			admin.POST("/delivery-agent-subscription-plans", middleware.RequireAdminPermission("subscriptions.create"), handlers.CreateDeliveryAgentSubscriptionPlan)
			admin.POST("/delivery-agent-subscriptions", middleware.RequireAdminPermission("subscriptions.create"), handlers.CreateDeliveryAgentSubscription)
			admin.POST("/delivery-agent-subscription-invoices", middleware.RequireAdminPermission("subscriptions.create"), handlers.CreateDeliveryAgentSubscriptionInvoice)

			// Advertisements
			admin.POST("/ad-placements", middleware.RequireAdminPermission("ads.create"), handlers.CreateAdPlacement)
			admin.POST("/advertisements", middleware.RequireAdminPermission("ads.create"), handlers.CreateAdvertisement)
			admin.POST("/ad-interactions", middleware.RequireAdminPermission("ads.create"), handlers.CreateAdInteraction)

			// Feedback
			admin.POST("/reviews", middleware.RequireAdminPermission("feedback.create"), handlers.CreateReview)
			admin.POST("/platform-feedbacks", middleware.RequireAdminPermission("feedback.create"), handlers.CreatePlatformFeedback)

			// Location & Currencies
			admin.POST("/currencies", middleware.RequireAdminPermission("location.create"), handlers.CreateCurrency)
			admin.POST("/currency-rates", middleware.RequireAdminPermission("location.create"), handlers.CreateCurrencyRate)
			admin.POST("/countries", middleware.RequireAdminPermission("location.create"), handlers.CreateCountry)
			admin.POST("/states", middleware.RequireAdminPermission("location.create"), handlers.CreateState)
			admin.POST("/cities", middleware.RequireAdminPermission("location.create"), handlers.CreateCity)
			admin.POST("/districts", middleware.RequireAdminPermission("location.create"), handlers.CreateDistrict)
			admin.POST("/villages", middleware.RequireAdminPermission("location.create"), handlers.CreateVillage)
			admin.POST("/streets", middleware.RequireAdminPermission("location.create"), handlers.CreateStreet)
			admin.POST("/locations", middleware.RequireAdminPermission("location.create"), handlers.CreateLocation)

			// Notifications
			admin.POST("/notifications", middleware.RequireAdminPermission("notifications.create"), handlers.CreateNotification)
			admin.POST("/notification-preferences", middleware.RequireAdminPermission("notifications.create"), handlers.CreateNotificationPreference)

			// System
			admin.POST("/active-otps", middleware.RequireAdminPermission("system.create"), handlers.CreateActiveOTP)

			// Update Endpoints (PATCH & PUT, multipart/form-data + JSON, WebP images & HLS .m3u8 video conversion)
			// Users & Staff
			admin.PUT("/business-categories/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateBusinessCategory)
			admin.PUT("/business-types/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateBusinessType)
			admin.PUT("/business-branches/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateBusinessBranch)
			admin.PUT("/business-employees/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateBusinessEmployee)
			admin.PUT("/customers/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateCustomer)
			admin.PUT("/delivery-agents/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateDeliveryAgent)
			admin.PUT("/user-addresses/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateUserAddress)
			admin.PUT("/customer-devices/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateCustomerDevice)
			admin.PUT("/family-members/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateFamilyMember)
			admin.PUT("/shared-addresses/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateSharedAddress)
			admin.PUT("/employee-shifts/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateEmployeeShift)
			admin.PUT("/employee-breaks/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateEmployeeBreak)
			admin.PUT("/employee-devices/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateEmployeeDevice)
			admin.PUT("/employee-offline-events/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateEmployeeOfflineEvent)
			admin.PUT("/dining-tables/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateDiningTable)
			admin.PUT("/kitchen-stations/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateKitchenStation)
			admin.PUT("/cash-drawer-sessions/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateCashDrawerSession)
			admin.PUT("/cash-drawer-events/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateCashDrawerEvent)
			admin.PUT("/operator-callbacks/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateOperatorCallback)
			admin.PUT("/manager-approvals/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateManagerApproval)
			admin.PUT("/loyalty-programs/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateLoyaltyProgram)
			admin.PUT("/preferred-logistics/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdatePreferredLogistics)
			admin.PUT("/support-ticket-replies/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateSupportTicketReply)
			admin.PUT("/payroll-runs/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdatePayrollRun)
			admin.PUT("/payroll-items/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdatePayrollItem)
			admin.PUT("/merchant-broadcasts/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateMerchantBroadcast)
			admin.PUT("/b2b-cart-items/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateB2BCartItem)
			admin.PUT("/b2b-rfqs/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateB2BRFQ)
			admin.PUT("/b2b-offers/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateB2BOffer)

			// Products
			admin.PUT("/product-types/:id", middleware.RequireAdminPermission("products.update"), handlers.UpdateProductType)
			admin.PUT("/product-categories/:id", middleware.RequireAdminPermission("products.update"), handlers.UpdateProductCategory)
			admin.PUT("/product-attributes/:id", middleware.RequireAdminPermission("products.update"), handlers.UpdateProductAttribute)
			admin.PUT("/brands/:id", middleware.RequireAdminPermission("products.update"), handlers.UpdateBrand)
			admin.PUT("/products/:id", middleware.RequireAdminPermission("products.update"), handlers.UpdateProduct)
			admin.PUT("/product-variants/:id", middleware.RequireAdminPermission("products.update"), handlers.UpdateProductVariant)

			// Orders
			admin.PUT("/orders/:id", middleware.RequireAdminPermission("orders.update"), handlers.UpdateOrder)
			admin.PUT("/order-items/:id", middleware.RequireAdminPermission("orders.update"), handlers.UpdateOrderItem)
			admin.PUT("/order-status-histories/:id", middleware.RequireAdminPermission("orders.update"), handlers.UpdateOrderStatusHistory)
			admin.PUT("/recently-viewed/:id", middleware.RequireAdminPermission("orders.update"), handlers.UpdateRecentlyViewed)
			admin.PUT("/search-histories/:id", middleware.RequireAdminPermission("orders.update"), handlers.UpdateSearchHistory)
			admin.PUT("/product-alerts/:id", middleware.RequireAdminPermission("orders.update"), handlers.UpdateProductAlert)
			admin.PUT("/recurring-lists/:id", middleware.RequireAdminPermission("orders.update"), handlers.UpdateRecurringList)
			admin.PUT("/recurring-list-items/:id", middleware.RequireAdminPermission("orders.update"), handlers.UpdateRecurringListItem)
			admin.PUT("/saved-routes/:id", middleware.RequireAdminPermission("orders.update"), handlers.UpdateSavedRoute)
			admin.PUT("/delivery-stops/:id", middleware.RequireAdminPermission("orders.update"), handlers.UpdateDeliveryStop)
			admin.PUT("/order-claims/:id", middleware.RequireAdminPermission("orders.update"), handlers.UpdateOrderClaim)
			admin.PUT("/customer-reports/:id", middleware.RequireAdminPermission("orders.update"), handlers.UpdateCustomerReport)

			// Delivery
			admin.PUT("/delivery-zones/:id", middleware.RequireAdminPermission("delivery_agent.update"), handlers.UpdateDeliveryZone)
			admin.PUT("/delivery-agent-zones/:id", middleware.RequireAdminPermission("delivery_agent.update"), handlers.UpdateDeliveryAgentZone)
			admin.PUT("/business-delivery-zones/:id", middleware.RequireAdminPermission("delivery_agent.update"), handlers.UpdateBusinessDeliveryZone)
			admin.PUT("/delivery-rates/:id", middleware.RequireAdminPermission("delivery_agent.update"), handlers.UpdateDeliveryRate)
			admin.PUT("/delivery-calls/:id", middleware.RequireAdminPermission("delivery_agent.update"), handlers.UpdateDeliveryCall)

			// Finance
			admin.PUT("/b2b-credit-agreements/:id", middleware.RequireAdminPermission("finance.update"), handlers.UpdateB2BCreditAgreement)

			// Subscriptions
			admin.PUT("/subscription-plans/:id", middleware.RequireAdminPermission("subscriptions.update"), handlers.UpdateSubscriptionPlan)
			admin.PUT("/business-subscriptions/:id", middleware.RequireAdminPermission("subscriptions.update"), handlers.UpdateBusinessSubscription)
			admin.PUT("/subscription-invoices/:id", middleware.RequireAdminPermission("subscriptions.update"), handlers.UpdateSubscriptionInvoice)
			admin.PUT("/delivery-agent-subscription-plans/:id", middleware.RequireAdminPermission("subscriptions.update"), handlers.UpdateDeliveryAgentSubscriptionPlan)
			admin.PUT("/delivery-agent-subscriptions/:id", middleware.RequireAdminPermission("subscriptions.update"), handlers.UpdateDeliveryAgentSubscription)
			admin.PUT("/delivery-agent-subscription-invoices/:id", middleware.RequireAdminPermission("subscriptions.update"), handlers.UpdateDeliveryAgentSubscriptionInvoice)

			// Advertisements
			admin.PUT("/ad-placements/:id", middleware.RequireAdminPermission("ads.update"), handlers.UpdateAdPlacement)
			admin.PUT("/advertisements/:id", middleware.RequireAdminPermission("ads.update"), handlers.UpdateAdvertisement)
			admin.PUT("/ad-interactions/:id", middleware.RequireAdminPermission("ads.update"), handlers.UpdateAdInteraction)

			// Feedback
			admin.PUT("/reviews/:id", middleware.RequireAdminPermission("feedback.update"), handlers.UpdateReview)
			admin.PUT("/platform-feedbacks/:id", middleware.RequireAdminPermission("feedback.update"), handlers.UpdatePlatformFeedback)

			// Location & Currencies
			admin.PUT("/currencies/:id", middleware.RequireAdminPermission("location.update"), handlers.UpdateCurrency)
			admin.PUT("/currency-rates/:id", middleware.RequireAdminPermission("location.update"), handlers.UpdateCurrencyRate)
			admin.PUT("/countries/:id", middleware.RequireAdminPermission("location.update"), handlers.UpdateCountry)
			admin.PUT("/states/:id", middleware.RequireAdminPermission("location.update"), handlers.UpdateState)
			admin.PUT("/cities/:id", middleware.RequireAdminPermission("location.update"), handlers.UpdateCity)
			admin.PUT("/districts/:id", middleware.RequireAdminPermission("location.update"), handlers.UpdateDistrict)
			admin.PUT("/villages/:id", middleware.RequireAdminPermission("location.update"), handlers.UpdateVillage)
			admin.PUT("/streets/:id", middleware.RequireAdminPermission("location.update"), handlers.UpdateStreet)
			admin.PUT("/locations/:id", middleware.RequireAdminPermission("location.update"), handlers.UpdateLocation)

			// Notifications
			admin.PUT("/notifications/:id", middleware.RequireAdminPermission("notifications.update"), handlers.UpdateNotification)
			admin.PUT("/notification-preferences/:id", middleware.RequireAdminPermission("notifications.update"), handlers.UpdateNotificationPreference)

			// System
			admin.PUT("/active-otps/:id", middleware.RequireAdminPermission("system.update"), handlers.UpdateActiveOTP)

			// Get-By-ID Endpoints (permission-gated)
			// Users & Staff
			admin.GET("/business-categories/:id", middleware.RequireAdminPermission("users.read"), handlers.GetBusinessCategory)
			admin.GET("/business-types/:id", middleware.RequireAdminPermission("users.read"), handlers.GetBusinessType)
			admin.GET("/business-branches/:id", middleware.RequireAdminPermission("users.read"), handlers.GetBusinessBranch)
			admin.GET("/business-employees/:id", middleware.RequireAdminPermission("users.read"), handlers.GetBusinessEmployee)
			admin.GET("/customers/:id", middleware.RequireAdminPermission("users.read"), handlers.GetCustomer)
			admin.GET("/delivery-agents/:id", middleware.RequireAdminPermission("users.read"), handlers.GetDeliveryAgent)
			admin.GET("/user-addresses/:id", middleware.RequireAdminPermission("users.read"), handlers.GetUserAddress)
			admin.GET("/customer-devices/:id", middleware.RequireAdminPermission("users.read"), handlers.GetCustomerDevice)
			admin.GET("/family-members/:id", middleware.RequireAdminPermission("users.read"), handlers.GetFamilyMember)
			admin.GET("/shared-addresses/:id", middleware.RequireAdminPermission("users.read"), handlers.GetSharedAddress)
			admin.GET("/employee-shifts/:id", middleware.RequireAdminPermission("users.read"), handlers.GetEmployeeShift)
			admin.GET("/employee-breaks/:id", middleware.RequireAdminPermission("users.read"), handlers.GetEmployeeBreak)
			admin.GET("/employee-devices/:id", middleware.RequireAdminPermission("users.read"), handlers.GetEmployeeDevice)
			admin.GET("/employee-offline-events/:id", middleware.RequireAdminPermission("users.read"), handlers.GetEmployeeOfflineEvent)
			admin.GET("/dining-tables/:id", middleware.RequireAdminPermission("users.read"), handlers.GetDiningTable)
			admin.GET("/kitchen-stations/:id", middleware.RequireAdminPermission("users.read"), handlers.GetKitchenStation)
			admin.GET("/cash-drawer-sessions/:id", middleware.RequireAdminPermission("users.read"), handlers.GetCashDrawerSession)
			admin.GET("/cash-drawer-events/:id", middleware.RequireAdminPermission("users.read"), handlers.GetCashDrawerEvent)
			admin.GET("/operator-callbacks/:id", middleware.RequireAdminPermission("users.read"), handlers.GetOperatorCallback)
			admin.GET("/manager-approvals/:id", middleware.RequireAdminPermission("users.read"), handlers.GetManagerApproval)
			admin.GET("/loyalty-programs/:id", middleware.RequireAdminPermission("users.read"), handlers.GetLoyaltyProgram)
			admin.GET("/preferred-logistics/:id", middleware.RequireAdminPermission("users.read"), handlers.GetPreferredLogistics)
			admin.GET("/support-ticket-replies/:id", middleware.RequireAdminPermission("users.read"), handlers.GetSupportTicketReply)
			admin.GET("/payroll-runs/:id", middleware.RequireAdminPermission("users.read"), handlers.GetPayrollRun)
			admin.GET("/payroll-items/:id", middleware.RequireAdminPermission("users.read"), handlers.GetPayrollItem)
			admin.GET("/merchant-broadcasts/:id", middleware.RequireAdminPermission("users.read"), handlers.GetMerchantBroadcast)
			admin.GET("/b2b-cart-items/:id", middleware.RequireAdminPermission("users.read"), handlers.GetB2BCartItem)
			admin.GET("/b2b-rfqs/:id", middleware.RequireAdminPermission("users.read"), handlers.GetB2BRFQ)
			admin.GET("/b2b-offers/:id", middleware.RequireAdminPermission("users.read"), handlers.GetB2BOffer)

			// Products
			admin.GET("/product-types/:id", middleware.RequireAdminPermission("products.read"), handlers.GetProductType)
			admin.GET("/product-categories/:id", middleware.RequireAdminPermission("products.read"), handlers.GetProductCategory)
			admin.GET("/product-attributes/:id", middleware.RequireAdminPermission("products.read"), handlers.GetProductAttribute)
			admin.GET("/brands/:id", middleware.RequireAdminPermission("products.read"), handlers.GetBrand)
			admin.GET("/products/:id", middleware.RequireAdminPermission("products.read"), handlers.GetProduct)
			admin.GET("/product-variants/:id", middleware.RequireAdminPermission("products.read"), handlers.GetProductVariant)

			// Orders
			admin.GET("/orders/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetOrder)
			admin.GET("/order-items/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetOrderItem)
			admin.GET("/order-status-histories/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetOrderStatusHistory)
			admin.GET("/recently-viewed/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetRecentlyViewed)
			admin.GET("/search-histories/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetSearchHistory)
			admin.GET("/product-alerts/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetProductAlert)
			admin.GET("/recurring-lists/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetRecurringList)
			admin.GET("/recurring-list-items/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetRecurringListItem)
			admin.GET("/saved-routes/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetSavedRoute)
			admin.GET("/delivery-stops/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetDeliveryStop)
			admin.GET("/order-claims/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetOrderClaim)
			admin.GET("/customer-reports/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetCustomerReport)

			// Delivery
			admin.GET("/delivery-zones/:id", middleware.RequireAdminPermission("delivery_agent.read"), handlers.GetDeliveryZone)
			admin.GET("/delivery-agent-zones/:id", middleware.RequireAdminPermission("delivery_agent.read"), handlers.GetDeliveryAgentZone)
			admin.GET("/business-delivery-zones/:id", middleware.RequireAdminPermission("delivery_agent.read"), handlers.GetBusinessDeliveryZone)
			admin.GET("/delivery-rates/:id", middleware.RequireAdminPermission("delivery_agent.read"), handlers.GetDeliveryRate)
			admin.GET("/delivery-calls/:id", middleware.RequireAdminPermission("delivery_agent.read"), handlers.GetDeliveryCall)

			// Finance
			admin.GET("/b2b-credit-agreements/:id", middleware.RequireAdminPermission("finance.read"), handlers.GetB2BCreditAgreement)

			// Subscriptions
			admin.GET("/subscription-plans/:id", middleware.RequireAdminPermission("subscriptions.read"), handlers.GetSubscriptionPlan)
			admin.GET("/business-subscriptions/:id", middleware.RequireAdminPermission("subscriptions.read"), handlers.GetBusinessSubscription)
			admin.GET("/subscription-invoices/:id", middleware.RequireAdminPermission("subscriptions.read"), handlers.GetSubscriptionInvoice)
			admin.GET("/delivery-agent-subscription-plans/:id", middleware.RequireAdminPermission("subscriptions.read"), handlers.GetDeliveryAgentSubscriptionPlan)
			admin.GET("/delivery-agent-subscriptions/:id", middleware.RequireAdminPermission("subscriptions.read"), handlers.GetDeliveryAgentSubscription)
			admin.GET("/delivery-agent-subscription-invoices/:id", middleware.RequireAdminPermission("subscriptions.read"), handlers.GetDeliveryAgentSubscriptionInvoice)

			// Advertisements
			admin.GET("/ad-placements/:id", middleware.RequireAdminPermission("ads.read"), handlers.GetAdPlacement)
			admin.GET("/advertisements/:id", middleware.RequireAdminPermission("ads.read"), handlers.GetAdvertisement)
			admin.GET("/ad-interactions/:id", middleware.RequireAdminPermission("ads.read"), handlers.GetAdInteraction)

			// Feedback
			admin.GET("/reviews/:id", middleware.RequireAdminPermission("feedback.read"), handlers.GetReview)
			admin.GET("/platform-feedbacks/:id", middleware.RequireAdminPermission("feedback.read"), handlers.GetPlatformFeedback)

			// Location & Currencies
			admin.GET("/currencies/:id", middleware.RequireAdminPermission("location.read"), handlers.GetCurrency)
			admin.GET("/currency-rates/:id", middleware.RequireAdminPermission("location.read"), handlers.GetCurrencyRate)
			admin.GET("/countries/:id", middleware.RequireAdminPermission("location.read"), handlers.GetCountry)
			admin.GET("/states/:id", middleware.RequireAdminPermission("location.read"), handlers.GetState)
			admin.GET("/cities/:id", middleware.RequireAdminPermission("location.read"), handlers.GetCity)
			admin.GET("/districts/:id", middleware.RequireAdminPermission("location.read"), handlers.GetDistrict)
			admin.GET("/villages/:id", middleware.RequireAdminPermission("location.read"), handlers.GetVillage)
			admin.GET("/streets/:id", middleware.RequireAdminPermission("location.read"), handlers.GetStreet)
			admin.GET("/locations/:id", middleware.RequireAdminPermission("location.read"), handlers.GetLocation)

			// Notifications
			admin.GET("/notifications/:id", middleware.RequireAdminPermission("notifications.read"), handlers.GetNotification)
			admin.GET("/notification-preferences/:id", middleware.RequireAdminPermission("notifications.read"), handlers.GetNotificationPreference)

			// System & Audit
			admin.GET("/activity-logs/:id", middleware.RequireAdminPermission("system.read"), handlers.GetActivityLog)
			admin.GET("/active-otps/:id", middleware.RequireAdminPermission("system.read"), handlers.GetActiveOTP)

			// Vendor operations: onboarding, KYC, settlements, coupons, roles, and returns.
			admin.GET("/vendor/applications", middleware.RequireAdminPermission("users.read"), handlers.ListVendorApplications)
			admin.GET("/vendor/applications/:id", middleware.RequireAdminPermission("users.read"), handlers.GetVendorApplication)
			admin.POST("/vendor/applications/:id/review", middleware.RequireAdminPermission("users.update"), handlers.ReviewVendorApplication)
			admin.GET("/vendor/documents", middleware.RequireAdminPermission("users.read"), handlers.ListVendorDocuments)
			admin.GET("/vendor/documents/:id", middleware.RequireAdminPermission("users.read"), handlers.GetVendorDocument)
			admin.POST("/vendor/documents/:id/verify", middleware.RequireAdminPermission("users.update"), handlers.VerifyVendorDocument)
			admin.GET("/vendor/earnings", middleware.RequireAdminPermission("finance.read"), handlers.ListVendorEarnings)
			admin.GET("/vendor/earnings/:id", middleware.RequireAdminPermission("finance.read"), handlers.GetVendorEarning)
			admin.GET("/vendor/payouts", middleware.RequireAdminPermission("finance.read"), handlers.ListVendorPayouts)
			admin.GET("/vendor/payouts/:id", middleware.RequireAdminPermission("finance.read"), handlers.GetVendorPayout)
			admin.POST("/vendor/payouts/:id/process", middleware.RequireAdminPermission("finance.approve"), handlers.ProcessVendorPayout)
			admin.GET("/vendor/coupons", middleware.RequireAdminPermission("products.read"), handlers.ListVendorCoupons)
			admin.GET("/vendor/coupons/:id", middleware.RequireAdminPermission("products.read"), handlers.GetVendorCoupon)
			admin.PUT("/vendor/coupons/:id/status", middleware.RequireAdminPermission("products.update"), handlers.SetVendorCouponStatus)
			admin.GET("/vendor/settings", middleware.RequireAdminPermission("users.read"), handlers.ListVendorSettings)
			admin.GET("/business-accounts/:id/vendor-settings", middleware.RequireAdminPermission("users.read"), handlers.GetVendorSettings)
			admin.PUT("/business-accounts/:id/vendor-settings", middleware.RequireAdminPermission("users.update"), handlers.UpdateVendorSettings)
			admin.GET("/vendor/staff-roles", middleware.RequireAdminPermission("users.read"), handlers.ListVendorStaffRoles)
			admin.GET("/vendor/staff-roles/:id", middleware.RequireAdminPermission("users.read"), handlers.GetVendorStaffRole)
			admin.POST("/vendor/staff-roles", middleware.RequireAdminPermission("users.create"), handlers.CreateVendorStaffRole)
			admin.PUT("/vendor/staff-roles/:id", middleware.RequireAdminPermission("users.update"), handlers.UpdateVendorStaffRole)
			admin.DELETE("/vendor/staff-roles/:id", middleware.RequireAdminPermission("users.delete"), handlers.DeleteVendorStaffRole)
			admin.GET("/vendor/returns", middleware.RequireAdminPermission("orders.read"), handlers.ListVendorReturns)
			admin.GET("/vendor/returns/:id", middleware.RequireAdminPermission("orders.read"), handlers.GetVendorReturn)
			admin.POST("/vendor/returns/:id/resolve", middleware.RequireAdminPermission("orders.update"), handlers.ResolveVendorReturn)
			admin.GET("/currency-rate-history", middleware.RequireAdminPermission("location.read"), handlers.ListCurrencyRateHistory)
			admin.GET("/currency-rate-history/:id", middleware.RequireAdminPermission("location.read"), handlers.GetCurrencyRateHistory)
			// Terms & Conditions Management (HTML upload + full control)
			admin.GET("/terms-and-conditions", middleware.RequireAdminPermission("system.read"), handlers.ListTermsAndConditions)
			admin.GET("/terms-and-conditions/:id", middleware.RequireAdminPermission("system.read"), handlers.GetTermsAndCondition)
			admin.POST("/terms-and-conditions", middleware.RequireAdminPermission("system.create"), handlers.CreateTermsAndCondition)
			admin.PUT("/terms-and-conditions/:id", middleware.RequireAdminPermission("system.update"), handlers.UpdateTermsAndCondition)
			admin.POST("/terms-and-conditions/:id/activate", middleware.RequireAdminPermission("system.update"), handlers.ActivateTermsAndCondition)
			admin.POST("/terms-and-conditions/:id/deactivate", middleware.RequireAdminPermission("system.update"), handlers.DeactivateTermsAndCondition)
			admin.DELETE("/terms-and-conditions/:id", middleware.RequireAdminPermission("system.delete"), handlers.DeleteTermsAndCondition)
		}
	}

	// Mount on both /api (used by desktop admin client) and /api/v1.
	registerAdminRoutes(r.Group("/api"))
	registerAdminRoutes(r.Group("/api/v1"))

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
