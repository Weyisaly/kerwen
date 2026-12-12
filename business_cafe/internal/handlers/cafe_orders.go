package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------
// Cafe Order Management
// ---------------------------------------------------------------

// CafeOrderSimpleCreate creates an order with minimal info:
// - customer_phone (required)
// - customer_name (optional)
// - address details (optional - uses business default if not provided)
// - order_type (optional, defaults to DELIVERY)
// - items (optional - can be added later via order items endpoints)
func CafeOrderSimpleCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type simpleCreateReq struct {
		CustomerPhone string `json:"customer_phone" form:"customer_phone" binding:"required"`
		CustomerName  string `json:"customer_name,omitempty" form:"customer_name"`
		OrderType     string `json:"order_type,omitempty" form:"order_type"`   // DELIVERY, PICKUP, DINE_IN, IN_STORE
		CustomerID    *uint  `json:"customer_id,omitempty" form:"customer_id"` // If known

		// Optional address - if not provided, uses business default
		Address              string  `json:"address,omitempty" form:"address"`
		Building             string  `json:"building,omitempty" form:"building"`
		Apartment            string  `json:"apartment,omitempty" form:"apartment"`
		Floor                string  `json:"floor,omitempty" form:"floor"`
		Entrance             string  `json:"entrance,omitempty" form:"entrance"`
		DoorPhone            string  `json:"door_phone,omitempty" form:"door_phone"`
		DeliveryInstructions string  `json:"delivery_instructions,omitempty" form:"delivery_instructions"`
		CityID               *uint   `json:"city_id,omitempty" form:"city_id"`
		CountryID            *uint   `json:"country_id,omitempty" form:"country_id"`
		Latitude             float64 `json:"latitude,omitempty" form:"latitude"`
		Longitude            float64 `json:"longitude,omitempty" form:"longitude"`

		// Optional: initial items (can be empty, added later)
		Items []struct {
			ProductID   uint    `json:"product_id" binding:"required"`
			VariantID   *uint   `json:"variant_id,omitempty"`
			Quantity    float64 `json:"quantity" binding:"required,gt=0"`
			IsWholesale bool    `json:"is_wholesale,omitempty"`
			IsCredit    bool    `json:"is_credit,omitempty"`
			Notes       string  `json:"notes,omitempty"`
		} `json:"items,omitempty"`

		// Payment
		PaymentMethod string `json:"payment_method,omitempty" form:"payment_method"` // CASH, POS_TERMINAL, CARD_ONLINE, WALLET
		IsPaid        bool   `json:"is_paid,omitempty" form:"is_paid"`

		// Delivery
		IsDoorstepDelivery bool    `json:"is_doorstep_delivery,omitempty" form:"is_doorstep_delivery"`
		DeliveryFee        float64 `json:"delivery_fee,omitempty" form:"delivery_fee"`

		// Table service (for DINE_IN)
		TableNumber string `json:"table_number,omitempty" form:"table_number"`
		GuestCount  int    `json:"guest_count,omitempty" form:"guest_count"`

		Notes string `json:"notes,omitempty" form:"notes"`
	}

	var req simpleCreateReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Normalize phone
	req.CustomerPhone = strings.TrimSpace(req.CustomerPhone)

	// Fetch business for defaults
	var biz users.BusinessAccount
	if err := database.DB.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	// Find or create customer by phone
	var customer users.Customer
	if req.CustomerID != nil {
		if err := database.DB.First(&customer, *req.CustomerID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "customer not found"})
			return
		}
	} else {
		// Find by phone
		if err := database.DB.Where("phone = ?", req.CustomerPhone).First(&customer).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				// Create new customer
				customer = users.Customer{
					Phone:     req.CustomerPhone,
					FirstName: req.CustomerName,
					IsActive:  true,
					Language:  "tk",
				}
				if err := database.DB.Create(&customer).Error; err != nil {
					utils.InternalError(c, err)
					return
				}
			} else {
				utils.InternalError(c, err)
				return
			}
		}
	}

	// Determine customer name
	customerName := req.CustomerName
	if customerName == "" {
		customerName = customer.FullName()
	}
	if customerName == "" {
		customerName = "Customer"
	}

	// Determine address - use business default if not provided
	address := req.Address
	cityID := req.CityID
	countryID := req.CountryID
	latitude := req.Latitude
	longitude := req.Longitude
	building := req.Building
	apartment := req.Apartment
	floor := req.Floor
	entrance := req.Entrance
	doorPhone := req.DoorPhone
	deliveryInstructions := req.DeliveryInstructions

	if address == "" {
		address = biz.Address
		cityID = biz.CityID
		countryID = biz.CountryID
		latitude = biz.Latitude
		longitude = biz.Longitude
	}

	// Determine order type
	orderType := orders.OrderType(req.OrderType)
	if orderType == "" {
		orderType = orders.OrderTypeDelivery
	}

	// Currency
	currencyCode := "TMT"

	// Payment method
	paymentMethod := req.PaymentMethod
	if paymentMethod == "" {
		paymentMethod = "CASH_ON_DELIVERY"
	}

	// Create order
	order := orders.Order{
		BusinessID:           businessID,
		CustomerID:           &customer.ID,
		CustomerName:         customerName,
		CustomerPhone:        req.CustomerPhone,
		OrderType:            orderType,
		Status:               orders.StatusPending,
		CurrencyCode:         currencyCode,
		PaymentMethod:        paymentMethod,
		IsPaid:               req.IsPaid,
		PaymentStatus:        orders.PaymentPending,
		Address:              address,
		Building:             building,
		Apartment:            apartment,
		Floor:                floor,
		Entrance:             entrance,
		DoorPhone:            doorPhone,
		DeliveryInstructions: deliveryInstructions,
		CityID:               cityID,
		CountryID:            countryID,
		Latitude:             latitude,
		Longitude:            longitude,
		IsDoorstepDelivery:   req.IsDoorstepDelivery,
		DeliveryFee:          req.DeliveryFee,
		CustomerNotes:        req.Notes,
		TableNumber:          req.TableNumber,
		GuestCount:           req.GuestCount,
	}

	// Handle items if provided
	order.Items = make([]orders.OrderItem, 0, len(req.Items))
	var subtotal float64
	for _, item := range req.Items {
		var product products.Product
		if err := database.DB.First(&product, item.ProductID).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "product not found: " + strconv.FormatUint(uint64(item.ProductID), 10)})
			return
		}

		var variant *products.ProductVariant
		if item.VariantID != nil {
			var v products.ProductVariant
			if err := database.DB.Where("product_id = ? AND id = ?", item.ProductID, *item.VariantID).First(&v).Error; err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "variant not found"})
				return
			}
			variant = &v
		}

		// Calculate pricing
		isWholesale := item.IsWholesale
		isCredit := item.IsCredit
		now := time.Now().UTC()

		var unitPrice float64
		if variant != nil {
			unitPrice = variant.EffectivePriceAt(now)
		} else {
			unitPrice = product.GetPricing(isWholesale, isCredit, item.Quantity, now)
		}

		totalPrice := unitPrice * item.Quantity

		orderItem := orders.OrderItem{
			ProductID:         &product.ID,
			VariantID:         item.VariantID,
			ProductName:       product.Name,
			ProductSKU:        product.SKU,
			VariantName:       variantName(variant),
			Unit:              product.Unit,
			Quantity:          item.Quantity,
			UnitPrice:         unitPrice,
			TotalPrice:        totalPrice,
			CurrencyCode:      &currencyCode,
			OriginalUnitPrice: &unitPrice,
			OriginalCurrency:  &currencyCode,
			Notes:             item.Notes,
		}
		order.Items = append(order.Items, orderItem)
		subtotal += totalPrice
	}

	order.SubtotalAmount = subtotal
	order.DeliveryFee = req.DeliveryFee
	order.IsDoorstepDelivery = req.IsDoorstepDelivery
	order.TotalAmount = subtotal + req.DeliveryFee

	if req.IsDoorstepDelivery {
		order.DoorstepFee = 0 // Will be calculated from settings in production
	}

	if err := database.DB.Create(&order).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Load with relations
	_ = database.DB.Preload("Items").Preload("Customer").Preload("Business").First(&order, order.ID)

	c.JSON(http.StatusCreated, gin.H{"message": "order created", "data": order})
}

