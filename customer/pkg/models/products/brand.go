package products

import (
	"errors"
	"strings"

	"gorm.io/gorm"
)

// Brand represents a manufacturer or product brand (e.g. Apple, Samsung, Nike, Caravan).
// Can be created and managed via Admin/API or imported via Excel.
type Brand struct {
	gorm.Model
	Name        string `json:"name" form:"name" gorm:"size:120;not null;uniqueIndex"`
	Slug        string `json:"slug" form:"slug" gorm:"size:120;uniqueIndex;not null"`
	Logo        string `json:"logo,omitempty" form:"logo" gorm:"size:500"`
	Description string `json:"description,omitempty" form:"description" gorm:"size:500"`
	Website     string `json:"website,omitempty" form:"website" gorm:"size:255"`
	IsActive    bool   `json:"is_active" form:"is_active" gorm:"default:true;index"`
	SortOrder   int    `json:"sort_order" form:"sort_order" gorm:"default:0;index"`
}

func (b *Brand) BeforeCreate(tx *gorm.DB) error {
	if strings.TrimSpace(b.Slug) == "" {
		s, err := EnsureUniqueSlug(tx, "brands", b.Name)
		if err != nil {
			return err
		}
		b.Slug = s
	}
	return nil
}

// BeforeSave validates the brand before persisting.
func (b *Brand) BeforeSave(tx *gorm.DB) error {
	return b.Validate()
}

// Validate checks Brand invariants.
func (b *Brand) Validate() error {
	if strings.TrimSpace(b.Name) == "" {
		return errors.New("brand name is required")
	}
	return nil
}
