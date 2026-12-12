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

		// Business API key only: public business storefront data.
		apiKeyScoped := group.Group("")
		apiKeyScoped.Use(middleware.RequireBusinessAPIKey())
		{
			apiKeyScoped.GET("/business", middleware.RequireAPIKeyScope("business.read"), handlers.GetScopedBusiness)
			apiKeyScoped.GET("/categories", middleware.RequireAPIKeyScope("catalog.read"), handlers.ListScopedCategories)
			apiKeyScoped.GET("/categories/:id/products", middleware.RequireAPIKeyScope("products.read"), handlers.ListStorefrontCategoryProducts)
			apiKeyScoped.GET("/branches", middleware.RequireAPIKeyScope("branches.read", "business.read"), handlers.ListScopedBranches)
			apiKeyScoped.GET("/branches/:id", middleware.RequireAPIKeyScope("branches.read", "business.read"), handlers.GetScopedBranch)
			apiKeyScoped.GET("/products", middleware.RequireAPIKeyScope("products.read"), handlers.ListStorefrontProducts)
			apiKeyScoped.GET("/search", middleware.RequireAPIKeyScope("products.read"), handlers.SearchStorefrontProducts)
			apiKeyScoped.GET("/search/suggestions", middleware.RequireAPIKeyScope("products.read"), handlers.SuggestStorefrontProducts)
			apiKeyScoped.GET("/featured", middleware.RequireAPIKeyScope("products.read"), handlers.ListStorefrontFeaturedProducts)
			apiKeyScoped.GET("/trending", middleware.RequireAPIKeyScope("products.read"), handlers.ListStorefrontTrendingProducts)
			apiKeyScoped.GET("/products/:id", middleware.RequireAPIKeyScope("products.read"), handlers.GetStorefrontProduct)
		}

		// Customer-owned data and commerce operations require the customer's access token too.
		customerScoped := group.Group("")
		customerScoped.Use(middleware.RequireAuth(), middleware.RequireCustomer(), middleware.RequireBusinessAPIKey())
		{
			customerScoped.GET("/cart", middleware.RequireAPIKeyScope("cart.read", "cart.write"), handlers.GetStorefrontCart)
			customerScoped.GET("/cart/count", middleware.RequireAPIKeyScope("cart.read", "cart.write"), handlers.GetStorefrontCartCount)
			customerScoped.POST("/cart", middleware.RequireAPIKeyScope("cart.write"), handlers.AddStorefrontCartItem)
			customerScoped.PUT("/cart/items/:id", middleware.RequireAPIKeyScope("cart.write"), handlers.UpdateStorefrontCartItem)
			customerScoped.DELETE("/cart/items/:id", middleware.RequireAPIKeyScope("cart.write"), handlers.RemoveStorefrontCartItem)
			customerScoped.DELETE("/cart", middleware.RequireAPIKeyScope("cart.write"), handlers.ClearStorefrontCart)
			customerScoped.POST("/cart/validate", middleware.RequireAPIKeyScope("cart.read", "cart.write"), handlers.ValidateStorefrontCart)
			customerScoped.GET("/orders", middleware.RequireAPIKeyScope("orders.read"), handlers.ListScopedOrders)
			customerScoped.GET("/orders/active", middleware.RequireAPIKeyScope("orders.read"), handlers.ListActiveStorefrontOrders)
			customerScoped.GET("/orders/:id", middleware.RequireAPIKeyScope("orders.read"), handlers.GetScopedOrder)
			customerScoped.GET("/orders/:id/timeline", middleware.RequireAPIKeyScope("orders.read"), handlers.GetStorefrontOrderTimeline)
			customerScoped.POST("/orders/:id/cancel", middleware.RequireAPIKeyScope("orders.write", "orders.create"), handlers.CancelStorefrontOrder)
			customerScoped.GET("/tracking/:id", middleware.RequireAPIKeyScope("orders.read"), handlers.GetStorefrontOrderTracking)
			customerScoped.POST("/orders/quote", middleware.RequireAPIKeyScope("orders.read", "orders.write", "orders.create"), handlers.QuoteScopedOrder)
			customerScoped.POST("/orders", middleware.RequireAPIKeyScope("orders.write", "orders.create"), handlers.CreateScopedOrder)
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
