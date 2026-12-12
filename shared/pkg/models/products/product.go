package products

import (
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ProductStatus represents the moderation and lifecycle state of a product.
type ProductStatus string

const (
	ProductStatusPendingApproval ProductStatus = "PENDING_APPROVAL" // Added by merchant, awaiting admin confirmation
	ProductStatusApproved        ProductStatus = "APPROVED"         // Confirmed by admin and available for sale
	ProductStatusActive          ProductStatus = "ACTIVE"           // Active / Live
	ProductStatusRejected        ProductStatus = "REJECTED"         // Rejected by admin
	ProductStatusDraft           ProductStatus = "DRAFT"            // Draft by merchant
	ProductStatusArchived        ProductStatus = "ARCHIVED"         // Archived / hidden

)

type Product struct {
	gorm.Model

	Code    string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`
	SKU     string `json:"sku,omitempty" form:"sku" gorm:"size:64;index"`
	Barcode string `json:"barcode,omitempty" form:"barcode" gorm:"size:64;index"`

	Name             string `json:"name" form:"name" gorm:"size:255;not null;index"`
	Slug             string `json:"slug" form:"slug" gorm:"size:255;uniqueIndex;not null"`
	ShortDescription string `json:"short_description,omitempty" form:"short_description" gorm:"size:500"`
	Description      string `json:"description,omitempty" form:"description" gorm:"type:text"`
	BrandID          *uint  `json:"brand_id,omitempty" form:"brand_id" gorm:"index"`
	Brand            *Brand `json:"brand,omitempty" gorm:"foreignKey:BrandID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`
	ModelName        string `json:"model_name,omitempty" form:"model_name" gorm:"size:120;index"`
	Unit             string `json:"unit" form:"unit" gorm:"size:32;default:'pcs'"` // pcs, kg, litre, portion, box, mg

	// Vendor / Business linkage
	BusinessID uint                   `json:"business_id" form:"business_id" gorm:"index;not null"`
	Business   *users.BusinessAccount `json:"business,omitempty" gorm:"foreignKey:BusinessID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Type & Category linkage
	ProductTypeID uint             `json:"product_type_id" form:"product_type_id" gorm:"index;not null"`
	ProductType   *ProductType     `json:"product_type,omitempty" gorm:"foreignKey:ProductTypeID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`
	CategoryID    uint             `json:"category_id" form:"category_id" gorm:"index;not null"`
	Category      *ProductCategory `json:"category,omitempty" gorm:"foreignKey:CategoryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`

	// Secondary / Additional categories
	AdditionalCategories []ProductCategory `json:"additional_categories,omitempty" gorm:"many2many:product_additional_categories;"`

	// Multi-Pricing: Retail vs Wholesale, Cash vs Credit
	DiscountPrice        *float64 `json:"discount_price,omitempty" form:"discount_price" gorm:"type:decimal(14,2)"`
	VatPercent           float64  `json:"vat_percent" form:"vat_percent" gorm:"type:decimal(5,2);default:0.00"`
	CostPrice            *float64 `json:"cost_price,omitempty" form:"cost_price" gorm:"type:decimal(14,2)"`
	BasePrice            float64  `json:"base_price" form:"base_price" gorm:"type:decimal(14,2);not null;default:0.00"`                // Ownuk Nagt Baha (Retail Cash)
	CreditPrice          *float64 `json:"credit_price,omitempty" form:"credit_price" gorm:"type:decimal(14,2)"`                        // Ownuk Kredite Baha (Retail Credit)
	WholesalePrice       *float64 `json:"wholesale_price,omitempty" form:"wholesale_price" gorm:"type:decimal(14,2)"`                  // Lomaý Nagt Baha (Wholesale Cash)
	WholesaleCreditPrice *float64 `json:"wholesale_credit_price,omitempty" form:"wholesale_credit_price" gorm:"type:decimal(14,2)"`    // Lomaý Kredite Baha (Wholesale Credit)
	MinWholesaleQuantity float64  `json:"min_wholesale_quantity" form:"min_wholesale_quantity" gorm:"type:decimal(12,2);default:1.00"` // Lomaý baha üçin iň pes mukdar
	IsB2B                bool     `json:"is_b2b" form:"is_b2b" gorm:"default:false;index"`                                             // Lomaý B2B söwdasynda elýeterli

	CurrencyCode string             `json:"currency_code" form:"currency_code" gorm:"size:3;default:'TMT';index"`
	Currency     *location.Currency `json:"currency,omitempty" form:"-" gorm:"foreignKey:CurrencyCode;references:Code"`

	// Inventory & Stock
	StockQuantity           float64       `json:"stock_quantity" form:"stock_quantity" gorm:"type:decimal(12,2);default:0"`
	MinStockAlert           float64       `json:"min_stock_alert" form:"min_stock_alert" gorm:"type:decimal(12,2);default:0"`
	AllowOutOfStockPurchase bool          `json:"allow_out_of_stock_purchase" form:"allow_out_of_stock_purchase" gorm:"default:false"`
	IsAvailable             bool          `json:"is_available" form:"is_available" gorm:"default:true;index"`
	IsActive                bool          `json:"is_active" form:"is_active" gorm:"default:true;index"`
	Status                  ProductStatus `json:"status" form:"status" gorm:"size:32;default:'PENDING_APPROVAL';index;not null"`
	IsFeatured              bool          `json:"is_featured" form:"is_featured" gorm:"default:false;index"`
	DiscountStartsAt        *time.Time    `json:"discount_starts_at,omitempty" form:"discount_starts_at"`
	DiscountEndsAt          *time.Time    `json:"discount_ends_at,omitempty" form:"discount_ends_at"`
	ArchivedAt              *time.Time    `json:"archived_at,omitempty"`

	// Media & Gallery
	MainImage string                       `json:"main_image,omitempty" form:"main_image" gorm:"size:500"`
	Images    datatypes.JSONType[[]string] `json:"images,omitempty" gorm:"type:jsonb"`
	VideoURL  string                       `json:"video_url,omitempty" form:"video_url" gorm:"size:500"`

	PreparationTimeMin   int        `json:"preparation_time_min,omitempty" form:"preparation_time_min" gorm:"default:0"` // Restaurant cooking time
	RequiresPrescription bool       `json:"requires_prescription" form:"requires_prescription" gorm:"default:false"`     // Pharmacy drugs
	ExpiryDate           *time.Time `json:"expiry_date,omitempty" form:"expiry_date" gorm:"index"`                       // Food / Medicine
	ManufactureYear      *int       `json:"manufacture_year,omitempty" form:"manufacture_year" gorm:"index"`             // Auto / Vehicles / Electronics

	Attributes datatypes.JSONType[map[string]any] `json:"attributes,omitempty" gorm:"type:jsonb"`

	Variants []ProductVariant `json:"variants,omitempty" gorm:"foreignKey:ProductID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	Rating      float64 `json:"rating" form:"rating" gorm:"type:decimal(3,2);default:0.00"`
	ReviewCount int     `json:"review_count" form:"review_count" gorm:"default:0"`
	ViewCount   int64   `json:"view_count" form:"view_count" gorm:"default:0"`
	SaleCount   int64   `json:"sale_count" form:"sale_count" gorm:"default:0"`
}

func (p *Product) BeforeCreate(tx *gorm.DB) error {
	if p.Code == "" {
		p.Code = uuid.New().String()
	}
	if p.Status == "" {
		p.Status = ProductStatusPendingApproval
	}
	if strings.TrimSpace(p.CurrencyCode) == "" {
		p.CurrencyCode = "TMT"
	} else {
		p.CurrencyCode = strings.ToUpper(strings.TrimSpace(p.CurrencyCode))
	}
	if p.MinWholesaleQuantity == 0 {
		p.MinWholesaleQuantity = 1
	}
	if strings.TrimSpace(p.Slug) == "" {
		s, err := EnsureUniqueSlug(tx, "products", p.Name)
		if err != nil {
			return err
		}
		p.Slug = s
	}
	return nil
}

// BeforeSave validates product invariants before persisting.
func (p *Product) BeforeSave(tx *gorm.DB) error {
	p.CurrencyCode = strings.ToUpper(strings.TrimSpace(p.CurrencyCode))
	if p.CurrencyCode == "" {
		p.CurrencyCode = "TMT"
	}
	return p.Validate()
}

// AfterSave invalidates the business's cached public category listing.
func (p *Product) AfterSave(tx *gorm.DB) error {
	InvalidateBusinessCategoriesCache(context.Background(), p.BusinessID)
	return nil
}

// AfterDelete invalidates the business's cached public category listing.
func (p *Product) AfterDelete(tx *gorm.DB) error {
	InvalidateBusinessCategoriesCache(context.Background(), p.BusinessID)
	return nil
}

// Validate checks pricing, discount window, VAT, stock, and perishable invariants.
func (p *Product) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return errors.New("product name is required")
	}
	if math.IsNaN(p.BasePrice) || math.IsInf(p.BasePrice, 0) || p.BasePrice < 0 {
		return errors.New("base_price must be a non-negative finite number")
	}
	for name, ptr := range map[string]*float64{
		"discount_price":         p.DiscountPrice,
		"cost_price":             p.CostPrice,
		"credit_price":           p.CreditPrice,
		"wholesale_price":        p.WholesalePrice,
		"wholesale_credit_price": p.WholesaleCreditPrice,
	} {
		if ptr != nil && (math.IsNaN(*ptr) || math.IsInf(*ptr, 0) || *ptr < 0) {
			return fmt.Errorf("%s must be a non-negative finite number", name)
		}
	}
	if p.DiscountPrice != nil && *p.DiscountPrice >= p.BasePrice {
		return errors.New("discount_price must be strictly less than base_price")
	}
	if p.DiscountStartsAt != nil && p.DiscountEndsAt != nil && !p.DiscountEndsAt.After(*p.DiscountStartsAt) {
		return errors.New("discount_ends_at must be after discount_starts_at")
	}
	if math.IsNaN(p.MinWholesaleQuantity) || math.IsInf(p.MinWholesaleQuantity, 0) || p.MinWholesaleQuantity < 1 {
		return errors.New("min_wholesale_quantity must be at least 1")
	}
	if math.IsNaN(p.VatPercent) || math.IsInf(p.VatPercent, 0) || p.VatPercent < 0 || p.VatPercent > 100 {
		return errors.New("vat_percent must be between 0 and 100")
	}
	if math.IsNaN(p.StockQuantity) || math.IsInf(p.StockQuantity, 0) || p.StockQuantity < 0 {
		return errors.New("stock_quantity must be non-negative")
	}
	if math.IsNaN(p.MinStockAlert) || math.IsInf(p.MinStockAlert, 0) || p.MinStockAlert < 0 {
		return errors.New("min_stock_alert must be non-negative")
	}
	if p.ProductType != nil {
		if err := p.ProductType.ValidateProduct(p); err != nil {
			return err
		}
	}
	return nil
}

// ValidateCategoryMatchesType verifies that the product's Category (if linked to a ProductType)
// matches p.ProductTypeID.
func (p *Product) ValidateCategoryMatchesType(tx *gorm.DB) error {
	if tx == nil || p.CategoryID == 0 || p.ProductTypeID == 0 {
		return nil
	}
	var cat ProductCategory
	if err := tx.Select("id", "product_type_id").First(&cat, p.CategoryID).Error; err != nil {
		return err
	}
	if cat.ProductTypeID != nil && *cat.ProductTypeID != p.ProductTypeID {
		return fmt.Errorf("category %d belongs to product_type %d, not %d", p.CategoryID, *cat.ProductTypeID, p.ProductTypeID)
	}
	return nil
}

// IsApproved checks if the product is approved, active, unarchived, and not soft-deleted.
func (p *Product) IsApproved() bool {
	return (p.Status == ProductStatusApproved || p.Status == ProductStatusActive) &&
		p.IsActive &&
		p.ArchivedAt == nil &&
		!p.DeletedAt.Valid
}

// IsPendingApproval checks if product is awaiting admin confirmation.
func (p *Product) IsPendingApproval() bool {
	return p.Status == ProductStatusPendingApproval
}

// IsExpired reports whether the product has passed its ExpiryDate at now.
func (p *Product) IsExpired(now time.Time) bool {
	return p.ExpiryDate != nil && !now.Before(*p.ExpiryDate)
}

// IsSellable reports whether the product can be purchased at now for quantity qty.
func (p *Product) IsSellable(now time.Time, qty float64) bool {
	if !p.IsApproved() || !p.IsAvailable || p.IsExpired(now) {
		return false
	}
	if p.AllowOutOfStockPurchase {
		return true
	}
	if qty <= 0 {
		return p.StockQuantity > 0
	}
	return p.StockQuantity >= qty
}

// IsLowStock reports whether stock is at or below MinStockAlert.
func (p *Product) IsLowStock() bool {
	return p.MinStockAlert > 0 && p.StockQuantity <= p.MinStockAlert
}

// TotalStock returns the sum of variant stocks if active variants exist, otherwise p.StockQuantity.
func (p *Product) TotalStock(tx *gorm.DB) (float64, error) {
	if len(p.Variants) > 0 {
		var total float64
		for _, v := range p.Variants {
			if v.IsActive && !v.DeletedAt.Valid {
				total += v.StockQuantity
			}
		}
		return total, nil
	}
	if tx == nil {
		return p.StockQuantity, nil
	}
	var count int64
	if err := tx.Model(&ProductVariant{}).Where("product_id = ? AND is_active = ? AND deleted_at IS NULL", p.ID, true).Count(&count).Error; err != nil {
		return 0, err
	}
	if count == 0 {
		return p.StockQuantity, nil
	}
	var total float64
	if err := tx.Model(&ProductVariant{}).
		Where("product_id = ? AND is_active = ? AND deleted_at IS NULL", p.ID, true).
		Select("COALESCE(SUM(stock_quantity), 0)").Scan(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

// Archive marks the product as archived and inactive.
func (p *Product) Archive(tx *gorm.DB) error {
	now := time.Now().UTC()
	p.Status = ProductStatusArchived
	p.IsActive = false
	p.ArchivedAt = &now
	if tx == nil {
		return nil
	}
	if err := tx.Model(p).Updates(map[string]any{
		"status":      ProductStatusArchived,
		"is_active":   false,
		"archived_at": now,
	}).Error; err != nil {
		return err
	}
	InvalidateBusinessCategoriesCache(context.Background(), p.BusinessID)
	return nil
}

// Unarchive restores an archived product to DRAFT status and clears ArchivedAt.
func (p *Product) Unarchive(tx *gorm.DB) error {
	p.Status = ProductStatusDraft
	p.IsActive = true
	p.ArchivedAt = nil
	if tx == nil {
		return nil
	}
	if err := tx.Model(p).Updates(map[string]any{
		"status":      ProductStatusDraft,
		"is_active":   true,
		"archived_at": nil,
	}).Error; err != nil {
		return err
	}
	InvalidateBusinessCategoriesCache(context.Background(), p.BusinessID)
	return nil
}

// IsDiscountActive reports whether DiscountPrice is valid and active at now.
func (p *Product) IsDiscountActive(now time.Time) bool {
	if p.DiscountPrice == nil || *p.DiscountPrice <= 0 || *p.DiscountPrice >= p.BasePrice {
		return false
	}
	if p.DiscountStartsAt != nil && now.Before(*p.DiscountStartsAt) {
		return false
	}
	if p.DiscountEndsAt != nil && now.After(*p.DiscountEndsAt) {
		return false
	}
	return true
}

// EffectivePriceAt returns the active retail cash price at now.
func (p *Product) EffectivePriceAt(now time.Time) float64 {
	if p.IsDiscountActive(now) {
		return *p.DiscountPrice
	}
	return p.BasePrice
}

// EffectivePrice returns the current retail cash selling price at time.Now().UTC().
func (p *Product) EffectivePrice() float64 {
	return p.EffectivePriceAt(time.Now().UTC())
}

// GetPricing returns the product price in Product.CurrencyCode according to sale mode,
// quantity, B2B eligibility, and discount window.
//
// Fallback chain:
//   - Wholesale (requires isWholesale && IsB2B && qty >= MinWholesaleQuantity):
//   - Credit: WholesaleCreditPrice -> WholesalePrice -> CreditPrice -> EffectivePriceAt(now)
//   - Cash:   WholesalePrice -> EffectivePriceAt(now)
//   - Retail:
//   - Credit: CreditPrice -> EffectivePriceAt(now)
//   - Cash:   EffectivePriceAt(now)
func (p *Product) GetPricing(isWholesale bool, isCredit bool, qty float64, now time.Time) float64 {
	minQty := p.MinWholesaleQuantity
	if minQty < 1 {
		minQty = 1
	}
	if isWholesale && p.IsB2B && qty >= minQty {
		if isCredit {
			if p.WholesaleCreditPrice != nil && *p.WholesaleCreditPrice > 0 {
				return *p.WholesaleCreditPrice
			}
			if p.WholesalePrice != nil && *p.WholesalePrice > 0 {
				return *p.WholesalePrice
			}
			if p.CreditPrice != nil && *p.CreditPrice > 0 {
				return *p.CreditPrice
			}
			return p.EffectivePriceAt(now)
		}
		if p.WholesalePrice != nil && *p.WholesalePrice > 0 {
			return *p.WholesalePrice
		}
		return p.EffectivePriceAt(now)
	}

	if isCredit {
		if p.CreditPrice != nil && *p.CreditPrice > 0 {
			return *p.CreditPrice
		}
	}
	return p.EffectivePriceAt(now)
}
