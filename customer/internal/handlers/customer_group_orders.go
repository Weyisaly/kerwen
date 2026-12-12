package handlers

import (
	"caravan/pkg/database"
	"caravan/pkg/middleware"
	"caravan/pkg/models/orders"
	"caravan/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== GROUP ORDERS ====================

// ListGroupOrders returns group orders for the customer (as creator or participant).
func ListGroupOrders(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	statusStr := c.Query("status")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	var status *orders.GroupOrderStatus
	if statusStr != "" {
		s := orders.GroupOrderStatus(strings.ToUpper(statusStr))
		status = &s
	}

	groups, total, err := orders.GetGroupOrders(database.DB, customerID, status, page, limit)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(groups))
	for _, g := range groups {
		items = append(items, groupOrderToResponse(&g))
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

// GetGroupOrder returns a specific group order with full details.
func GetGroupOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid group order id"})
		return
	}

	group, err := orders.GetGroupOrderDetail(database.DB, uint(id), customerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "group order not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": groupOrderToDetailResponse(group)})
}

// CreateGroupOrder creates a new group order.
func CreateGroupOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		BranchID                   *uint   `json:"branch_id"`
		Name                       string  `json:"name" binding:"required"`
		Description                string  `json:"description"`
		Type                       string  `json:"type" binding:"required"` // OFFICE, FRIENDS, FAMILY, EVENT, BULK_BUY
		MinParticipants            int     `json:"min_participants" binding:"required,gte=2"`
		MaxParticipants            int     `json:"max_participants" binding:"required,gte=2"`
		OrderDeadline              *string `json:"order_deadline"`
		AutoSubmit                 bool    `json:"auto_submit"`
		DeliveryType               string  `json:"delivery_type" binding:"required"` // DELIVERY, PICKUP
		DeliveryAddressID          *uint   `json:"delivery_address_id"`
		DeliveryInstructions       string  `json:"delivery_instructions"`
		DeliveryTimeWindowStart    *string `json:"delivery_time_window_start"`
		DeliveryTimeWindowEnd      *string `json:"delivery_time_window_end"`
		PaymentMethod              string  `json:"payment_method"` // SPLIT, CREATOR_PAYS, COLLECTOR_PAYS
		CollectorID                *uint   `json:"collector_id"`
		GroupDiscountPercent       float64 `json:"group_discount_percent"`
		GroupDiscountMinOrders     int     `json:"group_discount_min_orders"`
		CurrencyCode               string  `json:"currency_code"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate type
	validTypes := map[string]bool{
		"OFFICE": true, "FRIENDS": true, "FAMILY": true, "EVENT": true, "BULK_BUY": true,
	}
	if !validTypes[strings.ToUpper(req.Type)] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid group order type"})
		return
	}

	// Validate payment method
	if req.PaymentMethod == "" {
		req.PaymentMethod = "SPLIT"
	}
	validPaymentMethods := map[string]bool{
		"SPLIT": true, "CREATOR_PAYS": true, "COLLECTOR_PAYS": true,
	}
	if !validPaymentMethods[req.PaymentMethod] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment method"})
		return
	}

	// Validate min/max participants
	if req.MaxParticipants < req.MinParticipants {
		c.JSON(http.StatusBadRequest, gin.H{"error": "max_participants must be >= min_participants"})
		return
	}

	// Parse deadline
	var deadline *time.Time
	if req.OrderDeadline != nil && *req.OrderDeadline != "" {
		if t, err := time.Parse(time.RFC3339, *req.OrderDeadline); err == nil {
			deadline = &t
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order_deadline format"})
			return
		}
	}

	// Parse delivery time window
	var windowStart, windowEnd *time.Time
	if req.DeliveryTimeWindowStart != nil && *req.DeliveryTimeWindowStart != "" {
		if t, err := time.Parse(time.RFC3339, *req.DeliveryTimeWindowStart); err == nil {
			windowStart = &t
		}
	}
	if req.DeliveryTimeWindowEnd != nil && *req.DeliveryTimeWindowEnd != "" {
		if t, err := time.Parse(time.RFC3339, *req.DeliveryTimeWindowEnd); err == nil {
			windowEnd = &t
		}
	}

	groupReq := orders.CreateGroupOrderRequest{
		BranchID:                   req.BranchID,
		Name:                       req.Name,
		Description:                req.Description,
		Type:                       orders.GroupOrderType(strings.ToUpper(req.Type)),
		MinParticipants:            req.MinParticipants,
		MaxParticipants:            req.MaxParticipants,
		OrderDeadline:              deadline,
		AutoSubmit:                 req.AutoSubmit,
		DeliveryType:               orders.OrderType(req.DeliveryType),
		DeliveryAddressID:          req.DeliveryAddressID,
		DeliveryInstructions:       req.DeliveryInstructions,
		DeliveryTimeWindowStart:    windowStart,
		DeliveryTimeWindowEnd:      windowEnd,
		PaymentMethod:              req.PaymentMethod,
		CollectorID:                req.CollectorID,
		GroupDiscountPercent:       req.GroupDiscountPercent,
		GroupDiscountMinOrders:     req.GroupDiscountMinOrders,
		CurrencyCode:               req.CurrencyCode,
	}

	group, err := orders.CreateGroupOrder(database.DB, customerID, 0, groupReq)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	// Reload with relations
	database.DB.Preload("Creator").Preload("Business").Preload("Branch").
		Preload("Participants.Customer").Preload("Items.Product").Preload("Items.Variant").
		Preload("DeliveryAddress").First(group, group.ID)

	c.JSON(http.StatusCreated, gin.H{"data": groupOrderToDetailResponse(group)})
}

// AddItemToGroupOrder adds an item for the current participant.
func AddItemToGroupOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid group order id"})
		return
	}

	var req struct {
		ProductID  uint    `json:"product_id" binding:"required"`
		VariantID  *uint   `json:"variant_id"`
		Quantity   float64 `json:"quantity" binding:"required,gt=0"`
		Notes      string  `json:"notes"`
		Attributes map[string]any `json:"attributes"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Find participant
	var participant orders.GroupOrderParticipant
	if err := database.DB.Where("group_order_id = ? AND customer_id = ? AND status = ?", id, customerID, "ACTIVE").First(&participant).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "you are not a participant in this group order"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	var group orders.GroupOrder
	if err := database.DB.First(&group, id).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Add item
	item, err := group.AddItem(database.DB, participant.ID, req.ProductID, req.VariantID, req.Quantity, req.Notes, req.Attributes)
	if err != nil {
		if errors.Is(err, gorm.ErrInvalidData) {
			c.JSON(http.StatusConflict, gin.H{"error": "group order not open for adding items"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": groupOrderItemToResponse(item)})
}

// UpdateGroupOrderItem updates a group order item.
func UpdateGroupOrderItem(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid item id"})
		return
	}

	var req struct {
		Quantity   *float64 `json:"quantity"`
		Notes      *string  `json:"notes"`
		Attributes map[string]any `json:"attributes"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify ownership
	var item orders.GroupOrderItem
	if err := database.DB.Where("id = ?", id).
		Joins("JOIN group_order_participants ON group_order_participants.id = group_order_items.participant_id").
		Where("group_order_participants.customer_id = ?", customerID).
		First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "item not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	updates := map[string]any{}
	if req.Quantity != nil {
		if *req.Quantity <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "quantity must be positive"})
			return
		}
		updates["quantity"] = *req.Quantity
		// Recalculate total price
		updates["total_price"] = *req.Quantity * item.UnitPrice
	}
	if req.Notes != nil {
		updates["notes"] = *req.Notes
	}
	if req.Attributes != nil {
		updates["attributes"] = req.Attributes
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&item).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
		database.DB.First(&item, item.ID)
	}

	c.JSON(http.StatusOK, gin.H{"data": groupOrderItemToResponse(&item)})
}

// RemoveGroupOrderItem removes an item from group order.
func RemoveGroupOrderItem(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid item id"})
		return
	}

	// Verify ownership and delete
	result := database.DB.Where("id = ?", id).
		Joins("JOIN group_order_participants ON group_order_participants.id = group_order_items.participant_id").
		Where("group_order_participants.customer_id = ?", customerID).
		Delete(&orders.GroupOrderItem{})

	if result.Error != nil {
		utils.InternalError(c, result.Error)
		return
	}

	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "item not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "item removed"})
}

// JoinGroupOrder joins a group order via invite token.
func JoinGroupOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		Token string `json:"token" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	participant, err := orders.AcceptInvite(database.DB, req.Token, customerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "invalid or expired invite token"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": participantToResponse(participant)})
}

// InviteToGroupOrder generates an invite link for a participant.
func InviteToGroupOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid group order id"})
		return
	}

	var req struct {
		Phone string `json:"phone" binding:"required"`
		Name  string `json:"name"`
		Role  string `json:"role"` // PARTICIPANT, PAYER, COLLECTOR
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify ownership (must be creator)
	var group orders.GroupOrder
	if err := database.DB.Where("id = ? AND creator_id = ?", id, customerID).First(&group).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "group order not found or you are not the creator"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	role := orders.GroupOrderParticipantRole(strings.ToUpper(req.Role))
	if role == "" {
		role = orders.GroupOrderRoleParticipant
	}

	inviteURL, err := group.InviteParticipant(database.DB, req.Phone, req.Name, role)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"invite_url": inviteURL})
}

// LeaveGroupOrder removes the current user from a group order.
func LeaveGroupOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid group order id"})
		return
	}

	var group orders.GroupOrder
	if err := database.DB.First(&group, id).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	if group.CreatorID == customerID {
		c.JSON(http.StatusConflict, gin.H{"error": "creator cannot leave, cancel the group order instead"})
		return
	}

	if err := group.RemoveParticipant(database.DB, customerID); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "left group order"})
}

