package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func loadScopedOrder(c *gin.Context) (*orders.Order, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return nil, false
	}
	var order orders.Order
	err = database.DB.Where("id = ? AND customer_id = ? AND business_id = ?", id, middleware.GetUserID(c), middleware.GetAPIKeyBusinessID(c)).First(&order).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return nil, false
	}
	if err != nil {
		utils.InternalError(c, err)
		return nil, false
	}
	return &order, true
}

func ListActiveStorefrontOrders(c *gin.Context) {
	active := []orders.OrderStatus{orders.StatusPending, orders.StatusConfirmed, orders.StatusPreparing, orders.StatusReadyForPickup, orders.StatusOutForDelivery}
	var items []orders.Order
	err := database.DB.Where("customer_id = ? AND business_id = ? AND status IN ?", middleware.GetUserID(c), middleware.GetAPIKeyBusinessID(c), active).
		Preload("Items").Preload("StatusHistory").Order("created_at DESC").Find(&items).Error
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func GetStorefrontOrderTimeline(c *gin.Context) {
	order, ok := loadScopedOrder(c)
	if !ok {
		return
	}
	var history []orders.OrderStatusHistory
	if err := database.DB.Where("order_id = ?", order.ID).Order("occurred_at ASC").Find(&history).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	items := make([]gin.H, 0, len(history)+1)
	for _, event := range history {
		items = append(items, gin.H{"id": event.ID, "status": event.Status, "notes": event.Comment, "created_at": event.OccurredAt})
	}
	if len(items) == 0 || items[len(items)-1]["status"] != order.Status {
		items = append(items, gin.H{"status": order.Status, "notes": "Current status", "created_at": order.UpdatedAt})
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func CancelStorefrontOrder(c *gin.Context) {
	order, ok := loadScopedOrder(c)
	if !ok {
		return
	}
	if order.Status != orders.StatusPending && order.Status != orders.StatusConfirmed {
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "cannot_cancel", "message": "order cannot be cancelled in current status"}})
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if c.Request.ContentLength != 0 {
		if err := utils.BindAny(c, &req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}
	now := time.Now().UTC()
	customerID := middleware.GetUserID(c)
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&orders.Order{}).Where("id = ? AND customer_id = ? AND business_id = ? AND status IN ?", order.ID, customerID, middleware.GetAPIKeyBusinessID(c), []orders.OrderStatus{orders.StatusPending, orders.StatusConfirmed}).
			Updates(map[string]any{"status": orders.StatusCancelled, "cancelled_at": now, "cancel_reason": strings.TrimSpace(req.Reason)})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Create(&orders.OrderStatusHistory{OrderID: order.ID, Status: orders.StatusCancelled, Comment: strings.TrimSpace(req.Reason), ChangedByEmployeeID: &customerID, OccurredAt: now}).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "cannot_cancel", "message": "order status changed and it can no longer be cancelled"}})
		return
	}
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	var updated orders.Order
	if err := database.DB.Where("id = ? AND customer_id = ? AND business_id = ?", order.ID, customerID, middleware.GetAPIKeyBusinessID(c)).Preload("Items").First(&updated).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": updated})
}

func GetStorefrontOrderTracking(c *gin.Context) {
	order, ok := loadScopedOrder(c)
	if !ok {
		return
	}
	response := gin.H{"order_id": order.ID, "order_number": order.OrderNumber, "status": order.Status, "available": order.DeliveryAgentID != nil}
	if order.DeliveryAgentID == nil {
		response["message"] = "no delivery agent assigned yet"
		c.JSON(http.StatusOK, gin.H{"data": response})
		return
	}
	var call delivery.DeliveryCall
	err := database.DB.Where("order_id = ?", order.ID).Preload("Driver").First(&call).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		utils.InternalError(c, err)
		return
	}
	if call.ID != 0 {
		response["delivery"] = gin.H{"id": call.ID, "code": call.Code, "status": call.Status, "pickup_address": call.Address, "delivery_address": call.DestAddress, "latitude": call.DestLatitude, "longitude": call.DestLongitude, "estimated_distance_km": call.DistanceKm}
		if call.Driver != nil {
			response["driver"] = gin.H{"id": call.Driver.ID, "name": call.Driver.Name, "phone": call.Driver.PhoneNumber, "avatar": call.Driver.Avatar, "vehicle_type": call.Driver.VehicleType, "vehicle_number": call.Driver.VehicleNumber, "latitude": call.Driver.Latitude, "longitude": call.Driver.Longitude, "status": call.Driver.Status}
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": response})
}
