package orders

import (
	"caravan/shared/pkg/models/products"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// OrderItem represents an individual line-item/product in an Order.
type OrderItem struct {
	gorm.Model

	OrderID uint   `json:"order_id" form:"order_id" gorm:"index;not null"`
	Order   *Order `json:"order,omitempty" gorm:"foreignKey:OrderID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Product linkage
	ProductID *uint             `json:"product_id,omitempty" form:"product_id" gorm:"index"`
	Product   *products.Product `json:"product,omitempty" gorm:"foreignKey:ProductID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Variant linkage (optional: if specific size/color/portion was selected)
	VariantID *uint                    `json:"variant_id,omitempty" form:"variant_id" gorm:"index"`
	Variant   *products.ProductVariant `json:"variant,omitempty" gorm:"foreignKey:VariantID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Snapshotted fields (preserved even if original product is modified or deleted later)
	ProductName string `json:"product_name" form:"product_name" gorm:"size:255;not null"`
	ProductSKU  string `json:"product_sku,omitempty" form:"product_sku" gorm:"size:64"`
	VariantName string `json:"variant_name,omitempty" form:"variant_name" gorm:"size:255"`
	Unit        string `json:"unit,omitempty" form:"unit" gorm:"size:32;default:'pcs'"` // pcs, kg, portion

	// Pricing calculation
	UnitPrice         float64    `json:"unit_price" form:"unit_price" gorm:"type:decimal(14,2);not null;default:0.00"`
	Quantity          float64    `json:"quantity" form:"quantity" gorm:"type:decimal(10,3);not null;default:1.000"` // Supports decimal quantities e.g. 1.5 kg
	DiscountAmount    float64    `json:"discount_amount" form:"discount_amount" gorm:"type:decimal(14,2);default:0.00"`
	TotalPrice        float64    `json:"total_price" form:"total_price" gorm:"type:decimal(14,2);not null;default:0.00"`
	CurrencyCode      *string    `json:"currency_code,omitempty" form:"currency_code" gorm:"size:3;index"`
	ExchangeRate      *float64   `json:"exchange_rate,omitempty" form:"exchange_rate" gorm:"type:decimal(18,6)"`
	RateAsOf          *time.Time `json:"rate_as_of,omitempty" form:"rate_as_of"`
	OriginalUnitPrice *float64   `json:"original_unit_price,omitempty" form:"original_unit_price" gorm:"type:decimal(14,2)"`
	OriginalCurrency  *string    `json:"original_currency,omitempty" form:"original_currency" gorm:"size:3"`

	// Custom choices / Modifiers (e.g. {"extra_cheese": true, "spiciness": "Mild", "color": "Black"})
	SelectedOptions datatypes.JSONType[map[string]any] `json:"selected_options,omitempty" gorm:"type:jsonb"`

	// Customer specific instructions for this item (e.g. "Sogansyz bolsun", "Gyzgyn bolsun")
	Notes string `json:"notes,omitempty" form:"notes" gorm:"size:500"`

	FiredAt     *time.Time `json:"fired_at,omitempty"`
	PreparingAt *time.Time `json:"preparing_at,omitempty"`
	ReadyAt     *time.Time `json:"ready_at,omitempty"`
	ServedAt    *time.Time `json:"served_at,omitempty"`
	RecalledAt  *time.Time `json:"recalled_at,omitempty"`
	VoidedAt    *time.Time `json:"voided_at,omitempty"`
}

func (i *OrderItem) BeforeSave(tx *gorm.DB) error {
	// Automatically calculate TotalPrice if not explicitly set
	if i.TotalPrice == 0 && i.UnitPrice > 0 && i.Quantity > 0 {
		i.TotalPrice = (i.UnitPrice * i.Quantity) - i.DiscountAmount
	}
	return nil
}

// DisplayTotal returns the stored line total, falling back to UnitPrice * Quantity - DiscountAmount
// for legacy rows without calling live FX rates.
func (i *OrderItem) DisplayTotal() float64 {
	if i.TotalPrice != 0 {
		return i.TotalPrice
	}
	return (i.UnitPrice * i.Quantity) - i.DiscountAmount
}

// RefundAmount computes the refund amount for refundQty using the stored snapshotted UnitPrice
// (tolerating NULL FX snapshots on legacy rows).
func (i *OrderItem) RefundAmount(refundQty float64) float64 {
	if refundQty <= 0 || i.Quantity <= 0 {
		return 0
	}
	if refundQty >= i.Quantity {
		return i.DisplayTotal()
	}
	return i.UnitPrice * refundQty
}
