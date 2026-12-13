package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/feedback"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ==================== ORDERS: HISTORY & DETAILS ====================

// ListOrders returns paginated order history for the customer.
func ListOrders(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	q := database.DB.Model(&orders.Order{}).
		Where("customer_id = ?", customerID).
		Preload("Business").
		Preload("Branch").
		Preload("DeliveryAgent").
		Preload("Items.Product").
		Preload("Items.Variant").
		Preload("StatusHistory")

	// Filters
	q = applyStrParam(c, q, "status", "status")
	q = applyStrParam(c, q, "order_type", "order_type")
	q = applyUintParam(c, q, "business_id", "business_id")

	// Date range
	if fromStr := c.Query("created_from"); fromStr != "" {
		if t, err := time.Parse(time.RFC3339, fromStr); err == nil {
			q = q.Where("created_at >= ?", t)
		}
	}
	if toStr := c.Query("created_to"); toStr != "" {
		if t, err := time.Parse(time.RFC3339, toStr); err == nil {
			t = t.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
			q = q.Where("created_at <= ?", t)
		}
	}

	// Sorting
	sortBy := c.DefaultQuery("sort", "created_at")
	sortOrder := c.DefaultQuery("order", "desc")
	validSorts := map[string]string{
		"created_at":   "created_at",
		"total_amount": "total_amount",
		"status":       "status",
	}
	if col, ok := validSorts[sortBy]; ok {
		dir := "ASC"
		if strings.ToLower(sortOrder) == "desc" {
			dir = "DESC"
		}
		q = q.Order(col + " " + dir)
	} else {
		q = q.Order("created_at DESC")
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	var orderList []orders.Order
	if err := q.Limit(limit).Offset(offset).Find(&orderList).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]OrderListItem, 0, len(orderList))
	for _, o := range orderList {
		items = append(items, enrichOrderListItem(o))
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// GetOrder returns detailed order information.
func GetOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	var order orders.Order
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).
		Preload("Business").
		Preload("Branch").
		Preload("Employee").
		Preload("DeliveryAgent").
		Preload("DeliveryAddress").
		Preload("Items.Product").
		Preload("Items.Variant").
		Preload("StatusHistory").
		First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": enrichOrderDetail(order)})
}

