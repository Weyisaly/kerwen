package orders

import (
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/users"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Cart represents a customer's shopping cart.
// One cart per customer (enforced by unique index on CustomerID).
type Cart struct {
	gorm.Model

	CustomerID uint            `json:"customer_id" form:"customer_id" gorm:"uniqueIndex;not null"`
	Customer   *users.Customer `json:"customer,omitempty" gorm:"foreignKey:CustomerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	PromoCode     *string                            `json:"promo_code,omitempty" form:"promo_code" gorm:"size:32"`
	PromoDiscount float64                            `json:"promo_discount,omitempty" form:"promo_discount" gorm:"type:decimal(14,2);default:0"`
	Metadata      datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"` // For extensibility

	Items []CartItem `json:"items,omitempty" gorm:"foreignKey:CartID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

func (c *Cart) BeforeCreate(tx *gorm.DB) error {
	return nil
}

// CartItem represents a single product line in a customer's cart.
type CartItem struct {
	gorm.Model

	CartID uint  `json:"cart_id" form:"cart_id" gorm:"index;not null"`
	Cart   *Cart `json:"cart,omitempty" gorm:"foreignKey:CartID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	ProductID uint              `json:"product_id" form:"product_id" gorm:"index;not null"`
	Product   *products.Product `json:"product,omitempty" gorm:"foreignKey:ProductID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	VariantID *uint                    `json:"variant_id,omitempty" form:"variant_id" gorm:"index"`
	Variant   *products.ProductVariant `json:"variant,omitempty" gorm:"foreignKey:VariantID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	Quantity    float64 `json:"quantity" form:"quantity" gorm:"type:decimal(12,2);default:1"`
	IsWholesale bool    `json:"is_wholesale" form:"is_wholesale" gorm:"default:false"`
	IsCredit    bool    `json:"is_credit" form:"is_credit" gorm:"default:false"`

	// Price snapshot at time of adding to cart (for display consistency)
	UnitPriceSnapshot    float64 `json:"unit_price_snapshot,omitempty" gorm:"type:decimal(14,2)"`
	CurrencyCodeSnapshot string  `json:"currency_code_snapshot,omitempty" gorm:"size:3"`

	Notes    string                             `json:"notes,omitempty" form:"notes" gorm:"size:500"` // Special instructions
	Metadata datatypes.JSONType[map[string]any] `json:"metadata,omitempty" gorm:"type:jsonb"`         // For extensibility (e.g., customizations)
}

// CartWithItems is a convenience type for API responses with preloaded items.
type CartWithItems struct {
	Cart
	Items []CartItemWithProduct `json:"items"`
}

// CartItemWithProduct includes product details for API responses.
type CartItemWithProduct struct {
	CartItem
	Product        *products.Product        `json:"product,omitempty"`
	Variant        *products.ProductVariant `json:"variant,omitempty"`
	Business       *users.BusinessAccount   `json:"business,omitempty"`
	EffectivePrice float64                  `json:"effective_price"` // Current price (may differ from snapshot)
	PriceChanged   bool                     `json:"price_changed"`   // Whether current price differs from snapshot
	IsSellable     bool                     `json:"is_sellable"`     // Whether item can be purchased now
	StockAvailable float64                  `json:"stock_available"` // Available stock quantity
}

// GetOrCreateCart retrieves the customer's cart or creates a new one.
func GetOrCreateCart(db *gorm.DB, customerID uint) (*Cart, error) {
	var cart Cart
	err := db.Where("customer_id = ?", customerID).First(&cart).Error
	if err == nil {
		return &cart, nil
	}
	if err != gorm.ErrRecordNotFound {
		return nil, err
	}
	cart = Cart{CustomerID: customerID}
	if err := db.Create(&cart).Error; err != nil {
		return nil, err
	}
	return &cart, nil
}

// GetCartWithItems retrieves cart with all items and product details.
func GetCartWithItems(db *gorm.DB, customerID uint, now time.Time) (*CartWithItems, error) {
	cart, err := GetOrCreateCart(db, customerID)
	if err != nil {
		return nil, err
	}

	var items []CartItem
	if err := db.Where("cart_id = ?", cart.ID).
		Preload("Product.Business").
		Preload("Product.Category").
		Preload("Product.Brand").
		Preload("Variant").
		Find(&items).Error; err != nil {
		return nil, err
	}

	enrichedItems := make([]CartItemWithProduct, 0, len(items))
	for _, item := range items {
		enriched := enrichCartItem(db, item, now)
		enrichedItems = append(enrichedItems, enriched)
	}

	return &CartWithItems{
		Cart:  *cart,
		Items: enrichedItems,
	}, nil
}

// enrichCartItem adds computed fields to cart item for API response.
func enrichCartItem(db *gorm.DB, item CartItem, now time.Time) CartItemWithProduct {
	result := CartItemWithProduct{CartItem: item}

	if item.Product != nil {
		result.Product = item.Product
		result.Business = item.Product.Business

		// Calculate effective price
		result.EffectivePrice = item.Product.GetPricing(item.IsWholesale, item.IsCredit, item.Quantity, now)

		// Check if price changed from snapshot
		if item.UnitPriceSnapshot > 0 && item.CurrencyCodeSnapshot != "" {
			result.PriceChanged = result.EffectivePrice != item.UnitPriceSnapshot
		}

		// Check sellable status
		result.IsSellable = item.Product.IsSellable(now, item.Quantity)

		// Get available stock
		if stock, err := item.Product.TotalStock(db); err == nil {
			result.StockAvailable = stock
		}
	}

	if item.Variant != nil && item.Product != nil {
		result.Variant = item.Variant
		if item.Variant.IsActive && !item.Variant.DeletedAt.Valid {
			result.EffectivePrice = item.Variant.EffectivePriceAt(now)
			result.IsSellable = item.Variant.IsSellable(now, item.Quantity)
			result.StockAvailable = item.Variant.StockQuantity
		}
	}

	return result
}

// AddItemToCart adds a product to the cart or updates quantity if exists.
func AddItemToCart(db *gorm.DB, customerID uint, req AddToCartRequest, now time.Time) (*CartWithItems, error) {
	cart, err := GetOrCreateCart(db, customerID)
	if err != nil {
		return nil, err
	}

	// Validate product exists and is sellable
	var product products.Product
	if err := db.Preload("Business").Preload("Category").Preload("Brand").First(&product, req.ProductID).Error; err != nil {
		return nil, err
	}

	if !product.IsSellable(now, req.Quantity) {
		return nil, ErrProductNotSellable
	}

	if req.VariantID != nil && *req.VariantID != 0 {
		var v products.ProductVariant
		if err := db.Where("id = ? AND product_id = ?", *req.VariantID, product.ID).First(&v).Error; err != nil {
			return nil, err
		}
		if !v.IsSellable(now, req.Quantity) {
			return nil, ErrProductNotSellable
		}
	}

	// Check if item already exists in cart
	var existingItem CartItem
	query := db.Where("cart_id = ? AND product_id = ?", cart.ID, req.ProductID)
	if req.VariantID != nil && *req.VariantID != 0 {
		query = query.Where("variant_id = ?", *req.VariantID)
	} else {
		query = query.Where("(variant_id IS NULL OR variant_id = 0)")
	}

	err = query.First(&existingItem).Error
	if err == nil {
		// Update quantity
		newQty := existingItem.Quantity + req.Quantity
		existingItem.Quantity = newQty
		existingItem.IsWholesale = req.IsWholesale
		existingItem.IsCredit = req.IsCredit
		if req.Notes != "" {
			existingItem.Notes = req.Notes
		}
		// Update price snapshot to current
		price := product.GetPricing(req.IsWholesale, req.IsCredit, newQty, now)
		existingItem.UnitPriceSnapshot = price
		existingItem.CurrencyCodeSnapshot = product.CurrencyCode
		if err := db.Save(&existingItem).Error; err != nil {
			return nil, err
		}
	} else if err == gorm.ErrRecordNotFound {
		// Create new item
		price := product.GetPricing(req.IsWholesale, req.IsCredit, req.Quantity, now)
		newItem := CartItem{
			CartID:               cart.ID,
			ProductID:            req.ProductID,
			VariantID:            req.VariantID,
			Quantity:             req.Quantity,
			IsWholesale:          req.IsWholesale,
			IsCredit:             req.IsCredit,
			UnitPriceSnapshot:    price,
			CurrencyCodeSnapshot: product.CurrencyCode,
			Notes:                req.Notes,
		}
		if err := db.Create(&newItem).Error; err != nil {
			return nil, err
		}
	} else {
		return nil, err
	}

	return GetCartWithItems(db, customerID, now)
}

// AddToCartRequest represents the request to add an item to cart.
type AddToCartRequest struct {
	ProductID   uint    `json:"product_id" form:"product_id" binding:"required"`
	VariantID   *uint   `json:"variant_id,omitempty" form:"variant_id"`
	Quantity    float64 `json:"quantity" form:"quantity" binding:"required,gt=0"`
	IsWholesale bool    `json:"is_wholesale" form:"is_wholesale"`
	IsCredit    bool    `json:"is_credit" form:"is_credit"`
	Notes       string  `json:"notes,omitempty" form:"notes"`
}

// UpdateCartItemRequest represents the request to update a cart item.
type UpdateCartItemRequest struct {
	Quantity    *float64 `json:"quantity,omitempty" form:"quantity"`
	IsWholesale *bool    `json:"is_wholesale,omitempty" form:"is_wholesale"`
	IsCredit    *bool    `json:"is_credit,omitempty" form:"is_credit"`
	Notes       *string  `json:"notes,omitempty" form:"notes"`
}

// UpdateCartItem updates a cart item's quantity or options.
func UpdateCartItem(db *gorm.DB, customerID uint, itemID uint, req UpdateCartItemRequest, now time.Time) (*CartWithItems, error) {
	cart, err := GetOrCreateCart(db, customerID)
	if err != nil {
		return nil, err
	}

	var item CartItem
	if err := db.Where("id = ? AND cart_id = ?", itemID, cart.ID).First(&item).Error; err != nil {
		return nil, err
	}

	if req.Quantity != nil {
		if *req.Quantity <= 0 {
			// Delete item if quantity <= 0
			if err := db.Delete(&item).Error; err != nil {
				return nil, err
			}
			return GetCartWithItems(db, customerID, now)
		}
		item.Quantity = *req.Quantity
	}
	if req.IsWholesale != nil {
		item.IsWholesale = *req.IsWholesale
	}
	if req.IsCredit != nil {
		item.IsCredit = *req.IsCredit
	}
	if req.Notes != nil {
		item.Notes = *req.Notes
	}

	// Update price snapshot
	var product products.Product
	if err := db.First(&product, item.ProductID).Error; err == nil {
		price := product.GetPricing(item.IsWholesale, item.IsCredit, item.Quantity, now)
		item.UnitPriceSnapshot = price
		item.CurrencyCodeSnapshot = product.CurrencyCode
	}

	if err := db.Save(&item).Error; err != nil {
		return nil, err
	}

	return GetCartWithItems(db, customerID, now)
}

// RemoveCartItem removes an item from the cart.
func RemoveCartItem(db *gorm.DB, customerID uint, itemID uint) (*CartWithItems, error) {
	cart, err := GetOrCreateCart(db, customerID)
	if err != nil {
		return nil, err
	}

	if err := db.Where("id = ? AND cart_id = ?", itemID, cart.ID).Delete(&CartItem{}).Error; err != nil {
		return nil, err
	}

	return GetCartWithItems(db, customerID, time.Now().UTC())
}

// ClearCart removes all items from the cart.
func ClearCart(db *gorm.DB, customerID uint) (*CartWithItems, error) {
	cart, err := GetOrCreateCart(db, customerID)
	if err != nil {
		return nil, err
	}

	if err := db.Where("cart_id = ?", cart.ID).Delete(&CartItem{}).Error; err != nil {
		return nil, err
	}

	return GetCartWithItems(db, customerID, time.Now().UTC())
}

// ApplyPromoToCart applies a promo code to the cart.
func ApplyPromoToCart(db *gorm.DB, customerID uint, promoCode string, now time.Time) (*CartWithItems, error) {
	cart, err := GetOrCreateCart(db, customerID)
	if err != nil {
		return nil, err
	}

	cart.PromoCode = &promoCode
	// TODO: Validate promo code and calculate discount
	// For now, just store the code
	if err := db.Save(cart).Error; err != nil {
		return nil, err
	}

	return GetCartWithItems(db, customerID, now)
}

// RemovePromoFromCart removes the promo code from the cart.
func RemovePromoFromCart(db *gorm.DB, customerID uint) (*CartWithItems, error) {
	cart, err := GetOrCreateCart(db, customerID)
	if err != nil {
		return nil, err
	}

	cart.PromoCode = nil
	cart.PromoDiscount = 0
	if err := db.Save(cart).Error; err != nil {
		return nil, err
	}

	return GetCartWithItems(db, customerID, time.Now().UTC())
}

// ValidateCart validates all items in cart for checkout.
// Returns validation result with any issues.
func ValidateCart(db *gorm.DB, customerID uint, now time.Time) (*CartValidationResult, error) {
	cartWithItems, err := GetCartWithItems(db, customerID, now)
	if err != nil {
		return nil, err
	}

	result := &CartValidationResult{
		Valid:       true,
		ItemResults: make([]CartItemValidation, 0, len(cartWithItems.Items)),
		Warnings:    []string{},
		Errors:      []string{},
		BusinessIDs: []uint{},
	}

	businessSet := make(map[uint]bool)

	for _, item := range cartWithItems.Items {
		validation := CartItemValidation{
			CartItemID: item.ID,
			ProductID:  item.ProductID,
			VariantID:  item.VariantID,
			Valid:      true,
		}

		if item.Product == nil {
			validation.Valid = false
			validation.Error = "Product not found"
			result.Valid = false
			result.Errors = append(result.Errors, "Product not found in cart")
		} else {
			if !item.IsSellable {
				validation.Valid = false
				validation.Error = "Product is not available for purchase"
				result.Valid = false
			}
			if item.Quantity > item.StockAvailable && item.Product != nil && !item.Product.AllowOutOfStockPurchase {
				validation.Valid = false
				validation.Error = "Insufficient stock"
				result.Valid = false
			}
			if item.PriceChanged {
				result.Warnings = append(result.Warnings, "Price changed for "+item.Product.Name)
			}
			businessSet[item.Product.BusinessID] = true
		}

		result.ItemResults = append(result.ItemResults, validation)
	}

	for bid := range businessSet {
		result.BusinessIDs = append(result.BusinessIDs, bid)
	}

	return result, nil
}

// CartValidationResult represents the result of cart validation.
type CartValidationResult struct {
	Valid       bool                 `json:"valid"`
	ItemResults []CartItemValidation `json:"item_results"`
	Warnings    []string             `json:"warnings"`
	Errors      []string             `json:"errors"`
	BusinessIDs []uint               `json:"business_ids"`
}

// CartItemValidation represents validation result for a single cart item.
type CartItemValidation struct {
	CartItemID uint   `json:"cart_item_id"`
	ProductID  uint   `json:"product_id"`
	VariantID  *uint  `json:"variant_id,omitempty"`
	Valid      bool   `json:"valid"`
	Error      string `json:"error,omitempty"`
}

// CartToCheckoutItems converts cart items to checkout quote items.
func CartToCheckoutItems(cart *CartWithItems, now time.Time) []ResolvedCheckoutItem {
	items := make([]ResolvedCheckoutItem, 0, len(cart.Items))
	for _, item := range cart.Items {
		if item.Product == nil {
			continue
		}

		businessCurrency := "TMT"
		if item.Product.Business != nil && item.Product.Business.Country != nil {
			businessCurrency = item.Product.Business.Country.CurrencyCode
		}

		resolved := ResolvedCheckoutItem{
			BusinessID:       item.Product.BusinessID,
			BusinessCurrency: businessCurrency,
			Product:          *item.Product,
			Quantity:         item.Quantity,
			IsWholesale:      item.IsWholesale,
			IsCredit:         item.IsCredit,
		}
		if item.Variant != nil {
			resolved.Variant = item.Variant
		}
		items = append(items, resolved)
	}
	return items
}

// CartFromCheckoutQuote creates cart items from a checkout quote (for reorder).
func CartFromCheckoutQuote(db *gorm.DB, customerID uint, quote *CheckoutQuote, now time.Time) (*CartWithItems, error) {
	cart, err := GetOrCreateCart(db, customerID)
	if err != nil {
		return nil, err
	}

	// Clear existing cart
	if err := db.Where("cart_id = ?", cart.ID).Delete(&CartItem{}).Error; err != nil {
		return nil, err
	}

	for _, bizQuote := range quote.Orders {
		for _, quotedItem := range bizQuote.Items {
			// Find product by ID
			var product products.Product
			if err := db.First(&product, quotedItem.ProductID).Error; err != nil {
				continue // Skip if product not found
			}

			if quotedItem.VariantID != nil {
				var v products.ProductVariant
				if err := db.Where("id = ? AND product_id = ?", *quotedItem.VariantID, product.ID).First(&v).Error; err != nil {
					continue // Skip if variant not found
				}
			}

			cartItem := CartItem{
				CartID:               cart.ID,
				ProductID:            product.ID,
				VariantID:            quotedItem.VariantID,
				Quantity:             quotedItem.Quantity,
				IsWholesale:          false, // Default, could be derived from quote
				IsCredit:             false,
				UnitPriceSnapshot:    quotedItem.UnitPrice,
				CurrencyCodeSnapshot: quotedItem.CurrencyCode,
			}
			if err := db.Create(&cartItem).Error; err != nil {
				return nil, err
			}
		}
	}

	return GetCartWithItems(db, customerID, now)
}
