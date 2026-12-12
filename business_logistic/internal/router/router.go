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

// Setup configures the Gin router with business logistic authentication, RBAC permission-protected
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

	registerBusinessLogisticRoutes := func(group *gin.RouterGroup) {
		group.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "caravan-business-logistic-api"})
		})

		group.GET("/ws", handleWebSocket)

		// Public Business Logistic Auth endpoints
		group.POST("/business-logistic/login", handlers.BusinessLogisticLogin)
		group.POST("/business-logistic/refresh", handlers.RefreshTokenHandler)
		group.POST("/business-logistic/password/forgot", handlers.BusinessLogisticForgotPassword)
		group.POST("/business-logistic/password/verify-otp", handlers.BusinessLogisticVerifyResetOTP)
		group.POST("/business-logetic/password/reset", handlers.BusinessLogisticResetPassword)

		group.POST("/auth/login", handlers.BusinessLogisticLogin)
		group.POST("/auth/refresh-token", handlers.RefreshTokenHandler)
		group.POST("/auth/password/forgot", handlers.BusinessLogisticForgotPassword)
		group.POST("/auth/password/verify-otp", handlers.BusinessLogisticVerifyResetOTP)
		group.POST("/auth/password/reset", handlers.BusinessLogisticResetPassword)

		// Public Terms & Conditions (for Customer, Business, Delivery apps)
		group.GET("/public/terms-and-conditions", handlers.PublicListTermsAndConditions)
		group.GET("/public/terms-and-conditions/:audience/html", handlers.PublicRenderTermsHTML)

		// Protected Business Logistic routes
		logistic := group.Group("/business-logistic")
		logistic.Use(middleware.RequireAuth(), middleware.RequireBusinessLogistic())
		{
			// Profile & Authentication
			logistic.GET("/me", handlers.BusinessLogisticMe)
			logistic.PUT("/me/password", handlers.BusinessLogisticChangePassword)
			logistic.POST("/logout", handlers.BusinessLogisticLogout)

			// ---------------------------------------------------------------
			// Vendor / Seller Panel (scoped to the authenticated logistic business)
			// ---------------------------------------------------------------
			vendor := logistic.Group("/vendor")
			{
				// Fleet Management
				vendor.GET("/fleet/vehicles", handlers.LogisticVehicleList)
				vendor.POST("/fleet/vehicles", handlers.LogisticVehicleCreate)
				vendor.GET("/fleet/vehicles/:id", handlers.LogisticVehicleGet)
				vendor.PUT("/fleet/vehicles/:id", handlers.LogisticVehicleUpdate)
				vendor.DELETE("/fleet/vehicles/:id", handlers.LogisticVehicleDelete)
				vendor.POST("/fleet/vehicles/:id/maintenance", handlers.LogisticVehicleMaintenanceLog)
				vendor.POST("/fleet/vehicles/:id/location", handlers.LogisticVehicleLocationUpdate)
				vendor.GET("/fleet/vehicles/:id/stats", handlers.LogisticVehicleStats)
				vendor.POST("/fleet/vehicles/:id/assign-driver", handlers.LogisticVehicleAssignDriver)
				vendor.POST("/fleet/vehicles/:id/unassign-driver", handlers.LogisticVehicleUnassignDriver)

				// Driver Management
				vendor.GET("/drivers", handlers.LogisticDriverList)
				vendor.POST("/drivers", handlers.LogisticDriverCreate)
				vendor.GET("/drivers/:id", handlers.LogisticDriverGet)
				vendor.PUT("/drivers/:id", handlers.LogisticDriverUpdate)
				vendor.DELETE("/drivers/:id", handlers.LogisticDriverDelete)
				vendor.PUT("/drivers/:id/status", handlers.LogisticDriverStatusUpdate)
				vendor.POST("/drivers/:id/shifts/start", handlers.LogisticDriverShiftStart)
				vendor.POST("/drivers/:id/shifts/end", handlers.LogisticDriverShiftEnd)
				vendor.GET("/drivers/:id/shifts", handlers.LogisticDriverShifts)
				vendor.GET("/drivers/:id/stats", handlers.LogisticDriverStats)
				vendor.GET("/drivers/:id/earnings", handlers.LogisticDriverEarnings)

				// Delivery Operations
				vendor.GET("/deliveries", handlers.LogisticDeliveryList)
				vendor.POST("/deliveries", handlers.LogisticDeliveryCreate)
				vendor.GET("/deliveries/:id", handlers.LogisticDeliveryGet)
				vendor.PUT("/deliveries/:id", handlers.LogisticDeliveryUpdate)
				vendor.POST("/deliveries/:id/assign", handlers.LogisticDeliveryAssign)
				vendor.POST("/deliveries/:id/pickup", handlers.LogisticDeliveryPickup)
				vendor.POST("/deliveries/:id/deliver", handlers.LogisticDeliveryDeliver)
				vendor.POST("/deliveries/:id/fail", handlers.LogisticDeliveryFail)
				vendor.POST("/deliveries/:id/cancel", handlers.LogisticDeliveryCancel)
				vendor.POST("/deliveries/bulk-create", handlers.LogisticDeliveryBulkCreate)
				vendor.GET("/deliveries/:id/tracking", handlers.LogisticDeliveryTracking)

				// Proof of Delivery
				vendor.GET("/deliveries/:delivery_id/proofs", handlers.LogisticProofList)
				vendor.GET("/deliveries/:delivery_id/proofs/:id", handlers.LogisticProofGet)
				vendor.POST("/deliveries/:delivery_id/proofs", handlers.LogisticProofUpload)
				vendor.PUT("/deliveries/:delivery_id/proofs/:id/verify", handlers.LogisticProofVerify)
				vendor.DELETE("/deliveries/:delivery_id/proofs/:id", handlers.LogisticProofDelete)
				vendor.GET("/deliveries/:delivery_id/proofs/stats", handlers.LogisticProofStats)

				// Settlements & Payouts
				vendor.GET("/settlements", handlers.LogisticSettlementList)
				vendor.GET("/settlements/:id", handlers.LogisticSettlementGet)
				vendor.POST("/settlements/generate", handlers.LogisticSettlementGenerate)
				vendor.POST("/settlements/:id/approve", handlers.LogisticSettlementApprove)
				vendor.POST("/settlements/:id/payout", handlers.LogisticSettlementPayout)
				vendor.POST("/settlements/:id/adjustments", handlers.LogisticSettlementAddAdjustment)
				vendor.GET("/settlements/driver/summary", handlers.LogisticSettlementDriverSummary)
				vendor.GET("/settlements/financial/summary", handlers.LogisticSettlementFinancialSummary)

				// Route Optimization (Phase 2)
				vendor.POST("/routes/optimize", handlers.LogisticRouteOptimize)
				vendor.GET("/routes/optimize", handlers.LogisticRouteOptimizationList)
				vendor.GET("/routes/optimize/:id", handlers.LogisticRouteOptimizationGet)
				vendor.GET("/routes/optimize/:id/status", handlers.LogisticRouteOptimizationStatus)
				vendor.POST("/routes/optimize/:id/apply", handlers.LogisticRouteApply)

				// Zone Coverage Management (Phase 2)
				vendor.GET("/zones/coverage", handlers.LogisticZoneCoverageList)
				vendor.POST("/zones/coverage", handlers.LogisticZoneCoverageCreate)
				vendor.GET("/zones/coverage/:id", handlers.LogisticZoneCoverageGet)
				vendor.PUT("/zones/coverage/:id", handlers.LogisticZoneCoverageUpdate)
				vendor.DELETE("/zones/coverage/:id", handlers.LogisticZoneCoverageDelete)
				vendor.POST("/zones/coverage/:id/activate", handlers.LogisticZoneCoverageActivate)
				vendor.POST("/zones/coverage/:id/deactivate", handlers.LogisticZoneCoverageDeactivate)
				vendor.GET("/zones/coverage/available-drivers", handlers.LogisticZoneCoverageAvailableDrivers)
				vendor.GET("/zones/coverage/stats", handlers.LogisticZoneCoverageStats)

				// Dynamic Pricing Rules (Phase 2)
				vendor.GET("/pricing/rules", handlers.LogisticPricingRuleList)
				vendor.POST("/pricing/rules", handlers.LogisticPricingRuleCreate)
				vendor.GET("/pricing/rules/:id", handlers.LogisticPricingRuleGet)
				vendor.PUT("/pricing/rules/:id", handlers.LogisticPricingRuleUpdate)
				vendor.DELETE("/pricing/rules/:id", handlers.LogisticPricingRuleDelete)
				vendor.POST("/pricing/rules/:id/activate", handlers.LogisticPricingRuleActivate)
				vendor.POST("/pricing/rules/:id/deactivate", handlers.LogisticPricingRuleDeactivate)
				vendor.POST("/pricing/rules/test", handlers.LogisticPricingRuleTest)
				vendor.POST("/pricing/calculate", handlers.LogisticPricingRuleCalculate)
				vendor.GET("/pricing/rules/stats", handlers.LogisticPricingRuleStats)

				// Real-time Tracking & WebSocket (Phase 2)
				vendor.GET("/tracking/ws", handlers.LogisticTrackingWebSocket)
				vendor.GET("/tracking/subscribe", handlers.LogisticTrackingSubscribe)
				vendor.GET("/tracking/connections", handlers.LogisticTrackingActiveConnections)
				vendor.POST("/tracking/location", handlers.LogisticDriverLocationUpdate)
				vendor.GET("/tracking/history", handlers.LogisticDeliveryLocationHistory)

				// Analytics & Reporting (Phase 3)
				vendor.GET("/analytics/overview", handlers.LogisticAnalyticsOverview)
				vendor.GET("/analytics/timeseries", handlers.LogisticAnalyticsTimeSeries)
				vendor.GET("/analytics/top", handlers.LogisticAnalyticsTopEntities)
				vendor.POST("/analytics/reports", handlers.LogisticAnalyticsReportGenerate)
				vendor.GET("/analytics/reports", handlers.LogisticAnalyticsReportList)
				vendor.GET("/analytics/reports/:id", handlers.LogisticAnalyticsReportGet)
				vendor.GET("/analytics/reports/:id/download", handlers.LogisticAnalyticsReportDownload)

				// Data Export (Phase 3)
				vendor.GET("/export/deliveries", handlers.LogisticExportDeliveries)
				vendor.GET("/export/drivers", handlers.LogisticExportDrivers)
				vendor.GET("/export/settlements", handlers.LogisticExportSettlements)
				vendor.GET("/export/fleet", handlers.LogisticExportFleet)
				vendor.GET("/export/proofs", handlers.LogisticExportProofs)

				// ML Forecasting (Phase 3)
				vendor.POST("/forecast/models", handlers.LogisticAnalyticsForecastCreate)
				vendor.GET("/forecast/models", handlers.LogisticAnalyticsForecastList)
				vendor.GET("/forecast/models/:id", handlers.LogisticAnalyticsForecastGet)
				vendor.POST("/forecast/models/:id/predict", handlers.LogisticAnalyticsForecastPredict)
				vendor.GET("/forecast/models/:id/predictions", handlers.LogisticAnalyticsForecastPredictions)
				vendor.GET("/forecast/models/:id/accuracy", handlers.LogisticAnalyticsForecastAccuracy)
			}
		}
	}

	// Mount on both /api (used by desktop admin client) and /api/v1.
	registerBusinessLogisticRoutes(r.Group("/api"))
	registerBusinessLogisticRoutes(r.Group("/api/v1"))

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
