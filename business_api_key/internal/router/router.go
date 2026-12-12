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

// Setup configures the Gin router with business api keys authentication, RBAC permission-protected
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

	registerBusinessApiKeyRoutes := func(group *gin.RouterGroup) {
		group.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "caravan-business-api-key-api"})
		})

		group.GET("/ws", handleWebSocket)

		group.GET("/public/terms-and-conditions/:audience/html", handlers.PublicRenderTermsHTML)

		// Customer + Business API Key scoped routes
		scoped := group.Group("")
		scoped.Use(middleware.RequireAuth(), middleware.RequireCustomer(), middleware.RequireBusinessAPIKey())
		{
			scoped.GET("/business", middleware.RequireAPIKeyScope("business.read"), handlers.GetScopedBusiness)
			scoped.GET("/categories", middleware.RequireAPIKeyScope("catalog.read"), handlers.ListScopedCategories)
			scoped.GET("/branches", middleware.RequireAPIKeyScope("branches.read", "business.read"), handlers.ListScopedBranches)
			scoped.GET("/branches/:id", middleware.RequireAPIKeyScope("branches.read", "business.read"), handlers.GetScopedBranch)
			scoped.GET("/products", middleware.RequireAPIKeyScope("products.read"), handlers.ListScopedProducts)
			scoped.GET("/products/:id", middleware.RequireAPIKeyScope("products.read"), handlers.GetScopedProduct)
			scoped.GET("/orders", middleware.RequireAPIKeyScope("orders.read"), handlers.ListScopedOrders)
			scoped.GET("/orders/:id", middleware.RequireAPIKeyScope("orders.read"), handlers.GetScopedOrder)
			scoped.POST("/orders/quote", middleware.RequireAPIKeyScope("orders.read", "orders.write", "orders.create"), handlers.QuoteScopedOrder)
			scoped.POST("/orders", middleware.RequireAPIKeyScope("orders.write", "orders.create"), handlers.CreateScopedOrder)
		}

	}

	registerBusinessApiKeyRoutes(r.Group("/api"))
	registerBusinessApiKeyRoutes(r.Group("/api/v1"))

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
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization, X-API-Key, X-Business-API-Key")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
