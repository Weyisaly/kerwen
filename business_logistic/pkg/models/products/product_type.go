package products

import (
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ProductType represents a high-level product kind (e.g. Electronics, Food/Menu, Auto/Vehicles, Pharmacy, Groceries, Chemicals, Clothes).
// New product types can be created anytime via Admin/API without modifying source code.
type ProductType struct {
	gorm.Model
	Code        string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`
	Name        string `json:"name" form:"name" gorm:"size:120;not null;uniqueIndex"`
	Slug        string `json:"slug" form:"slug" gorm:"size:120;uniqueIndex;not null"`
	Icon        string `json:"icon" form:"icon" gorm:"size:255"`
	Image       string `json:"image,omitempty" form:"image" gorm:"size:500"`
	Description string `json:"description" form:"description" gorm:"size:500"`

	// Feature flags
	HasVariants  bool `json:"has_variants" form:"has_variants" gorm:"default:true"`    // e.g. sizes, colors, memory capacity
	HasInventory bool `json:"has_inventory" form:"has_inventory" gorm:"default:true"`  // track stock count
	IsPerishable bool `json:"is_perishable" form:"is_perishable" gorm:"default:false"` // foods, medicines
	IsDigital    bool `json:"is_digital" form:"is_digital" gorm:"default:false"`       // software, tickets
	IsService    bool `json:"is_service" form:"is_service" gorm:"default:false"`       // services, repair

	IsActive  bool `json:"is_active" form:"is_active" gorm:"default:true;index"`
	SortOrder int  `json:"sort_order" form:"sort_order" gorm:"default:0;index"`

	// Associated custom dynamic attribute definitions for this type
	Attributes []ProductAttribute `json:"attributes,omitempty" form:"-" gorm:"foreignKey:ProductTypeID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	// Associated product categories belonging to this type
	Categories []ProductCategory `json:"categories,omitempty" form:"-" gorm:"foreignKey:ProductTypeID"`
}

func (t *ProductType) BeforeCreate(tx *gorm.DB) error {
	if t.Code == "" {
		t.Code = uuid.NewString()
	}
	if strings.TrimSpace(t.Slug) == "" {
		s, err := EnsureUniqueSlug(tx, "product_types", t.Name)
		if err != nil {
			return err
		}
		t.Slug = s
	}
	return nil
}

// BeforeSave validates the product type before persisting.
func (t *ProductType) BeforeSave(tx *gorm.DB) error {
	return t.Validate()
}

// Validate checks ProductType invariants.
func (t *ProductType) Validate() error {
	if strings.TrimSpace(t.Name) == "" {
		return errors.New("product type name is required")
	}
	if t.IsDigital && t.IsService {
		return errors.New("product type cannot be both digital and service")
	}
	return nil
}

// ValidateProduct enforces ProductType feature flags on a Product.
func (t *ProductType) ValidateProduct(p *Product) error {
	if p == nil {
		return errors.New("product is required")
	}
	if t.IsPerishable && p.ExpiryDate == nil {
		return errors.New("expiry_date is required for perishable product types")
	}
	if !t.HasVariants && len(p.Variants) > 0 {
		return errors.New("variants are not allowed for this product type")
	}
	if t.IsDigital && p.RequiresPrescription {
		return errors.New("digital products cannot require a prescription")
	}
	return nil
}
