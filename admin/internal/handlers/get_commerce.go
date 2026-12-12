package handlers

import (
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/finance"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"

	"github.com/gin-gonic/gin"
)

// ==================== Products ====================

func GetProductType(c *gin.Context)      { getModelByID[products.ProductType](c) }
func GetProductCategory(c *gin.Context)  { getModelByID[products.ProductCategory](c) }
func GetProductAttribute(c *gin.Context) { getModelByID[products.ProductAttribute](c) }
func GetBrand(c *gin.Context)            { getModelByID[products.Brand](c) }
func GetProduct(c *gin.Context) {
	getModelByID[products.Product](c, "Brand", "Business", "ProductType", "Category", "AdditionalCategories", "Variants")
}
func GetProductVariant(c *gin.Context) { getModelByID[products.ProductVariant](c) }

// ==================== Orders ====================

func GetOrder(c *gin.Context) {
	getModelByID[orders.Order](c, "Business", "Branch", "Employee", "Customer", "DeliveryAgent", "Items", "StatusHistory")
}
func GetOrderItem(c *gin.Context)          { getModelByID[orders.OrderItem](c) }
func GetOrderStatusHistory(c *gin.Context) { getModelByID[orders.OrderStatusHistory](c) }
func GetRecentlyViewed(c *gin.Context)     { getModelByID[orders.RecentlyViewed](c) }
func GetSearchHistory(c *gin.Context)      { getModelByID[orders.SearchHistory](c) }
func GetProductAlert(c *gin.Context)       { getModelByID[orders.ProductAlert](c) }
func GetRecurringList(c *gin.Context)      { getModelByID[orders.RecurringList](c) }
func GetRecurringListItem(c *gin.Context)  { getModelByID[orders.RecurringListItem](c) }
func GetSavedRoute(c *gin.Context)         { getModelByID[orders.SavedRoute](c) }
func GetDeliveryStop(c *gin.Context)       { getModelByID[orders.DeliveryStop](c) }
func GetOrderClaim(c *gin.Context)         { getModelByID[orders.OrderClaim](c) }
func GetCustomerReport(c *gin.Context)     { getModelByID[orders.CustomerReport](c) }

// ==================== Delivery ====================

func GetDeliveryZone(c *gin.Context)         { getModelByID[delivery.DeliveryZone](c) }
func GetDeliveryAgentZone(c *gin.Context)    { getModelByID[delivery.DeliveryAgentZone](c) }
func GetBusinessDeliveryZone(c *gin.Context) { getModelByID[delivery.BusinessDeliveryZone](c) }
func GetDeliveryRate(c *gin.Context)         { getModelByID[delivery.DeliveryRate](c) }
func GetDeliveryCall(c *gin.Context) {
	getModelByID[delivery.DeliveryCall](c, "Business", "DeliveryRate", "OriginCity", "DestCity", "Driver")
}

// ==================== Finance ====================

func GetB2BCreditAgreement(c *gin.Context) {
	getModelByID[finance.B2BCreditAgreement](c, "SupplierBusiness", "BuyerBusiness")
}
