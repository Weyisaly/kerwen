package users

import (
	"caravan/shared/pkg/slug"

	"gorm.io/gorm"
)

// BusinessCategory represents a category/type of business (e.g. restaurant, shop, pharmacy).
type BusinessCategory struct {
	gorm.Model
	BusinessType uint   `json:"business_type_id" form:"business_type_id"`
	Name         string `json:"name" form:"name" gorm:"size:120;not null;uniqueIndex"`
	Slug         string `json:"slug" form:"slug" gorm:"size:120;uniqueIndex"`
	Icon         string `json:"icon" form:"icon" gorm:"size:255"`
	Image        string `json:"image,omitempty" form:"image" gorm:"size:500"`
	Description  string `json:"description" form:"description" gorm:"size:500"`
	IsActive     bool   `json:"is_active" form:"is_active" gorm:"default:true;index"`
	IsService    bool   `json:"is_service" form:"is_service" gorm:"default:false;index"`
	SortOrder    int    `json:"sort_order" form:"sort_order" gorm:"default:0;index"`
}

type BusinessType struct {
	gorm.Model
	Name        string `json:"name" form:"name" gorm:"size:120;not null;uniqueIndex"`
	Slug        string `json:"slug" form:"slug" gorm:"size:120;uniqueIndex"`
	Icon        string `json:"icon" form:"icon" gorm:"size:255"`
	Image       string `json:"image,omitempty" form:"image" gorm:"size:500"`
	Description string `json:"description" form:"description" gorm:"size:500"`
	IsActive    bool   `json:"is_active" form:"is_active" gorm:"default:true;index"`
	IsService   bool   `json:"is_service" form:"is_service" gorm:"default:false;index"`
	SortOrder   int    `json:"sort_order" form:"sort_order" gorm:"default:0;index"`
}

func (c *BusinessCategory) BeforeCreate(tx *gorm.DB) error {
	if c.Slug == "" {
		c.Slug = slug.Auto(c.Name)
	}
	return nil
}

func (c *BusinessCategory) BeforeUpdate(tx *gorm.DB) error {
	if c.Slug == "" && c.Name != "" {
		c.Slug = slug.Auto(c.Name)
	}
	return nil
}

func (c *BusinessType) BeforeCreate(tx *gorm.DB) error {
	if c.Slug == "" {
		c.Slug = slug.Auto(c.Name)
	}
	return nil
}

func (c *BusinessType) BeforeUpdate(tx *gorm.DB) error {
	if c.Slug == "" && c.Name != "" {
		c.Slug = slug.Auto(c.Name)
	}
	return nil
}
