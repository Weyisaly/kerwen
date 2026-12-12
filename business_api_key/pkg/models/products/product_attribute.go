package products

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// AttributeFieldType defines the UI & validation input type.
type AttributeFieldType string

const (
	FieldTypeText        AttributeFieldType = "text"
	FieldTypeNumber      AttributeFieldType = "number"
	FieldTypeBoolean     AttributeFieldType = "boolean"
	FieldTypeSelect      AttributeFieldType = "select"
	FieldTypeMultiSelect AttributeFieldType = "multi_select"
	FieldTypeDate        AttributeFieldType = "date"
	FieldTypeColor       AttributeFieldType = "color"
)

var validFieldTypes = map[AttributeFieldType]bool{
	FieldTypeText:        true,
	FieldTypeNumber:      true,
	FieldTypeBoolean:     true,
	FieldTypeSelect:      true,
	FieldTypeMultiSelect: true,
	FieldTypeDate:        true,
	FieldTypeColor:       true,
}

var hexColorPattern = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)

// ProductAttribute defines a dynamic schema specification for a ProductType or Category.
// Allows adding custom fields like "RAM (GB)", "Engine Volume (L)", "Dosage (mg)", "Calories (kcal)" at runtime.
type ProductAttribute struct {
	gorm.Model
	ProductTypeID *uint        `json:"product_type_id,omitempty" form:"product_type_id" gorm:"index"`
	ProductType   *ProductType `json:"product_type,omitempty" gorm:"foreignKey:ProductTypeID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	CategoryID *uint            `json:"category_id,omitempty" form:"category_id" gorm:"index"`
	Category   *ProductCategory `json:"category,omitempty" gorm:"foreignKey:CategoryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`

	Code      string             `json:"code" form:"code" gorm:"size:64;not null;index"`       // e.g. "ram_gb", "mileage_km", "dosage_mg", "fuel_type"
	Name      string             `json:"name" form:"name" gorm:"size:120;not null"`            // e.g. "RAM", "Ýörişi", "Dozasy", "Ýangyç görnüşi"
	FieldType AttributeFieldType `json:"field_type" form:"field_type" gorm:"size:32;not null"` // text, number, boolean, select, etc.
	Unit      string             `json:"unit,omitempty" form:"unit" gorm:"size:32"`            // e.g. "GB", "km", "mg", "kcal", "litr", "aý"

	// Options for select / multi_select dropdowns (e.g. ["Awtomat", "Mehanika", "Wariator"])
	Options datatypes.JSONType[[]string] `json:"options,omitempty" form:"options" gorm:"type:jsonb"`

	IsRequired   bool `json:"is_required" form:"is_required" gorm:"default:false"`
	IsFilterable bool `json:"is_filterable" form:"is_filterable" gorm:"default:true;index"` // can be used to filter in search/catalog
	IsSearchable bool `json:"is_searchable" form:"is_searchable" gorm:"default:false"`
	SortOrder    int  `json:"sort_order" form:"sort_order" gorm:"default:0;index"`
}

// BeforeSave normalizes code/name and validates the attribute definition.
func (a *ProductAttribute) BeforeSave(tx *gorm.DB) error {
	a.Code = strings.ToLower(strings.TrimSpace(a.Code))
	a.Name = strings.TrimSpace(a.Name)
	return a.Validate()
}

// Validate checks that the attribute is bound to a ProductType or Category,
// has a valid code, name, field_type, and options for select types.
func (a *ProductAttribute) Validate() error {
	if (a.ProductTypeID == nil || *a.ProductTypeID == 0) && (a.CategoryID == nil || *a.CategoryID == 0) {
		return errors.New("product_type_id or category_id is required")
	}
	if strings.TrimSpace(a.Code) == "" {
		return errors.New("attribute code is required")
	}
	if strings.TrimSpace(a.Name) == "" {
		return errors.New("attribute name is required")
	}
	if !validFieldTypes[a.FieldType] {
		return fmt.Errorf("invalid field_type %q", a.FieldType)
	}
	if a.FieldType == FieldTypeSelect || a.FieldType == FieldTypeMultiSelect {
		if len(a.Options.Data()) == 0 {
			return fmt.Errorf("options are required for %s field_type", a.FieldType)
		}
	}
	return nil
}

