package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Vendor Order Item Management (Kitchen / Display workflow)
// ---------------------------------------------------------------

// VendorOrderItemList returns all items for one of the vendor's orders.
func VendorOrderItemList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Verify order ownership
	var o orders.Order
	if err := database.DB.Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	q := database.DB.Model(&orders.OrderItem{}).Where("order_id = ?", o.ID)
	if raw := strings.TrimSpace(c.Query("product_id")); raw != "" {
		q = q.Where("product_id = ?", raw)
	}
	if raw := strings.TrimSpace(c.Query("variant_id")); raw != "" {
		q = q.Where("variant_id = ?", raw)
	}

	utils.RespondPaginated[orders.OrderItem](c, q, "product_name", "created_at")
}

// VendorOrderItemUpdate updates the status/timestamps of a single order item.
// Supported item lifecycle: fired -> preparing -> ready -> served / voided
func VendorOrderItemUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type itemReq struct {
		FiredAt     *time.Time `json:"fired_at,omitempty" form:"fired_at"`
		PreparingAt *time.Time `json:"preparing_at,omitempty" form:"preparing_at"`
		ReadyAt     *time.Time `json:"ready_at,omitempty" form:"ready_at"`
		ServedAt    *time.Time `json:"served_at,omitempty" form:"served_at"`
		VoidedAt    *time.Time `json:"voided_at,omitempty" form:"voided_at"`
		Notes       string     `json:"notes,omitempty" form:"notes"`
	}
	var req itemReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify order ownership and item belongs to this order
	var o orders.Order
	if err := database.DB.Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("item_id")).
		First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}

	updates := map[string]any{}
	if req.FiredAt != nil {
		updates["fired_at"] = req.FiredAt
	}
	if req.PreparingAt != nil {
		updates["preparing_at"] = req.PreparingAt
	}
	if req.ReadyAt != nil {
		updates["ready_at"] = req.ReadyAt
	}
	if req.ServedAt != nil {
		updates["served_at"] = req.ServedAt
	}
	if req.VoidedAt != nil {
		updates["voided_at"] = req.VoidedAt
	}
	if req.Notes != "" {
		updates["notes"] = req.Notes
	}

	if len(updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one field to update is required"})
		return
	}

	if err := database.DB.Model(&item).Updates(updates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "order item updated", "data": item})
}

// VendorOrderItemFire marks an order item as fired (sent to kitchen/production).
func VendorOrderItemFire(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var o orders.Order
	if err := database.DB.Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("item_id")).
		First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&item).Updates(map[string]any{
		"fired_at": &now,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "item fired", "fired_at": now})
}

// VendorOrderItemPrepare marks an order item as preparing.
func VendorOrderItemPrepare(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var o orders.Order
	if err := database.DB.Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("item_id")).
		First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&item).Updates(map[string]any{
		"preparing_at": &now,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "item preparing", "preparing_at": now})
}

// VendorOrderItemReady marks an order item as ready for pickup/serving.
func VendorOrderItemReady(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var o orders.Order
	if err := database.DB.Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("item_id")).
		First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&item).Updates(map[string]any{
		"ready_at": &now,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "item ready", "ready_at": now})
}

// VendorOrderItemServe marks an order item as served.
func VendorOrderItemServe(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var o orders.Order
	if err := database.DB.Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("item_id")).
		First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&item).Updates(map[string]any{
		"served_at": &now,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "item served", "served_at": now})
}

// VendorOrderItemVoid marks an order item as voided (cancelled/removed).
func VendorOrderItemVoid(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var o orders.Order
	if err := database.DB.Where("business_id = ?", businessID).
		First(&o, c.Param("order_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var item orders.OrderItem
	if err := database.DB.Where("order_id = ? AND id = ?", o.ID, c.Param("item_id")).
		First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order item not found"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&item).Updates(map[string]any{
		"voided_at": &now,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "item voided", "voided_at": now})
}