// SubmitGroupOrder submits the group order to the business.
func SubmitGroupOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid group order id"})
		return
	}

	var group orders.GroupOrder
	if err := database.DB.Where("id = ? AND creator_id = ?", id, customerID).First(&group).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "group order not found or you are not the creator"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if err := group.Submit(database.DB); err != nil {
		if errors.Is(err, gorm.ErrInvalidData) {
			c.JSON(http.StatusConflict, gin.H{"error": "cannot submit: not enough participants or invalid status"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "group order submitted", "data": groupOrderToResponse(&group)})
}

// CancelGroupOrder cancels a group order.
func CancelGroupOrder(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid group order id"})
		return
	}

	var req struct {
		Reason string `json:"reason"`
	}
	utils.BindAny(c, &req)

	var group orders.GroupOrder
	if err := database.DB.Where("id = ? AND creator_id = ?", id, customerID).First(&group).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "group order not found or you are not the creator"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if err := group.Cancel(database.DB, req.Reason); err != nil {
		if errors.Is(err, gorm.ErrInvalidData) {
			c.JSON(http.StatusConflict, gin.H{"error": "cannot cancel in current status"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "group order cancelled"})
}

// ==================== RESPONSE HELPERS ====================

func groupOrderToResponse(g *orders.GroupOrder) gin.H {
	creatorName := ""
	if g.Creator != nil {
		creatorName = g.Creator.FullName()
	}
	businessName := ""
	if g.Business != nil {
		businessName = g.Business.Name
	}

	var deadline *string
	if g.OrderDeadline != nil {
		t := g.OrderDeadline.Format(time.RFC3339)
		deadline = &t
	}

	return gin.H{
		"id":                       g.ID,
		"code":                     g.Code,
		"name":                     g.Name,
		"description":              g.Description,
		"type":                     string(g.Type),
		"status":                   string(g.Status),
		"creator_id":               g.CreatorID,
		"creator_name":             creatorName,
		"business_id":              g.BusinessID,
		"business_name":            businessName,
		"min_participants":         g.MinParticipants,
		"max_participants":         g.MaxParticipants,
		"total_participants":       g.TotalParticipants,
		"order_deadline":           deadline,
		"auto_submit":              g.AutoSubmit,
		"delivery_type":            string(g.DeliveryType),
		"payment_method":           g.PaymentMethod,
		"group_discount_percent":   g.GroupDiscountPercent,
		"group_discount_min_orders": g.GroupDiscountMinOrders,
		"total_items":              g.TotalItems,
		"subtotal_amount":          g.SubtotalAmount,
		"discount_amount":          g.DiscountAmount,
		"delivery_fee":             g.DeliveryFee,
		"total_amount":             g.TotalAmount,
		"currency_code":            g.CurrencyCode,
		"created_at":               g.CreatedAt,
		"updated_at":               g.UpdatedAt,
	}
}

func groupOrderToDetailResponse(g *orders.GroupOrder) gin.H {
	base := groupOrderToResponse(g)

	participants := make([]gin.H, 0, len(g.Participants))
	for _, p := range g.Participants {
		participants = append(participants, participantToResponse(&p))
	}

	items := make([]gin.H, 0, len(g.Items))
	for _, item := range g.Items {
		items = append(items, groupOrderItemToResponse(&item))
	}

	var deadline *string
	if g.OrderDeadline != nil {
		t := g.OrderDeadline.Format(time.RFC3339)
		deadline = &t
	}
	_ = deadline // Used in response
	var windowStart, windowEnd *string
	if g.DeliveryTimeWindowStart != nil {
		t := g.DeliveryTimeWindowStart.Format(time.RFC3339)
		windowStart = &t
	}
	if g.DeliveryTimeWindowEnd != nil {
		t := g.DeliveryTimeWindowEnd.Format(time.RFC3339)
		windowEnd = &t
	}

	base["participants"] = participants
	base["items"] = items
	base["delivery_address_id"] = g.DeliveryAddressID
	base["delivery_instructions"] = g.DeliveryInstructions
	base["delivery_time_window_start"] = windowStart
	base["delivery_time_window_end"] = windowEnd
	base["collector_id"] = g.CollectorID

	return base
}

func participantToResponse(p *orders.GroupOrderParticipant) gin.H {
	customerName := ""
	customerPhone := ""
	if p.Customer != nil {
		customerName = p.Customer.FullName()
		customerPhone = p.Customer.Phone
	}

	return gin.H{
		"id":                 p.ID,
		"customer_id":        p.CustomerID,
		"customer_name":      customerName,
		"customer_phone":     customerPhone,
		"role":               string(p.Role),
		"status":             p.Status,
		"has_paid":           p.HasPaid,
		"paid_amount":        p.PaidAmount,
		"owed_amount":        p.OwedAmount,
		"payment_method":     p.PaymentMethod,
		"delivery_address_id": p.DeliveryAddressID,
		"notify_on_updates":  p.NotifyOnUpdates,
		"notify_on_deadline": p.NotifyOnDeadline,
		"created_at":         p.CreatedAt,
	}
}

func groupOrderItemToResponse(item *orders.GroupOrderItem) gin.H {
	productName := ""
	if item.Product != nil {
		productName = item.Product.Name
	}
	variantName := ""
	if item.Variant != nil {
		variantName = item.Variant.Name
	}

	return gin.H{
		"id":              item.ID,
		"participant_id":  item.ParticipantID,
		"product_id":      item.ProductID,
		"product_name":    productName,
		"variant_id":      item.VariantID,
		"variant_name":    variantName,
		"quantity":        item.Quantity,
		"unit_price":      item.UnitPrice,
		"total_price":     item.TotalPrice,
		"currency_code":   item.CurrencyCode,
		"notes":           item.Notes,
		"attributes":      item.Attributes.Data(),
		"status":          item.Status,
		"created_at":      item.CreatedAt,
	}
}