// ValidateValue validates a single attribute value against this attribute definition.
func (a *ProductAttribute) ValidateValue(v any) error {
	if v == nil {
		if a.IsRequired {
			return fmt.Errorf("attribute %q is required", a.Code)
		}
		return nil
	}

	switch a.FieldType {
	case FieldTypeText:
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("attribute %q must be a string", a.Code)
		}
		if a.IsRequired && strings.TrimSpace(s) == "" {
			return fmt.Errorf("attribute %q is required", a.Code)
		}
	case FieldTypeNumber:
		var num float64
		switch n := v.(type) {
		case float64:
			num = n
		case float32:
			num = float64(n)
		case int:
			num = float64(n)
		case int64:
			num = float64(n)
		default:
			return fmt.Errorf("attribute %q must be a number", a.Code)
		}
		if math.IsNaN(num) || math.IsInf(num, 0) {
			return fmt.Errorf("attribute %q must be a finite number", a.Code)
		}
	case FieldTypeBoolean:
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("attribute %q must be a boolean", a.Code)
		}
	case FieldTypeSelect:
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("attribute %q must be a string", a.Code)
		}
		if !containsOption(a.Options.Data(), s) {
			return fmt.Errorf("attribute %q value %q is not in allowed options", a.Code, s)
		}
	case FieldTypeMultiSelect:
		var items []string
		switch raw := v.(type) {
		case []string:
			items = raw
		case []any:
			for _, elem := range raw {
				s, ok := elem.(string)
				if !ok {
					return fmt.Errorf("attribute %q items must be strings", a.Code)
				}
				items = append(items, s)
			}
		default:
			return fmt.Errorf("attribute %q must be a list of strings", a.Code)
		}
		if a.IsRequired && len(items) == 0 {
			return fmt.Errorf("attribute %q requires at least one selection", a.Code)
		}
		opts := a.Options.Data()
		for _, item := range items {
			if !containsOption(opts, item) {
				return fmt.Errorf("attribute %q value %q is not in allowed options", a.Code, item)
			}
		}
	case FieldTypeDate:
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("attribute %q must be a date string", a.Code)
		}
		if _, err := time.Parse(time.RFC3339, s); err != nil {
			if _, err2 := time.Parse("2006-01-02", s); err2 != nil {
				return fmt.Errorf("attribute %q must be YYYY-MM-DD or RFC3339 date", a.Code)
			}
		}
	case FieldTypeColor:
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("attribute %q must be a color string", a.Code)
		}
		if !hexColorPattern.MatchString(strings.TrimSpace(s)) && strings.TrimSpace(s) == "" {
			return fmt.Errorf("attribute %q must be a non-empty color", a.Code)
		}
		if strings.HasPrefix(strings.TrimSpace(s), "#") && !hexColorPattern.MatchString(strings.TrimSpace(s)) {
			return fmt.Errorf("attribute %q has invalid hex color %q", a.Code, s)
		}
	default:
		return fmt.Errorf("unsupported field_type %q", a.FieldType)
	}
	return nil
}

func containsOption(opts []string, target string) bool {
	for _, o := range opts {
		if o == target {
			return true
		}
	}
	return false
}

// ValidateAttributes validates a product or variant's attribute map against resolved definitions.
func ValidateAttributes(defs []ProductAttribute, values map[string]any) error {
	for _, def := range defs {
		val, exists := values[def.Code]
		if !exists {
			if def.IsRequired {
				return fmt.Errorf("attribute %q is required", def.Code)
			}
			continue
		}
		if err := def.ValidateValue(val); err != nil {
			return err
		}
	}
	return nil
}

// ResolveAttributes loads all attribute definitions applicable to typeID and categoryID
// (including category ancestors), deduplicating by Code with more specific category
// definitions overriding ancestor or product-type definitions.
func ResolveAttributes(tx *gorm.DB, typeID, categoryID uint) ([]ProductAttribute, error) {
	if tx == nil {
		return nil, errors.New("database handle is required")
	}

	var catChain []uint
	if categoryID != 0 {
		cat := ProductCategory{Model: gorm.Model{ID: categoryID}}
		ancestors, err := cat.AncestorIDs(tx)
		if err != nil {
			return nil, err
		}
		// Ancestors are root -> ... -> parent; append categoryID last (most specific).
		catChain = append(ancestors, categoryID)
	}

	var typeAttrs []ProductAttribute
	if typeID != 0 {
		if err := tx.Where("product_type_id = ? AND category_id IS NULL AND deleted_at IS NULL", typeID).
			Order("sort_order ASC, id ASC").Find(&typeAttrs).Error; err != nil {
			return nil, err
		}
	}

	var catAttrs []ProductAttribute
	if len(catChain) > 0 {
		if err := tx.Where("category_id IN ? AND deleted_at IS NULL", catChain).
			Order("sort_order ASC, id ASC").Find(&catAttrs).Error; err != nil {
			return nil, err
		}
	}

	byCode := make(map[string]ProductAttribute, len(typeAttrs)+len(catAttrs))
	order := make([]string, 0, len(typeAttrs)+len(catAttrs))
	put := func(a ProductAttribute) {
		if _, exists := byCode[a.Code]; !exists {
			order = append(order, a.Code)
		}
		byCode[a.Code] = a
	}

	for _, a := range typeAttrs {
		put(a)
	}
	// Apply category attributes from root down to leaf so leaf overrides ancestor/type.
	catByID := make(map[uint][]ProductAttribute)
	for _, a := range catAttrs {
		if a.CategoryID != nil {
			catByID[*a.CategoryID] = append(catByID[*a.CategoryID], a)
		}
	}
	for _, cid := range catChain {
		for _, a := range catByID[cid] {
			put(a)
		}
	}

	out := make([]ProductAttribute, 0, len(order))
	for _, code := range order {
		out = append(out, byCode[code])
	}
	return out, nil
}