// GetActiveOrders returns currently active orders (not completed/cancelled).
func GetActiveOrders(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	activeStatuses := []string{
		string(orders.StatusPending),
		string(orders.StatusConfirmed),
		string(orders.StatusPreparing),
		string(orders.StatusReadyForPickup),
		string(orders.StatusOutForDelivery),
	}

	var orderList []orders.Order
	database.DB.Where("customer_id = ? AND status IN ?", customerID, activeStatuses).
		Preload("Business").
		Preload("Branch").
		Preload("DeliveryAgent").
		Preload("Items.Product").
		Preload("Items.Variant").
		Order("created_at DESC").
		Find(&orderList)

	items := make([]OrderListItem, 0, len(orderList))
	for _, o := range orderList {
		items = append(items, enrichOrderListItem(o))
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

// GetOrderTimeline returns status change timeline for an order.
func GetOrderTimeline(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	// Verify order belongs to customer
	var order orders.Order
	if err := database.DB.Select("id").Where("id = ? AND customer_id = ?", id, customerID).First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	var history []orders.OrderStatusHistory
	database.DB.Where("order_id = ?", id).
		Order("created_at ASC").
		Find(&history)

	items := make([]OrderTimelineItem, 0, len(history))
	for _, h := range history {
		items = append(items, OrderTimelineItem{
			ID:             h.ID,
			Status:         string(h.Status),
			PreviousStatus: "", // Not available in model
			Notes:          h.Comment,
			ChangedBy:      h.ChangedByEmployeeID,
			CreatedAt:      h.OccurredAt,
		})
	}

	// Add current status if not in history
	if len(items) == 0 || items[len(items)-1].Status != string(order.Status) {
		items = append(items, OrderTimelineItem{
			Status:    string(order.Status),
			Notes:     "Current status",
			CreatedAt: order.UpdatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

// CancelOrder cancels an order if allowed by status.
func CancelOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	var req struct {
		Reason string `json:"reason" form:"reason"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	tx := database.DB.Begin()
	if tx.Error != nil {
		utils.InternalError(c, tx.Error)
		return
	}
	var order orders.Order
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND customer_id = ?", id, customerID).First(&order).Error; err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Check if order can be cancelled
	cancellableStatuses := []string{
		string(orders.StatusPending),
		string(orders.StatusConfirmed),
	}
	canCancel := false
	for _, s := range cancellableStatuses {
		if order.Status == orders.OrderStatus(s) {
			canCancel = true
			break
		}
	}

	if !canCancel {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{
			"error": gin.H{
				"code":    "cannot_cancel",
				"message": "order cannot be cancelled in current status",
			},
		})
		return
	}
	if order.IsPaid || order.PaymentStatus == orders.PaymentPaid || order.PaymentStatus == orders.PaymentPartial {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "refund_unavailable", "message": "paid orders cannot be cancelled until refunds are configured"}})
		return
	}
	var calls []delivery.DeliveryCall
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", order.ID).Find(&calls).Error; err != nil {
		tx.Rollback()
		utils.InternalError(c, err)
		return
	}
	for _, call := range calls {
		if call.Status != delivery.DeliveryCallStatusAvailable && call.Status != delivery.DeliveryCallStatusCancelled {
			tx.Rollback()
			c.JSON(http.StatusConflict, gin.H{"error": "associated delivery is already in progress"})
			return
		}
	}
	var items []orders.OrderItem
	if err := tx.Where("order_id = ?", order.ID).Find(&items).Error; err != nil {
		tx.Rollback()
		utils.InternalError(c, err)
		return
	}
	now := time.Now().UTC()
	if order.StockRestoredAt == nil {
		for _, item := range items {
			if item.VariantID != nil {
				if err := products.AdjustVariantStock(tx, *item.VariantID, item.Quantity); err != nil {
					tx.Rollback()
					utils.InternalError(c, err)
					return
				}
			} else if item.ProductID != nil {
				if err := products.AdjustProductStock(tx, *item.ProductID, item.Quantity); err != nil {
					tx.Rollback()
					utils.InternalError(c, err)
					return
				}
			}
		}
		order.StockRestoredAt = &now
	}
	order.Status = orders.StatusCancelled
	order.CancelledAt = &now
	order.CancelReason = req.Reason

	if err := tx.Save(&order).Error; err != nil {
		tx.Rollback()
		utils.InternalError(c, err)
		return
	}
	for _, call := range calls {
		if call.Status == delivery.DeliveryCallStatusAvailable {
			if err := tx.Model(&delivery.DeliveryCall{}).Where("id = ? AND status = ?", call.ID, delivery.DeliveryCallStatusAvailable).Update("status", delivery.DeliveryCallStatusCancelled).Error; err != nil {
				tx.Rollback()
				utils.InternalError(c, err)
				return
			}
		}
	}

	// Add to status history
	history := orders.OrderStatusHistory{
		OrderID:             order.ID,
		Status:              orders.StatusCancelled,
		Comment:             req.Reason,
		ChangedByCustomerID: &customerID,
		OccurredAt:          now,
	}
	if err := tx.Create(&history).Error; err != nil {
		tx.Rollback()
		utils.InternalError(c, err)
		return
	}
	if err := tx.Commit().Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": enrichOrderDetail(order)})
}

// ReorderOrder creates a new cart from a previous order.
func ReorderOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	var order orders.Order
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).
		Preload("Items.Product").
		Preload("Items.Variant").
		First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Build a mock quote from order items
	now := time.Now().UTC()
	quote := &orders.CheckoutQuote{
		CustomerID: customerID,
		Orders:     []orders.BusinessOrderQuote{},
	}

	byBiz := make(map[uint]*orders.BusinessOrderQuote)
	for _, item := range order.Items {
		if item.ProductID == nil {
			continue
		}

		group, exists := byBiz[order.BusinessID]
		if !exists {
			group = &orders.BusinessOrderQuote{
				BusinessID:     order.BusinessID,
				CurrencyCode:   order.CurrencyCode,
				ExchangeRate:   order.EffectiveExchangeRate(),
				RateAsOf:       *order.RateAsOf,
				SubtotalAmount: 0,
				TotalAmount:    0,
			}
			byBiz[order.BusinessID] = group
			quote.Orders = append(quote.Orders, *group)
		}

		var variantID *uint
		if item.VariantID != nil {
			vid := *item.VariantID
			variantID = &vid
		}

		origPrice := item.UnitPrice
		if item.ExchangeRate != nil && *item.ExchangeRate > 0 {
			origPrice = item.UnitPrice * *item.ExchangeRate
		}

		origCurrency := ""
		if item.OriginalCurrency != nil {
			origCurrency = *item.OriginalCurrency
		}

		group.Items = append(group.Items, orders.QuotedItem{
			ProductID:         *item.ProductID,
			VariantID:         variantID,
			ProductName:       item.ProductName,
			ProductSKU:        item.ProductSKU,
			VariantName:       item.VariantName,
			Unit:              item.Unit,
			Quantity:          item.Quantity,
			OriginalUnitPrice: origPrice,
			OriginalCurrency:  origCurrency,
			UnitPrice:         item.UnitPrice,
			TotalPrice:        item.TotalPrice,
			CurrencyCode:      order.CurrencyCode,
			ExchangeRate:      order.EffectiveExchangeRate(),
			RateAsOf:          *order.RateAsOf,
		})
		group.SubtotalAmount += item.TotalPrice
		group.TotalAmount += item.TotalPrice
	}

	cart, err := orders.CartFromCheckoutQuote(database.DB, customerID, quote, now)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": cart})
}

// GetOrderInvoice returns order invoice (for PDF generation).
func GetOrderInvoice(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	var order orders.Order
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).
		Preload("Business").
		Preload("Branch").
		Preload("Items.Product").
		Preload("Items.Variant").
		First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Build invoice data
	invoice := OrderInvoice{
		OrderNumber:   order.OrderNumber,
		OrderCode:     order.Code,
		CreatedAt:     order.CreatedAt,
		Status:        string(order.Status),
		OrderType:     string(order.OrderType),
		PaymentMethod: order.PaymentMethod,
		PaymentStatus: string(order.PaymentStatus),
		CustomerName:  order.CustomerName,
		CustomerPhone: order.CustomerPhone,
		Address:       order.Address,
		Business: BusinessInvoiceInfo{
			ID:   order.BusinessID,
			Name: order.Business.Name,
		},
		Items:          make([]InvoiceItem, 0, len(order.Items)),
		SubtotalAmount: order.SubtotalAmount,
		DiscountAmount: order.DiscountAmount,
		DeliveryFee:    order.DeliveryFee,
		DoorstepFee:    order.DoorstepFee,
		TotalAmount:    order.TotalAmount,
		CurrencyCode:   order.CurrencyCode,
	}

	if order.Branch != nil {
		invoice.Branch = &BranchInvoiceInfo{
			ID:      order.Branch.ID,
			Name:    order.Branch.Name,
			Address: order.Branch.Address,
		}
	}

	for _, item := range order.Items {
		currencyCode := ""
		if item.CurrencyCode != nil {
			currencyCode = *item.CurrencyCode
		}
		invoice.Items = append(invoice.Items, InvoiceItem{
			ProductName:  item.ProductName,
			VariantName:  item.VariantName,
			Unit:         item.Unit,
			Quantity:     item.Quantity,
			UnitPrice:    item.UnitPrice,
			TotalPrice:   item.TotalPrice,
			CurrencyCode: currencyCode,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": invoice})
}

// RateOrder submits a rating/review for an order.
func RateOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	var order orders.Order
	if err := database.DB.Preload("Items").Where("id = ? AND customer_id = ?", id, customerID).First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Only allow rating for completed/delivered orders
	if order.Status != orders.StatusDelivered && order.Status != orders.StatusCompleted {
		c.JSON(http.StatusConflict, gin.H{
			"error": gin.H{
				"code":    "cannot_rate",
				"message": "can only rate completed orders",
			},
		})
		return
	}

	var req struct {
		BusinessRating int          `json:"business_rating" binding:"required,min=1,max=5"`
		ProductRatings map[uint]int `json:"product_ratings"` // product_id -> rating
		DeliveryRating *int         `json:"delivery_rating"`
		Comment        string       `json:"comment"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.DeliveryRating != nil && (*req.DeliveryRating < 1 || *req.DeliveryRating > 5) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "delivery_rating must be between 1 and 5"})
		return
	}
	if req.DeliveryRating != nil && order.DeliveryAgentID == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "order has no assigned delivery agent"})
		return
	}
	orderProducts := make(map[uint]bool, len(order.Items))
	for _, item := range order.Items {
		if item.ProductID != nil {
			orderProducts[*item.ProductID] = true
		}
	}
	for productID, rating := range req.ProductRatings {
		if !orderProducts[productID] || rating < 1 || rating > 5 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "product_ratings must contain only products from this order rated from 1 to 5"})
			return
		}
	}

	reviews := []feedback.Review{{
		TargetType: feedback.TargetBusiness, TargetID: order.BusinessID, BusinessID: &order.BusinessID,
		OrderID: &order.ID, CustomerID: customerID, Rating: float64(req.BusinessRating), Comment: req.Comment,
		IsVerifiedPurchase: true, IsApproved: true,
	}}
	for productID, rating := range req.ProductRatings {
		pid := productID
		reviews = append(reviews, feedback.Review{
			TargetType: feedback.TargetProduct, TargetID: productID, ProductID: &pid, OrderID: &order.ID,
			CustomerID: customerID, Rating: float64(rating), Comment: req.Comment,
			IsVerifiedPurchase: true, IsApproved: true,
		})
	}
	if req.DeliveryRating != nil {
		driverID := *order.DeliveryAgentID
		reviews = append(reviews, feedback.Review{
			TargetType: feedback.TargetDriver, TargetID: driverID, DriverID: &driverID, OrderID: &order.ID,
			CustomerID: customerID, Rating: float64(*req.DeliveryRating), Comment: req.Comment,
			IsVerifiedPurchase: true, IsApproved: true,
		})
	}
	tx := database.DB.Begin()
	if tx.Error != nil {
		utils.InternalError(c, tx.Error)
		return
	}
	var locked orders.Order
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND customer_id = ?", id, customerID).First(&locked).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}
	if locked.Status != orders.StatusDelivered && locked.Status != orders.StatusCompleted {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "order status changed; it can no longer be rated"})
		return
	}
	for _, review := range reviews {
		var count int64
		if err := tx.Model(&feedback.Review{}).Where("order_id = ? AND customer_id = ? AND target_type = ? AND target_id = ?", order.ID, customerID, review.TargetType, review.TargetID).Count(&count).Error; err != nil {
			tx.Rollback()
			utils.InternalError(c, err)
			return
		}
		if count > 0 {
			tx.Rollback()
			c.JSON(http.StatusConflict, gin.H{"error": "a review for this order target already exists"})
			return
		}
		if err := tx.Create(&review).Error; err != nil {
			tx.Rollback()
			utils.InternalError(c, err)
			return
		}
		switch review.TargetType {
		case feedback.TargetBusiness:
			if err := tx.Model(&users.BusinessAccount{}).Where("id = ?", review.TargetID).UpdateColumns(map[string]any{
				"rating":       gorm.Expr("ROUND(((rating * review_count + ?) / (review_count + 1))::numeric, 2)", review.Rating),
				"review_count": gorm.Expr("review_count + 1"),
			}).Error; err != nil {
				tx.Rollback()
				utils.InternalError(c, err)
				return
			}
		case feedback.TargetProduct:
			if err := products.ApplyRating(tx, review.TargetID, review.Rating); err != nil {
				tx.Rollback()
				utils.InternalError(c, err)
				return
			}
		case feedback.TargetDriver:
			if err := tx.Model(&users.DeliveryAgent{}).Where("id = ?", review.TargetID).UpdateColumns(map[string]any{
				"rating":       gorm.Expr("ROUND(((rating * review_count + ?) / (review_count + 1))::numeric, 2)", review.Rating),
				"review_count": gorm.Expr("review_count + 1"),
			}).Error; err != nil {
				tx.Rollback()
				utils.InternalError(c, err)
				return
			}
		}
	}
	if err := tx.Commit().Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "reviews submitted", "count": len(reviews)})
}