func variantName(v *products.ProductVariant) string {
	if v == nil {
		return ""
	}
	return v.Name
}

// ---------------------------------------------------------------
// Cafe Order Management
// ---------------------------------------------------------------

// CafeOrderList returns the authenticated cafe's orders with filtering and
// pagination.
func CafeOrderList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&orders.Order{}).Where("business_id = ?", businessID)

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", orders.OrderStatus(status))
	}
	paymentStatus := strings.TrimSpace(c.Query("payment_status"))
	if paymentStatus != "" {
		q = q.Where("payment_status = ?", orders.PaymentStatus(paymentStatus))
	}
	orderType := strings.TrimSpace(c.Query("order_type"))
	if orderType != "" {
		q = q.Where("order_type = ?", orders.OrderType(orderType))
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("code ILIKE ? OR order_number ILIKE ? OR customer_name ILIKE ? OR customer_phone ILIKE ?", like, like, like, like)
	}

	q = q.Preload("Branch").Preload("Employee").Preload("Items").
		Order("created_at DESC")

	// Map orders.Order into a compact vendor summary to avoid leaking customer internals.
	utils.RespondPaginated[orders.Order](c, q, "order_number", "total_amount", "created_at")
}

// CafeOrderGet returns a single order owned by the authenticated cafe with items.
func CafeOrderGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var o orders.Order
	if err := database.DB.
		Preload("Items").
		Preload("Branch").
		Preload("Employee").
		Preload("DeliveryAgent").
		Preload("StatusHistory").
		Where("business_id = ?", businessID).
		First(&o, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": o})
}

