package router

import (
	"caravan/delivery_agent/internal/handlers"
	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

// Setup configures the Gin router with delivery agent authentication, RBAC permission-protected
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

	registerDeliveryAgentRoutes := func(group *gin.RouterGroup) {
		group.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "caravan-delivery-agent-api"})
		})

		group.GET("/ws", handleWebSocket)

		// Public Delivery Agent Auth endpoints
		group.POST("/delivery-agent/login", handlers.DeliveryAgentLogin)
		group.POST("/delivery-agent/refresh", handlers.RefreshTokenHandler)
		group.POST("/auth/login", handlers.DeliveryAgentLogin)
		group.POST("/auth/refresh-token", handlers.RefreshTokenHandler)

		// Public Terms & Conditions (for Customer, Business, Delivery apps)
		group.GET("/public/terms-and-conditions", handlers.PublicListTermsAndConditions)
		group.GET("/public/terms-and-conditions/:audience/html", handlers.PublicRenderTermsHTML)

		// Protected Delivery Agent routes
		agent := group.Group("/delivery-agent")
		agent.Use(middleware.RequireAuth(), middleware.RequireDeliveryAgent())
		{
			// Profile & Authentication
			agent.GET("/me", handlers.DeliveryAgentMe)
			agent.PUT("/me", handlers.DeliveryAgentUpdateMe)
			agent.PATCH("/me", handlers.DeliveryAgentUpdateMe)
			agent.PUT("/me/password", handlers.DeliveryAgentChangePassword)
			agent.POST("/logout", handlers.DeliveryAgentLogout)

			// ---------------------------------------------------------------
			// Delivery Management
			// ---------------------------------------------------------------
			agent.GET("/deliveries/available", handlers.DeliveryAgentAvailableDeliveries)
			agent.POST("/deliveries/:id/accept", handlers.DeliveryAgentAcceptDelivery)
			agent.POST("/deliveries/:id/pickup", handlers.DeliveryAgentPickup)
			agent.POST("/deliveries/:id/deliver", handlers.DeliveryAgentDeliver)
			agent.POST("/deliveries/:id/fail", handlers.DeliveryAgentFail)
			agent.POST("/deliveries/:id/cancel", handlers.DeliveryAgentCancel)
			agent.GET("/deliveries/my", handlers.DeliveryAgentMyDeliveries)

			// Location & Tracking
			agent.POST("/location", handlers.DeliveryAgentLocationUpdate)
			agent.GET("/tracking/:id", handlers.DeliveryAgentGetTracking)
			agent.GET("/navigation/:id", handlers.DeliveryAgentNavigation)
			agent.POST("/geofence/alert", handlers.DeliveryAgentGeofenceAlert)

			// Earnings & Payouts
			agent.GET("/earnings", handlers.DeliveryAgentEarningsOverview)
			agent.GET("/earnings/history", handlers.DeliveryAgentEarningsList)
			agent.GET("/earnings/breakdown", handlers.DeliveryAgentEarningsBreakdown)
			agent.POST("/payouts", handlers.DeliveryAgentPayoutRequest)
			agent.GET("/payouts", handlers.DeliveryAgentPayoutList)
			agent.GET("/payouts/:id", handlers.DeliveryAgentPayoutGet)
			agent.POST("/payouts/:id/cancel", handlers.DeliveryAgentPayoutCancel)

			// Profile & Authentication
			agent.GET("/me", handlers.DeliveryAgentMe)
			agent.PUT("/me", handlers.DeliveryAgentUpdateMe)
			agent.PATCH("/me", handlers.DeliveryAgentUpdateMe)
			agent.PUT("/me/password", handlers.DeliveryAgentChangePassword)
			agent.POST("/logout", handlers.DeliveryAgentLogout)
		}
	}

	// Mount on both /api (used by desktop admin client) and /api/v1.
	registerDeliveryAgentRoutes(r.Group("/api"))
	registerDeliveryAgentRoutes(r.Group("/api/v1"))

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