// TipDeliveryAgent adds a tip for the delivery agent.
func TipDeliveryAgent(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	var order orders.Order
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if order.DeliveryAgentID == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "no delivery agent assigned"})
		return
	}

	var req struct {
		Amount float64 `json:"amount" binding:"required,gt=0"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusNotImplemented, gin.H{"error": gin.H{
		"code": "tip_payment_unavailable", "message": "tip payments are not configured; no tip was charged or recorded",
	}})
}

// ==================== RESPONSE TYPES ====================

// OrderListItem represents an order in list view.
type OrderListItem struct {
	ID              uint       `json:"id"`
	Code            string     `json:"code"`
	OrderNumber     string     `json:"order_number"`
	Status          string     `json:"status"`
	OrderType       string     `json:"order_type"`
	TotalAmount     float64    `json:"total_amount"`
	CurrencyCode    string     `json:"currency_code"`
	ItemCount       int        `json:"item_count"`
	BusinessID      uint       `json:"business_id"`
	BusinessName    string     `json:"business_name"`
	BusinessLogo    string     `json:"business_logo"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	EstimatedReady  *time.Time `json:"estimated_ready_time,omitempty"`
	DeliveryAgentID *uint      `json:"delivery_agent_id,omitempty"`
	CanCancel       bool       `json:"can_cancel"`
	CanReorder      bool       `json:"can_reorder"`
	CanRate         bool       `json:"can_rate"`
}