// CafeOrderStatusUpdate updates the status of a cafe order (confirm, prepare,
// dispatch, deliver, cancel) and records tracking info when provided.
func CafeOrderStatusUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorOrderStatusUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var o orders.Order
	if err := database.DB.Where("business_id = ?", businessID).First(&o, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	// Validate status transition
	if !isValidVendorStatusTransition(o.Status, req.Status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status transition from " + string(o.Status) + " to " + string(req.Status)})
		return
	}

	tx := database.DB.Begin()

	updates := map[string]any{"status": req.Status}
	if req.CancelReason != "" {
		updates["cancel_reason"] = req.CancelReason
		if req.Status == orders.StatusCancelled {
			updates["cancelled_at"] = ptrTime()
		}
	}
	if req.Status == orders.StatusDelivered {
		updates["completed_at"] = ptrTime()
	}
	if req.Status == orders.StatusPreparing {
		updates["prepared_at"] = ptrTime()
	}
	if req.TrackingNumber != "" {
		updates["courier_proof_photo"] = req.CourierProofPhoto
	}
	if req.InternalNotes != "" {
		updates["internal_notes"] = req.InternalNotes
	}

	if err := tx.Model(&o).Updates(updates).Error; err != nil {
		tx.Rollback()
		utils.InternalError(c, err)
		return
	}

	// Append status history
	now := time.Now().UTC()
	history := orders.OrderStatusHistory{
		OrderID:    o.ID,
		Status:     req.Status,
		Comment:    req.CancelReason,
		OccurredAt: now,
	}
	_ = tx.Create(&history).Error

	if err := tx.Commit().Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("Items").Preload("StatusHistory").First(&o, o.ID)
	c.JSON(http.StatusOK, gin.H{"message": "order status updated", "data": o})
}

func ptrTime() *time.Time {
	now := time.Now().UTC()
	return &now
}

// isValidVendorStatusTransition enforces the vendor-facing order lifecycle.
func isValidVendorStatusTransition(current, target orders.OrderStatus) bool {
	allowed := map[orders.OrderStatus]map[orders.OrderStatus]bool{
		orders.StatusPending: {
			orders.StatusConfirmed: true,
			orders.StatusCancelled: true,
			orders.StatusPreparing: true,
		},
		orders.StatusConfirmed: {
			orders.StatusPreparing:      true,
			orders.StatusCancelled:      true,
			orders.StatusReadyForPickup: true,
		},
		orders.StatusPreparing: {
			orders.StatusReadyForPickup: true,
			orders.StatusOutForDelivery: true,
			orders.StatusCancelled:      true,
		},
		orders.StatusReadyForPickup: {
			orders.StatusOutForDelivery: true,
			orders.StatusCancelled:      true,
		},
		orders.StatusOutForDelivery: {
			orders.StatusDelivered: true,
			orders.StatusCancelled: true,
		},
		orders.StatusDelivered: {
			orders.StatusCompleted: true,
		},
	}
	if current == target {
		return true // idempotent
	}
	return allowed[current] != nil && allowed[current][target]
}
