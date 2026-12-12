package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/finance"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"net/http"
	"strings"

	"caravan/shared/pkg/utils"

	"github.com/gin-gonic/gin"
)

// ==================== Products ====================

func ListProductTypes(c *gin.Context) {
	q := database.DB.Model(&products.ProductType{})
	q = applySearchILIKE(q, c.Query("search"), "name", "slug", "description")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[products.ProductType](c, q, "id", "name", "sort_order", "created_at")
}

func ListProductCategories(c *gin.Context) {
	q := database.DB.Model(&products.ProductCategory{})
	q = applySearchILIKE(q, c.Query("search"), "name", "slug", "description")
	q = applyUintParam(c, q, "parent_id", "parent_id")
	q = applyUintParam(c, q, "product_type_id", "product_type_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[products.ProductCategory](c, q, "id", "name", "sort_order", "created_at")
}

func ListProductAttributes(c *gin.Context) {
	q := database.DB.Model(&products.ProductAttribute{})
	q = applySearchILIKE(q, c.Query("search"), "name", "code", "unit")
	q = applyUintParam(c, q, "category_id", "category_id")
	q = applyStrParam(c, q, "data_type", "data_type")
	q = applyBoolParam(c, q, "is_filterable", "is_filterable")
	q = applyBoolParam(c, q, "is_required", "is_required")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[products.ProductAttribute](c, q, "id", "name", "sort_order", "created_at")
}

func ListBrands(c *gin.Context) {
	q := database.DB.Model(&products.Brand{})
	q = applySearchILIKE(q, c.Query("search"), "name", "slug", "description")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[products.Brand](c, q, "id", "name", "created_at")
}

func ListProducts(c *gin.Context) {
	q := database.DB.Model(&products.Product{}).Preload("Brand").Preload("Business").Preload("ProductType").Preload("Category")
	q = applySearchILIKE(q, c.Query("search"), "name", "sku", "barcode", "code", "slug", "model_name")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "product_type_id", "product_type_id")
	q = applyUintParam(c, q, "category_id", "category_id")
	q = applyUintParam(c, q, "brand_id", "brand_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyStrParam(c, q, "currency_code", "currency_code")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyBoolParam(c, q, "is_available", "is_available")
	q = applyBoolParam(c, q, "is_featured", "is_featured")
	q = applyBoolParam(c, q, "is_b2b", "is_b2b")
	q = applyBoolParam(c, q, "requires_prescription", "requires_prescription")
	q = applyFloatRangeParams(c, q, "min_price", "max_price", "base_price")
	q = applyFloatRangeParams(c, q, "min_rating", "max_rating", "rating")
	if out := strings.TrimSpace(c.Query("out_of_stock")); out == "true" || out == "1" {
		q = q.Where("stock_quantity <= 0")
	}
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[products.Product](c, q, "id", "name", "base_price", "stock_quantity", "rating", "sale_count", "view_count", "created_at")
}

func ListProductVariants(c *gin.Context) {
	q := database.DB.Model(&products.ProductVariant{})
	q = applySearchILIKE(q, c.Query("search"), "sku", "barcode", "title")
	q = applyUintParam(c, q, "product_id", "product_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyFloatRangeParams(c, q, "min_price", "max_price", "price")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[products.ProductVariant](c, q, "id", "sku", "price", "stock_quantity", "created_at")
}

// ==================== Orders ====================

func ListOrders(c *gin.Context) {
	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	q := database.DB.Model(&orders.Order{}).Preload("Business").Preload("Customer").Preload("DeliveryAgent")
	if geo.active() {
		q = q.Where("business_id IN (?) OR delivery_agent_id IN (?)", geo.businessSubquery(database.DB), geo.deliveryAgentSubquery(database.DB))
	}
	q = applySearchILIKE(q, c.Query("search"), "order_number", "code", "customer_name", "customer_phone", "address")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "branch_id", "branch_id")
	q = applyUintParam(c, q, "employee_id", "employee_id")
	q = applyUintParam(c, q, "customer_id", "customer_id")
	q = applyUintParam(c, q, "delivery_agent_id", "delivery_agent_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyUpperInParam(c, q, "order_type", "order_type")
	q = applyUpperInParam(c, q, "payment_status", "payment_status")
	q = applyUpperInParam(c, q, "payment_method", "payment_method")
	q = applyStrParam(c, q, "currency_code", "currency_code")
	q = applyBoolParam(c, q, "is_paid", "is_paid")
	q = applyBoolParam(c, q, "is_rush", "is_rush")
	q = applyBoolParam(c, q, "is_held", "is_held")
	q = applyBoolParam(c, q, "is_doorstep_delivery", "is_doorstep_delivery")
	q = applyFloatRangeParams(c, q, "min_total", "max_total", "total_amount")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[orders.Order](c, q, "id", "order_number", "status", "total_amount", "created_at")
}

func ListOrderItems(c *gin.Context) {
	q := database.DB.Model(&orders.OrderItem{})
	q = applySearchILIKE(q, c.Query("search"), "product_name", "sku")
	q = applyUintParam(c, q, "order_id", "order_id")
	q = applyUintParam(c, q, "product_id", "product_id")
	q = applyUintParam(c, q, "variant_id", "variant_id")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[orders.OrderItem](c, q, "id", "quantity", "total_price", "created_at")
}

func ListOrderStatusHistories(c *gin.Context) {
	q := database.DB.Model(&orders.OrderStatusHistory{})
	q = applySearchILIKE(q, c.Query("search"), "status", "note")
	q = applyUintParam(c, q, "order_id", "order_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[orders.OrderStatusHistory](c, q, "id", "status", "created_at")
}

func ListRecentlyViewed(c *gin.Context) {
	q := database.DB.Model(&orders.RecentlyViewed{})
	q = applyUintParam(c, q, "customer_id", "customer_id")
	q = applyUintParam(c, q, "product_id", "product_id")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[orders.RecentlyViewed](c, q, "id", "viewed_at", "created_at")
}

func ListSearchHistories(c *gin.Context) {
	q := database.DB.Model(&orders.SearchHistory{})
	q = applySearchILIKE(q, c.Query("search"), "query")
	q = applyUintParam(c, q, "customer_id", "customer_id")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[orders.SearchHistory](c, q, "id", "created_at")
}

func ListProductAlerts(c *gin.Context) {
	q := database.DB.Model(&orders.ProductAlert{})
	q = applyUintParam(c, q, "customer_id", "customer_id")
	q = applyUintParam(c, q, "product_id", "product_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[orders.ProductAlert](c, q, "id", "created_at")
}

func ListRecurringLists(c *gin.Context) {
	q := database.DB.Model(&orders.RecurringList{})
	q = applySearchILIKE(q, c.Query("search"), "title")
	q = applyUintParam(c, q, "customer_id", "customer_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[orders.RecurringList](c, q, "id", "title", "created_at")
}

func ListRecurringListItems(c *gin.Context) {
	q := database.DB.Model(&orders.RecurringListItem{})
	q = applyUintParam(c, q, "list_id", "list_id")
	q = applyUintParam(c, q, "product_id", "product_id")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[orders.RecurringListItem](c, q, "id", "quantity", "created_at")
}

func ListSavedRoutes(c *gin.Context) {
	q := database.DB.Model(&orders.SavedRoute{})
	q = applySearchILIKE(q, c.Query("search"), "title", "pickup_address", "dest_address")
	q = applyUintParam(c, q, "customer_id", "customer_id")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[orders.SavedRoute](c, q, "id", "title", "created_at")
}

func ListDeliveryStops(c *gin.Context) {
	q := database.DB.Model(&orders.DeliveryStop{})
	q = applySearchILIKE(q, c.Query("search"), "address", "note")
	q = applyUintParam(c, q, "call_id", "call_id")
	q = applyStrParam(c, q, "kind", "kind")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[orders.DeliveryStop](c, q, "id", "sequence", "created_at")
}

func ListOrderClaims(c *gin.Context) {
	q := database.DB.Model(&orders.OrderClaim{})
	q = applySearchILIKE(q, c.Query("search"), "note", "merchant_reply", "kind")
	q = applyUintParam(c, q, "customer_id", "customer_id")
	q = applyUintParam(c, q, "order_id", "order_id")
	q = applyUpperInParam(c, q, "kind", "kind")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyFloatRangeParams(c, q, "min_amount", "max_amount", "amount")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[orders.OrderClaim](c, q, "id", "status", "amount", "created_at")
}

func ListCustomerReports(c *gin.Context) {
	q := database.DB.Model(&orders.CustomerReport{})
	q = applySearchILIKE(q, c.Query("search"), "reason", "note")
	q = applyUintParam(c, q, "customer_id", "customer_id")
	q = applyUpperInParam(c, q, "target_type", "target_type")
	q = applyUintParam(c, q, "target_id", "target_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[orders.CustomerReport](c, q, "id", "status", "created_at")
}

// ==================== Delivery ====================

func ListDeliveryZones(c *gin.Context) {
	q := database.DB.Model(&delivery.DeliveryZone{})
	q = applySearchILIKE(q, c.Query("search"), "name", "code")
	q = applyUintParam(c, q, "country_id", "country_id")
	q = applyUintParam(c, q, "city_id", "city_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[delivery.DeliveryZone](c, q, "id", "name", "created_at")
}

func ListDeliveryAgentZones(c *gin.Context) {
	q := database.DB.Model(&delivery.DeliveryAgentZone{})
	q = applyUintParam(c, q, "delivery_agent_id", "delivery_agent_id")
	q = applyUintParam(c, q, "delivery_zone_id", "delivery_zone_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[delivery.DeliveryAgentZone](c, q, "id", "created_at")
}

func ListBusinessDeliveryZones(c *gin.Context) {
	q := database.DB.Model(&delivery.BusinessDeliveryZone{})
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "delivery_zone_id", "delivery_zone_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[delivery.BusinessDeliveryZone](c, q, "id", "created_at")
}

func ListDeliveryRates(c *gin.Context) {
	q := database.DB.Model(&delivery.DeliveryRate{})
	q = applySearchILIKE(q, c.Query("search"), "name")
	q = applyUintParam(c, q, "origin_city_id", "origin_city_id")
	q = applyUintParam(c, q, "dest_city_id", "dest_city_id")
	q = applyUpperInParam(c, q, "tier", "tier")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyFloatRangeParams(c, q, "min_fee", "max_fee", "base_fee")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[delivery.DeliveryRate](c, q, "id", "base_fee", "created_at")
}

func ListDeliveryCalls(c *gin.Context) {
	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	q := database.DB.Model(&delivery.DeliveryCall{}).Preload("Business").Preload("Driver").Preload("OriginCity").Preload("DestCity")
	if geo.active() {
		q = q.Where("driver_id IN (?) OR business_id IN (?)", geo.deliveryAgentSubquery(database.DB), geo.businessSubquery(database.DB))
	}
	q = applySearchILIKE(q, c.Query("search"), "code", "address", "dest_address", "customer_name", "customer_phone", "description")
	q = applyUintParam(c, q, "order_id", "order_id")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "driver_id", "driver_id")
	q = applyStrParam(c, q, "status", "status")
	q = applyUpperInParam(c, q, "tier", "tier")
	q = applyUpperInParam(c, q, "subscription_type", "subscription_type")
	q = applyStrParam(c, q, "currency_code", "currency_code")
	q = applyBoolParam(c, q, "is_night_delivery", "is_night_delivery")
	q = applyBoolParam(c, q, "has_packaging", "has_packaging")
	q = applyBoolParam(c, q, "is_doorstep_delivery", "is_doorstep_delivery")
	q = applyFloatRangeParams(c, q, "min_fee", "max_fee", "delivery_fee")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[delivery.DeliveryCall](c, q, "id", "status", "delivery_fee", "agent_net_earnings", "created_at", "completed_at")
}

// ==================== Finance ====================

func ListB2BCreditAgreements(c *gin.Context) {
	q := database.DB.Model(&finance.B2BCreditAgreement{}).Preload("SupplierBusiness").Preload("BuyerBusiness")
	q = applySearchILIKE(q, c.Query("search"), "code", "notes")
	q = applyUintParam(c, q, "supplier_business_id", "supplier_business_id")
	q = applyUintParam(c, q, "buyer_business_id", "buyer_business_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyStrParam(c, q, "currency", "currency")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyFloatRangeParams(c, q, "min_limit", "max_limit", "credit_limit")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[finance.B2BCreditAgreement](c, q, "id", "credit_limit", "used_credit", "status", "created_at")
}