// OrderDetailItem represents an order in detail view.
type OrderDetailItem struct {
	OrderListItem
	CustomerName         string              `json:"customer_name"`
	CustomerPhone        string              `json:"customer_phone"`
	Address              string              `json:"address"`
	DeliveryInstructions string              `json:"delivery_instructions,omitempty"`
	Latitude             float64             `json:"latitude,omitempty"`
	Longitude            float64             `json:"longitude,omitempty"`
	Branch               *BranchInfo         `json:"branch,omitempty"`
	Employee             *EmployeeInfo       `json:"employee,omitempty"`
	DeliveryAgent        *DeliveryAgentInfo  `json:"delivery_agent,omitempty"`
	DeliveryAddress      *AddressInfo        `json:"delivery_address,omitempty"`
	SubtotalAmount       float64             `json:"subtotal_amount"`
	DiscountAmount       float64             `json:"discount_amount"`
	DeliveryFee          float64             `json:"delivery_fee"`
	DoorstepFee          float64             `json:"doorstep_fee"`
	IsDoorstepDelivery   bool                `json:"is_doorstep_delivery"`
	PaymentMethod        string              `json:"payment_method"`
	PaymentStatus        string              `json:"payment_status"`
	IsPaid               bool                `json:"is_paid"`
	PaidAt               *time.Time          `json:"paid_at,omitempty"`
	Items                []OrderItemDetail   `json:"items"`
	StatusHistory        []OrderTimelineItem `json:"status_history"`
	CourierProofPhoto    string              `json:"courier_proof_photo,omitempty"`
	CancelReason         string              `json:"cancel_reason,omitempty"`
	CancelledAt          *time.Time          `json:"cancelled_at,omitempty"`
	CompletedAt          *time.Time          `json:"completed_at,omitempty"`
	CustomerNotes        string              `json:"customer_notes,omitempty"`
}

