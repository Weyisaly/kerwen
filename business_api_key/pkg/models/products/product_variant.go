package products

import (
	"errors"
	"math"
	"strings"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ProductVariant represents a specific SKU variation of a Product
// (e.g. "iPhone 15 - Black / 256GB", "Pizza - Large / Extra Cheese", "T-Shirt - XL / White").
type ProductVariant struct {
	gorm.Model

	ProductID uint     `json:"product_id" form:"product_id" gorm:"index;not null"`
	Product   *Product `json:"product,omitempty" gorm:"foreignKey:ProductID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	SKU     string `json:"sku,omitempty" form:"sku" gorm:"size:64;index"`
	Barcode string `json:"barcode,omitempty" form:"barcode" gorm:"size:64;index"`
	Name    string `json:"name" form:"name" gorm:"size:255;not null"` // e.g. "XL / Black", "Large Portion (400g)", "128GB"

	Price         float64  `json:"price" form:"price" gorm:"type:decimal(14,2);not null;default:0.00"`
	DiscountPrice *float64 `json:"discount_price,omitempty" form:"discount_price" gorm:"type:decimal(14,2)"`
	StockQuantity float64  `json:"stock_quantity" form:"stock_quantity" gorm:"type:decimal(12,2);default:0"`

	WeightKg float64 `json:"weight_kg,omitempty" form:"weight_kg" gorm:"type:decimal(10,3);default:0.000"`
	Image    string  `json:"image,omitempty" form:"image" gorm:"size:500"`

	// Variant specific key-values (e.g. {"color": "Black", "storage": "256GB", "size": "XL", "portion": "Large"})
	Attributes datatypes.JSONType[map[string]any] `json:"attributes,omitempty" gorm:"type:jsonb"`

	IsActive  bool `json:"is_active" form:"is_active" gorm:"default:true;index"`
	SortOrder int  `json:"sort_order" form:"sort_order" gorm:"default:0;index"`
}

// BeforeSave validates variant invariants before persisting.
func (v *ProductVariant) BeforeSave(tx *gorm.DB) error {
	return v.Validate()
}

// Validate checks variant name, pricing, stock, and weight invariants.
func (v *ProductVariant) Validate() error {
	if strings.TrimSpace(v.Name) == "" {
		return errors.New("variant name is required")
	}
	if math.IsNaN(v.Price) || math.IsInf(v.Price, 0) || v.Price < 0 {
		return errors.New("variant price must be a non-negative finite number")
	}
	if v.DiscountPrice != nil {
		if math.IsNaN(*v.DiscountPrice) || math.IsInf(*v.DiscountPrice, 0) || *v.DiscountPrice < 0 {
			return errors.New("variant discount_price must be a non-negative finite number")
		}
		if *v.DiscountPrice >= v.Price {
			return errors.New("variant discount_price must be strictly less than price")
		}
	}
	if math.IsNaN(v.StockQuantity) || math.IsInf(v.StockQuantity, 0) || v.StockQuantity < 0 {
		return errors.New("variant stock_quantity must be non-negative")
	}
	if math.IsNaN(v.WeightKg) || math.IsInf(v.WeightKg, 0) || v.WeightKg < 0 {
		return errors.New("variant weight_kg must be non-negative")
	}
	return nil
}

// EffectivePriceAt returns the variant selling price at now.
// If the parent Product is loaded, its discount window is respected.
func (v *ProductVariant) EffectivePriceAt(now time.Time) float64 {
	if v.DiscountPrice != nil && *v.DiscountPrice > 0 && *v.DiscountPrice < v.Price {
		if v.Product != nil {
			if v.Product.DiscountStartsAt != nil && now.Before(*v.Product.DiscountStartsAt) {
				return v.Price
			}
			if v.Product.DiscountEndsAt != nil && now.After(*v.Product.DiscountEndsAt) {
				return v.Price
			}
		}
		return *v.DiscountPrice
	}
	return v.Price
}

// EffectivePrice returns the current selling price of the variant.
func (v *ProductVariant) EffectivePrice() float64 {
	return v.EffectivePriceAt(time.Now().UTC())
}

// IsSellable reports whether the variant is active, not deleted, and has sufficient stock.
func (v *ProductVariant) IsSellable(now time.Time, qty float64) bool {
	if !v.IsActive || v.DeletedAt.Valid {
		return false
	}
	allowOOS := false
	if v.Product != nil {
		if !v.Product.IsApproved() || !v.Product.IsAvailable || v.Product.IsExpired(now) {
			return false
		}
		allowOOS = v.Product.AllowOutOfStockPurchase
	}
	if allowOOS {
		return true
	}
	if qty <= 0 {
		return v.StockQuantity > 0
	}
	return v.StockQuantity >= qty
}
