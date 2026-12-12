package orders

import (
	"time"

	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// GroupOrderStatus represents the status of a group order.
type GroupOrderStatus string

const (
	GroupOrderStatusDraft     GroupOrderStatus = "DRAFT"     // Creator building the order
	GroupOrderStatusOpen      GroupOrderStatus = "OPEN"      // Accepting participants
	GroupOrderStatusClosing   GroupOrderStatus = "CLOSING"   // No new participants, finalizing
	GroupOrderStatusSubmitted GroupOrderStatus = "SUBMITTED" // Sent to business
	GroupOrderStatusConfirmed GroupOrderStatus = "CONFIRMED" // Business confirmed
	GroupOrderStatusPreparing GroupOrderStatus = "PREPARING" // Being prepared
	GroupOrderStatusReady     GroupOrderStatus = "READY"     // Ready for pickup/delivery
	GroupOrderStatusCompleted GroupOrderStatus = "COMPLETED" // All delivered
	GroupOrderStatusCancelled GroupOrderStatus = "CANCELLED" // Cancelled
	GroupOrderStatusFailed    GroupOrderStatus = "FAILED"    // Failed (e.g., min participants not met)
)

// GroupOrderType represents the type of group order.
type GroupOrderType string

const (
	GroupOrderTypeOffice  GroupOrderType = "OFFICE"   // Office lunch orders
	GroupOrderTypeFriends GroupOrderType = "FRIENDS"  // Friends gathering
	GroupOrderTypeFamily  GroupOrderType = "FAMILY"   // Family order
	GroupOrderTypeEvent   GroupOrderType = "EVENT"    // Event catering
	GroupOrderTypeBulkBuy GroupOrderType = "BULK_BUY" // Bulk purchasing for discount
)

// GroupOrderParticipantRole represents the role of a participant.
type GroupOrderParticipantRole string

const (
	GroupOrderRoleCreator     GroupOrderParticipantRole = "CREATOR"
	GroupOrderRoleParticipant GroupOrderParticipantRole = "PARTICIPANT"
	GroupOrderRolePayer       GroupOrderParticipantRole = "PAYER"     // Pays for everyone
	GroupOrderRoleCollector   GroupOrderParticipantRole = "COLLECTOR" // Collects money
)

// GroupOrder represents a collective/group order.
type GroupOrder struct {
	gorm.Model

	Code string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`

	// Creator
	CreatorID uint `json:"creator_id" form:"creator_id" gorm:"index;not null"`

	// Business
	BusinessID uint  `json:"business_id" form:"business_id" gorm:"index;not null"`
	BranchID   *uint `json:"branch_id,omitempty" form:"branch_id" gorm:"index"`

	// Details
	Name        string         `json:"name" form:"name" gorm:"size:120;not null"` // e.g., "Team Lunch - Friday"
	Description string         `json:"description,omitempty" form:"description" gorm:"size:500"`
	Type        GroupOrderType `json:"type" form:"type" gorm:"size:32;index"`

	// Settings
	MinParticipants int `json:"min_participants" form:"min_participants" gorm:"default:2"`
	MaxParticipants int `json:"max_participants" form:"max_participants" gorm:"default:50"`

	// Deadline
	OrderDeadline *time.Time `json:"order_deadline,omitempty" form:"order_deadline" gorm:"index"` // When to stop accepting orders
	AutoSubmit    bool       `json:"auto_submit" form:"auto_submit" gorm:"default:true"`          // Auto-submit at deadline

	// Delivery
	DeliveryType            OrderType  `json:"delivery_type" form:"delivery_type" gorm:"size:32;default:'DELIVERY'"`
	DeliveryAddressID       *uint      `json:"delivery_address_id,omitempty" form:"delivery_address_id" gorm:"index"`
	DeliveryInstructions    string     `json:"delivery_instructions,omitempty" form:"delivery_instructions" gorm:"size:500"`
	DeliveryTimeWindowStart *time.Time `json:"delivery_time_window_start,omitempty" gorm:"index"`
	DeliveryTimeWindowEnd   *time.Time `json:"delivery_time_window_end,omitempty" gorm:"index"`

	// Payment
	PaymentMethod string `json:"payment_method" form:"payment_method" gorm:"size:64;default:'SPLIT'"` // SPLIT, CREATOR_PAYS, COLLECTOR_PAYS
	CollectorID   *uint  `json:"collector_id,omitempty" form:"collector_id" gorm:"index"`

	// Discounts
	GroupDiscountPercent   float64 `json:"group_discount_percent" form:"group_discount_percent" gorm:"type:decimal(5,2);default:0"`
	GroupDiscountMinOrders int     `json:"group_discount_min_orders" form:"group_discount_min_orders" gorm:"default:0"` // Min orders for group discount

	// Status
	Status GroupOrderStatus `json:"status" form:"status" gorm:"size:32;default:'DRAFT';index"`

	// Timing
	SubmittedAt *time.Time `json:"submitted_at,omitempty" gorm:"index"`
	ConfirmedAt *time.Time `json:"confirmed_at,omitempty" gorm:"index"`
	CompletedAt *time.Time `json:"completed_at,omitempty" gorm:"index"`
	CancelledAt *time.Time `json:"cancelled_at,omitempty" gorm:"index"`

	// Totals (aggregated)
	TotalParticipants int     `json:"total_participants" gorm:"default:0"`
	TotalItems        int     `json:"total_items" gorm:"default:0"`
	SubtotalAmount    float64 `json:"subtotal_amount" gorm:"type:decimal(14,2);default:0"`
	DiscountAmount    float64 `json:"discount_amount" gorm:"type:decimal(14,2);default:0"`
	DeliveryFee       float64 `json:"delivery_fee" gorm:"type:decimal(14,2);default:0"`
	TotalAmount       float64 `json:"total_amount" gorm:"type:decimal(14,2);default:0"`

	// Currency
	CurrencyCode string `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT'"`

	// Relationships (populated via Preload)
	Creator         *users.Customer         `json:"creator,omitempty" gorm:"foreignKey:CreatorID;references:ID"`
	Business        *users.BusinessAccount  `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID"`
	Branch          *users.BusinessBranch   `json:"branch,omitempty" gorm:"foreignKey:BranchID;references:ID"`
	DeliveryAddress *users.UserAddress      `json:"delivery_address,omitempty" gorm:"foreignKey:DeliveryAddressID;references:ID"`
	Collector       *users.Customer         `json:"collector,omitempty" gorm:"foreignKey:CollectorID;references:ID"`
	Participants    []GroupOrderParticipant `json:"participants,omitempty" gorm:"foreignKey:GroupOrderID;references:ID"`
	Items           []GroupOrderItem        `json:"items,omitempty" gorm:"foreignKey:GroupOrderID;references:ID"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`
}

func (g *GroupOrder) BeforeCreate(tx *gorm.DB) error {
	if g.Code == "" {
		g.Code = "GRP-" + uuid.New().String()[:8]
	}
	if g.Status == "" {
		g.Status = GroupOrderStatusDraft
	}
	return nil
}

// GroupOrderParticipant represents a participant in a group order.
type GroupOrderParticipant struct {
	gorm.Model

	GroupOrderID uint `json:"group_order_id" form:"group_order_id" gorm:"index;not null"`

	CustomerID uint                      `json:"customer_id" form:"customer_id" gorm:"index;not null"`
	Role       GroupOrderParticipantRole `json:"role" form:"role" gorm:"size:32;default:'PARTICIPANT'"`

	// Status
	Status string `json:"status" form:"status" gorm:"size:32;default:'ACTIVE'"` // ACTIVE, LEFT, REMOVED

	// Payment
	HasPaid       bool    `json:"has_paid" gorm:"default:false"`
	PaidAmount    float64 `json:"paid_amount" gorm:"type:decimal(14,2);default:0"`
	OwedAmount    float64 `json:"owed_amount" gorm:"type:decimal(14,2);default:0"`
	PaymentMethod string  `json:"payment_method,omitempty" form:"payment_method" gorm:"size:64"`

	// Delivery (can override group delivery)
	DeliveryAddressID    *uint  `json:"delivery_address_id,omitempty" form:"delivery_address_id" gorm:"index"`
	DeliveryInstructions string `json:"delivery_instructions,omitempty" form:"delivery_instructions" gorm:"size:500"`

	// Notifications
	NotifyOnUpdates  bool `json:"notify_on_updates" gorm:"default:true"`
	NotifyOnDeadline bool `json:"notify_on_deadline" gorm:"default:true"`

	// Metadata
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`

	// Relationships (populated via Preload)
	Customer *users.Customer `json:"customer,omitempty" gorm:"foreignKey:CustomerID;references:ID"`
}

// GroupOrderItem represents an item in a participant's order within a group order.
type GroupOrderItem struct {
	gorm.Model

	GroupOrderID  uint `json:"group_order_id" form:"group_order_id" gorm:"index;not null"`
	ParticipantID uint `json:"participant_id" form:"participant_id" gorm:"index;not null"`

	ProductID uint    `json:"product_id" form:"product_id" gorm:"index;not null"`
	VariantID *uint   `json:"variant_id,omitempty" form:"variant_id" gorm:"index"`
	Quantity  float64 `json:"quantity" form:"quantity" gorm:"type:decimal(12,2);not null"`

	// Price snapshot
	UnitPrice    float64 `json:"unit_price" gorm:"type:decimal(14,2);not null"`
	TotalPrice   float64 `json:"total_price" gorm:"type:decimal(14,2);not null"`
	CurrencyCode string  `json:"currency_code" gorm:"size:3;default:'TMT'"`

	// Customizations
	Notes      string                             `json:"notes,omitempty" form:"notes" gorm:"size:500"`
	Attributes datatypes.JSONType[map[string]any] `json:"attributes,omitempty" gorm:"type:jsonb"` // e.g., "no onions", "extra spicy"

	// Status
	Status string `json:"status" form:"status" gorm:"size:32;default:'PENDING'"` // PENDING, CONFIRMED, PREPARING, READY, DELIVERED, CANCELLED

	// Relationships (populated via Preload)
	Product *products.Product        `json:"product,omitempty" gorm:"foreignKey:ProductID;references:ID"`
	Variant *products.ProductVariant `json:"variant,omitempty" gorm:"foreignKey:VariantID;references:ID"`
}

// CreateGroupOrder creates a new group order.
func CreateGroupOrder(db *gorm.DB, creatorID, businessID uint, req CreateGroupOrderRequest) (*GroupOrder, error) {
	group := &GroupOrder{
		CreatorID:               creatorID,
		BusinessID:              businessID,
		BranchID:                req.BranchID,
		Name:                    req.Name,
		Description:             req.Description,
		Type:                    req.Type,
		MinParticipants:         req.MinParticipants,
		MaxParticipants:         req.MaxParticipants,
		OrderDeadline:           req.OrderDeadline,
		AutoSubmit:              req.AutoSubmit,
		DeliveryType:            req.DeliveryType,
		DeliveryAddressID:       req.DeliveryAddressID,
		DeliveryInstructions:    req.DeliveryInstructions,
		DeliveryTimeWindowStart: req.DeliveryTimeWindowStart,
		DeliveryTimeWindowEnd:   req.DeliveryTimeWindowEnd,
		PaymentMethod:           req.PaymentMethod,
		CollectorID:             req.CollectorID,
		GroupDiscountPercent:    req.GroupDiscountPercent,
		GroupDiscountMinOrders:  req.GroupDiscountMinOrders,
		CurrencyCode:            req.CurrencyCode,
		Status:                  GroupOrderStatusDraft,
	}

	if err := db.Create(group).Error; err != nil {
		return nil, err
	}

	// Add creator as participant
	creatorPart := &GroupOrderParticipant{
		GroupOrderID: group.ID,
		CustomerID:   creatorID,
		Role:         GroupOrderRoleCreator,
		Status:       "ACTIVE",
	}
	db.Create(creatorPart)

	return group, nil
}

type CreateGroupOrderRequest struct {
	BranchID                *uint
	Name                    string
	Description             string
	Type                    GroupOrderType
	MinParticipants         int
	MaxParticipants         int
	OrderDeadline           *time.Time
	AutoSubmit              bool
	DeliveryType            OrderType
	DeliveryAddressID       *uint
	DeliveryInstructions    string
	DeliveryTimeWindowStart *time.Time
	DeliveryTimeWindowEnd   *time.Time
	PaymentMethod           string
	CollectorID             *uint
	GroupDiscountPercent    float64
	GroupDiscountMinOrders  int
	CurrencyCode            string
}

// AddParticipant adds a participant to the group order.
func (g *GroupOrder) AddParticipant(db *gorm.DB, customerID uint, role GroupOrderParticipantRole) (*GroupOrderParticipant, error) {
	if g.Status != GroupOrderStatusDraft && g.Status != GroupOrderStatusOpen {
		return nil, gorm.ErrInvalidData
	}

	// Check max participants
	if g.TotalParticipants >= g.MaxParticipants {
		return nil, gorm.ErrInvalidData
	}

	// Check if already participant
	var existing GroupOrderParticipant
	err := db.Where("group_order_id = ? AND customer_id = ?", g.ID, customerID).First(&existing).Error
	if err == nil {
		return &existing, nil
	}

	participant := &GroupOrderParticipant{
		GroupOrderID: g.ID,
		CustomerID:   customerID,
		Role:         role,
		Status:       "ACTIVE",
	}
	if err := db.Create(participant).Error; err != nil {
		return nil, err
	}

	// Update totals
	g.TotalParticipants++
	db.Save(g)

	return participant, nil
}

// RemoveParticipant removes a participant from the group order.
func (g *GroupOrder) RemoveParticipant(db *gorm.DB, customerID uint) error {
	if g.Status != GroupOrderStatusDraft && g.Status != GroupOrderStatusOpen {
		return gorm.ErrInvalidData
	}

	var participant GroupOrderParticipant
	if err := db.Where("group_order_id = ? AND customer_id = ?", g.ID, customerID).First(&participant).Error; err != nil {
		return err
	}

	if participant.Role == GroupOrderRoleCreator {
		return gorm.ErrInvalidData // Creator cannot leave
	}

	participant.Status = "LEFT"
	db.Save(&participant)

	// Delete their items
	db.Where("group_order_id = ? AND participant_id = ?", g.ID, participant.ID).Delete(&GroupOrderItem{})

	g.TotalParticipants--
	db.Save(g)

	return nil
}

// AddItem adds an item for a participant.
func (g *GroupOrder) AddItem(db *gorm.DB, participantID, productID uint, variantID *uint, quantity float64, notes string, attributes map[string]any) (*GroupOrderItem, error) {
	if g.Status != GroupOrderStatusDraft && g.Status != GroupOrderStatusOpen {
		return nil, gorm.ErrInvalidData
	}

	var participant GroupOrderParticipant
	if err := db.First(&participant, participantID).Error; err != nil {
		return nil, err
	}

	if participant.GroupOrderID != g.ID {
		return nil, gorm.ErrInvalidData
	}

	// Get product price
	var product products.Product
	db.First(&product, productID)

	item := &GroupOrderItem{
		GroupOrderID:  g.ID,
		ParticipantID: participantID,
		ProductID:     productID,
		VariantID:     variantID,
		Quantity:      quantity,
		UnitPrice:     product.BasePrice, // TODO: Apply group discount
		TotalPrice:    product.BasePrice * quantity,
		CurrencyCode:  g.CurrencyCode,
		Notes:         notes,
	}
	if attributes != nil {
		item.Attributes = datatypes.NewJSONType(attributes)
	}

	if err := db.Create(item).Error; err != nil {
		return nil, err
	}

	// Update totals
	g.TotalItems++
	g.SubtotalAmount += item.TotalPrice
	g.recaculateTotals()
	db.Save(g)

	return item, nil
}

func (g *GroupOrder) recaculateTotals() {
	// Apply group discount
	discount := g.SubtotalAmount * g.GroupDiscountPercent / 100
	g.DiscountAmount = discount
	g.TotalAmount = g.SubtotalAmount - g.DiscountAmount + g.DeliveryFee
}

// Submit submits the group order to the business.
func (g *GroupOrder) Submit(db *gorm.DB) error {
	if g.Status != GroupOrderStatusDraft && g.Status != GroupOrderStatusOpen {
		return gorm.ErrInvalidData
	}

	if g.TotalParticipants < g.MinParticipants {
		return gorm.ErrInvalidData // Not enough participants
	}

	g.Status = GroupOrderStatusSubmitted
	now := time.Now().UTC()
	g.SubmittedAt = &now

	// Create individual orders for each participant
	// This would create separate Order records linked to this group order

	return db.Save(g).Error
}

// Confirm confirms the group order (by business).
func (g *GroupOrder) Confirm(db *gorm.DB) error {
	if g.Status != GroupOrderStatusSubmitted {
		return gorm.ErrInvalidData
	}

	g.Status = GroupOrderStatusConfirmed
	now := time.Now().UTC()
	g.ConfirmedAt = &now

	return db.Save(g).Error
}

// Cancel cancels the group order.
func (g *GroupOrder) Cancel(db *gorm.DB, reason string) error {
	if g.Status == GroupOrderStatusCompleted || g.Status == GroupOrderStatusCancelled {
		return gorm.ErrInvalidData
	}

	g.Status = GroupOrderStatusCancelled
	now := time.Now().UTC()
	g.CancelledAt = &now
	g.Metadata = datatypes.NewJSONType(map[string]any{
		"cancellation_reason": reason,
		"cancelled_at":        now,
	})

	return db.Save(g).Error
}

// Complete marks the group order as completed.
func (g *GroupOrder) Complete(db *gorm.DB) error {
	if g.Status != GroupOrderStatusReady && g.Status != GroupOrderStatusPreparing {
		return gorm.ErrInvalidData
	}

	g.Status = GroupOrderStatusCompleted
	now := time.Now().UTC()
	g.CompletedAt = &now

	return db.Save(g).Error
}

// GetGroupOrders returns group orders for a customer (as creator or participant).
func GetGroupOrders(db *gorm.DB, customerID uint, status *GroupOrderStatus, page, limit int) ([]GroupOrder, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	// Find group orders where customer is creator or participant
	subQuery := db.Select("group_order_id").Where("customer_id = ?", customerID).Table("group_order_participants")

	q := db.Where("id IN (?) OR creator_id = ?", subQuery, customerID).
		Preload("Creator").
		Preload("Business").
		Preload("Branch").
		Preload("Participants.Customer").
		Preload("Items.Product").
		Order("created_at DESC")

	if status != nil {
		q = q.Where("status = ?", *status)
	}

	var total int64
	q.Model(&GroupOrder{}).Count(&total)

	var orders []GroupOrder
	q.Limit(limit).Offset(offset).Find(&orders)

	return orders, total, nil
}

// GetGroupOrderDetail returns detailed group order info.
func GetGroupOrderDetail(db *gorm.DB, groupOrderID, customerID uint) (*GroupOrder, error) {
	var group GroupOrder
	err := db.Where("id = ?", groupOrderID).
		Preload("Creator").
		Preload("Business").
		Preload("Branch").
		Preload("Participants.Customer").
		Preload("Items.Product").
		Preload("Items.Variant").
		Preload("DeliveryAddress").
		First(&group).Error

	if err != nil {
		return nil, err
	}

	// Verify access
	if group.CreatorID != customerID {
		var participant GroupOrderParticipant
		err := db.Where("group_order_id = ? AND customer_id = ?", groupOrderID, customerID).First(&participant).Error
		if err != nil {
			return nil, gorm.ErrRecordNotFound
		}
	}

	return &group, nil
}

// InviteParticipant generates an invite link for a participant.
func (g *GroupOrder) InviteParticipant(db *gorm.DB, phone, name string, role GroupOrderParticipantRole) (string, error) {
	// Create invite token
	token := uuid.New().String()[:16]
	inviteURL := "https://app.caravan.tm/group-order/" + g.Code + "/join?token=" + token

	// Store invite
	invite := GroupOrderInvite{
		GroupOrderID: g.ID,
		Token:        token,
		Phone:        phone,
		Name:         name,
		Role:         role,
		ExpiresAt:    utils.PtrTime(time.Now().UTC().Add(7 * 24 * time.Hour)),
	}
	db.Create(&invite)

	return inviteURL, nil
}

// GroupOrderInvite represents an invitation to join a group order.
type GroupOrderInvite struct {
	gorm.Model

	GroupOrderID uint                      `json:"group_order_id" gorm:"index;not null"`
	Token        string                    `json:"token" gorm:"size:32;uniqueIndex;not null"`
	Phone        string                    `json:"phone" gorm:"size:32"`
	Name         string                    `json:"name" gorm:"size:120"`
	Role         GroupOrderParticipantRole `json:"role" gorm:"size:32;default:'PARTICIPANT'"`
	ExpiresAt    *time.Time                `json:"expires_at" gorm:"index"`
	UsedAt       *time.Time                `json:"used_at,omitempty"`
	UsedBy       *uint                     `json:"used_by,omitempty" gorm:"index"`
}

// AcceptInvite accepts a group order invitation.
func AcceptInvite(db *gorm.DB, token string, customerID uint) (*GroupOrderParticipant, error) {
	var invite GroupOrderInvite
	if err := db.Where("token = ? AND used_at IS NULL AND (expires_at IS NULL OR expires_at > ?)", token, time.Now().UTC()).First(&invite).Error; err != nil {
		return nil, err
	}

	// Add participant
	var group GroupOrder
	db.First(&group, invite.GroupOrderID)

	participant, err := group.AddParticipant(db, customerID, invite.Role)
	if err != nil {
		return nil, err
	}

	// Mark invite as used
	now := time.Now().UTC()
	invite.UsedAt = &now
	invite.UsedBy = &customerID
	db.Save(&invite)

	return participant, nil
}