// OrderItemDetail represents an order item in detail view.
type OrderItemDetail struct {
	ID                uint       `json:"id"`
	ProductID         *uint      `json:"product_id,omitempty"`
	VariantID         *uint      `json:"variant_id,omitempty"`
	ProductName       string     `json:"product_name"`
	ProductSKU        string     `json:"product_sku,omitempty"`
	VariantName       string     `json:"variant_name,omitempty"`
	Unit              string     `json:"unit"`
	Quantity          float64    `json:"quantity"`
	UnitPrice         float64    `json:"unit_price"`
	TotalPrice        float64    `json:"total_price"`
	CurrencyCode      string     `json:"currency_code"`
	OriginalUnitPrice *float64   `json:"original_unit_price,omitempty"`
	OriginalCurrency  *string    `json:"original_currency,omitempty"`
	ExchangeRate      *float64   `json:"exchange_rate,omitempty"`
	RateAsOf          *time.Time `json:"rate_as_of,omitempty"`
	Status            string     `json:"status,omitempty"` // For kitchen items
}

// OrderTimelineItem represents a status change event.
type OrderTimelineItem struct {
	ID             uint      `json:"id"`
	Status         string    `json:"status"`
	PreviousStatus string    `json:"previous_status,omitempty"`
	Notes          string    `json:"notes,omitempty"`
	ChangedBy      *uint     `json:"changed_by,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// OrderInvoice represents an order invoice.
type OrderInvoice struct {
	OrderNumber    string              `json:"order_number"`
	OrderCode      string              `json:"order_code"`
	CreatedAt      time.Time           `json:"created_at"`
	Status         string              `json:"status"`
	OrderType      string              `json:"order_type"`
	PaymentMethod  string              `json:"payment_method"`
	PaymentStatus  string              `json:"payment_status"`
	CustomerName   string              `json:"customer_name"`
	CustomerPhone  string              `json:"customer_phone"`
	Address        string              `json:"address"`
	Business       BusinessInvoiceInfo `json:"business"`
	Branch         *BranchInvoiceInfo  `json:"branch,omitempty"`
	Items          []InvoiceItem       `json:"items"`
	SubtotalAmount float64             `json:"subtotal_amount"`
	DiscountAmount float64             `json:"discount_amount"`
	DeliveryFee    float64             `json:"delivery_fee"`
	DoorstepFee    float64             `json:"doorstep_fee"`
	TotalAmount    float64             `json:"total_amount"`
	CurrencyCode   string              `json:"currency_code"`
}

// BusinessInvoiceInfo represents business info in invoice.
type BusinessInvoiceInfo struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// BranchInvoiceInfo represents branch info in invoice.
type BranchInvoiceInfo struct {
	ID      uint   `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
}

// InvoiceItem represents an invoice line item.
type InvoiceItem struct {
	ProductName  string  `json:"product_name"`
	VariantName  string  `json:"variant_name,omitempty"`
	Unit         string  `json:"unit"`
	Quantity     float64 `json:"quantity"`
	UnitPrice    float64 `json:"unit_price"`
	TotalPrice   float64 `json:"total_price"`
	CurrencyCode string  `json:"currency_code"`
}

// BranchInfo represents branch info in order detail.
type BranchInfo struct {
	ID      uint   `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Phone   string `json:"phone,omitempty"`
}

// EmployeeInfo represents employee info in order detail.
type EmployeeInfo struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
}

// DeliveryAgentInfo represents delivery agent info.
type DeliveryAgentInfo struct {
	ID      uint    `json:"id"`
	Name    string  `json:"name"`
	Phone   string  `json:"phone"`
	Avatar  string  `json:"avatar,omitempty"`
	Vehicle string  `json:"vehicle,omitempty"`
	Rating  float64 `json:"rating"`
}

// AddressInfo represents address info.
type AddressInfo struct {
	ID               uint   `json:"id"`
	Title            string `json:"title"`
	AddressLine      string `json:"address_line"`
	City             string `json:"city,omitempty"`
	District         string `json:"district,omitempty"`
	FormattedAddress string `json:"formatted_address"`
}

// enrichOrderListItem creates list view from order.
func enrichOrderListItem(o orders.Order) OrderListItem {
	itemCount := 0
	for _, item := range o.Items {
		itemCount += int(item.Quantity)
	}

	businessName := ""
	businessLogo := ""
	if o.Business != nil {
		businessName = o.Business.Name
		businessLogo = o.Business.Logo
	}

	// Check if cancellable
	cancellableStatuses := []orders.OrderStatus{
		orders.StatusPending,
		orders.StatusConfirmed,
	}
	canCancel := false
	for _, s := range cancellableStatuses {
		if o.Status == s {
			canCancel = true
			break
		}
	}

	// Can rate if completed/delivered
	canRate := o.Status == orders.StatusDelivered || o.Status == orders.StatusCompleted

	return OrderListItem{
		ID:              o.ID,
		Code:            o.Code,
		OrderNumber:     o.OrderNumber,
		Status:          string(o.Status),
		OrderType:       string(o.OrderType),
		TotalAmount:     o.TotalAmount,
		CurrencyCode:    o.CurrencyCode,
		ItemCount:       itemCount,
		BusinessID:      o.BusinessID,
		BusinessName:    businessName,
		BusinessLogo:    businessLogo,
		CreatedAt:       o.CreatedAt,
		UpdatedAt:       o.UpdatedAt,
		EstimatedReady:  o.EstimatedReadyTime,
		DeliveryAgentID: o.DeliveryAgentID,
		CanCancel:       canCancel,
		CanReorder:      true,
		CanRate:         canRate,
	}
}

// enrichOrderDetail creates detail view from order.
func enrichOrderDetail(o orders.Order) OrderDetailItem {
	base := enrichOrderListItem(o)

	items := make([]OrderItemDetail, 0, len(o.Items))
	for _, item := range o.Items {
		currencyCode := ""
		if item.CurrencyCode != nil {
			currencyCode = *item.CurrencyCode
		}
		origCurrency := ""
		if item.OriginalCurrency != nil {
			origCurrency = *item.OriginalCurrency
		}
		items = append(items, OrderItemDetail{
			ID:                item.ID,
			ProductID:         item.ProductID,
			VariantID:         item.VariantID,
			ProductName:       item.ProductName,
			ProductSKU:        item.ProductSKU,
			VariantName:       item.VariantName,
			Unit:              item.Unit,
			Quantity:          item.Quantity,
			UnitPrice:         item.UnitPrice,
			TotalPrice:        item.TotalPrice,
			CurrencyCode:      currencyCode,
			OriginalUnitPrice: item.OriginalUnitPrice,
			OriginalCurrency:  &origCurrency,
			ExchangeRate:      item.ExchangeRate,
			RateAsOf:          item.RateAsOf,
		})
	}

	history := make([]OrderTimelineItem, 0, len(o.StatusHistory))
	for _, h := range o.StatusHistory {
		history = append(history, OrderTimelineItem{
			ID:             h.ID,
			Status:         string(h.Status),
			PreviousStatus: "", // Not available in model
			Notes:          h.Comment,
			ChangedBy:      h.ChangedByEmployeeID,
			CreatedAt:      h.OccurredAt,
		})
	}

	var branch *BranchInfo
	if o.Branch != nil {
		branch = &BranchInfo{
			ID:      o.Branch.ID,
			Name:    o.Branch.Name,
			Address: o.Branch.Address,
			Phone:   o.Branch.Phone,
		}
	}

	var employee *EmployeeInfo
	if o.Employee != nil {
		employee = &EmployeeInfo{
			ID:   o.Employee.ID,
			Name: o.Employee.FirstName + " " + o.Employee.LastName,
			Role: string(o.Employee.Role),
		}
	}

	var deliveryAgent *DeliveryAgentInfo
	if o.DeliveryAgent != nil {
		deliveryAgent = &DeliveryAgentInfo{
			ID:      o.DeliveryAgent.ID,
			Name:    o.DeliveryAgent.Name,
			Phone:   o.DeliveryAgent.PhoneNumber,
			Avatar:  o.DeliveryAgent.Avatar,
			Vehicle: o.DeliveryAgent.VehicleType + " " + o.DeliveryAgent.VehicleNumber,
			Rating:  o.DeliveryAgent.Rating,
		}
	}

	var deliveryAddress *AddressInfo
	if o.DeliveryAddress != nil {
		deliveryAddress = &AddressInfo{
			ID:               o.DeliveryAddress.ID,
			Title:            o.DeliveryAddress.Title,
			AddressLine:      o.DeliveryAddress.AddressLine,
			FormattedAddress: buildFormattedAddress(*o.DeliveryAddress),
		}
		if o.DeliveryAddress.City != nil {
			deliveryAddress.City = o.DeliveryAddress.City.Name
		}
		if o.DeliveryAddress.District != nil {
			deliveryAddress.District = o.DeliveryAddress.District.Name
		}
	}

	return OrderDetailItem{
		OrderListItem:        base,
		CustomerName:         o.CustomerName,
		CustomerPhone:        o.CustomerPhone,
		Address:              o.Address,
		DeliveryInstructions: o.DeliveryInstructions,
		Latitude:             o.Latitude,
		Longitude:            o.Longitude,
		Branch:               branch,
		Employee:             employee,
		DeliveryAgent:        deliveryAgent,
		DeliveryAddress:      deliveryAddress,
		SubtotalAmount:       o.SubtotalAmount,
		DiscountAmount:       o.DiscountAmount,
		DeliveryFee:          o.DeliveryFee,
		DoorstepFee:          o.DoorstepFee,
		IsDoorstepDelivery:   o.IsDoorstepDelivery,
		PaymentMethod:        o.PaymentMethod,
		PaymentStatus:        string(o.PaymentStatus),
		IsPaid:               o.IsPaid,
		PaidAt:               o.PaidAt,
		Items:                items,
		StatusHistory:        history,
		CourierProofPhoto:    o.CourierProofPhoto,
		CancelReason:         o.CancelReason,
		CancelledAt:          o.CancelledAt,
		CompletedAt:          o.CompletedAt,
		CustomerNotes:        o.CustomerNotes,
	}
}

// buildFormattedAddress creates formatted address from UserAddress.
func buildFormattedAddress(a users.UserAddress) string {
	parts := []string{a.AddressLine}
	if a.Building != "" {
		parts = append(parts, "б. "+a.Building)
	}
	if a.Entrance != "" {
		parts = append(parts, "п. "+a.Entrance)
	}
	if a.Floor != "" {
		parts = append(parts, "г. "+a.Floor)
	}
	if a.Apartment != "" {
		parts = append(parts, "кв. "+a.Apartment)
	}
	if a.DoorPhone != "" {
		parts = append(parts, "домофон "+a.DoorPhone)
	}
	if a.City != nil && a.City.Name != "" {
		parts = append(parts, a.City.Name)
	}
	if a.District != nil && a.District.Name != "" {
		parts = append(parts, a.District.Name)
	}
	if a.Street != nil && a.Street.Name != "" {
		parts = append(parts, a.Street.Name)
	}
	return strings.Join(parts, ", ")
}
