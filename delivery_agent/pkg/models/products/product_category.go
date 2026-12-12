package products

import (
	"errors"
	"sort"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ProductCategory represents a hierarchical category tree (e.g. Electronics -> Smartfonlar -> Apple).
// Can be added/edited via Admin/API at runtime without any code change.
type ProductCategory struct {
	gorm.Model
	Code        string `json:"code" form:"code" gorm:"size:36;uniqueIndex;not null"`
	Name        string `json:"name" form:"name" gorm:"size:120;not null;index"`
	Slug        string `json:"slug" form:"slug" gorm:"size:120;uniqueIndex;not null"`
	Icon        string `json:"icon" form:"icon" gorm:"size:255"`
	Image       string `json:"image" form:"image" gorm:"size:500"`
	Description string `json:"description" form:"description" gorm:"size:500"`

	// Hierarchical self-reference (Parent/Child categories)
	ParentID *uint             `json:"parent_id,omitempty" form:"parent_id" gorm:"index"`
	Parent   *ProductCategory  `json:"parent,omitempty" form:"-" gorm:"foreignKey:ParentID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	Children []ProductCategory `json:"children,omitempty" form:"-" gorm:"foreignKey:ParentID"`

	// Optional binding to a specific ProductType (e.g. Smartfonlar belongs to Electronics type)
	ProductTypeID *uint        `json:"product_type_id,omitempty" form:"product_type_id" gorm:"index"`
	ProductType   *ProductType `json:"product_type,omitempty" form:"-" gorm:"foreignKey:ProductTypeID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	IsActive  bool `json:"is_active" form:"is_active" gorm:"default:true;index"`
	SortOrder int  `json:"sort_order" form:"sort_order" gorm:"default:0;index"`

	// Products count
	Products []Product `json:"products,omitempty" form:"-" gorm:"foreignKey:CategoryID"`
}

func (c *ProductCategory) BeforeCreate(tx *gorm.DB) error {
	if c.Code == "" {
		c.Code = uuid.NewString()
	}
	if strings.TrimSpace(c.Slug) == "" {
		s, err := EnsureUniqueSlug(tx, "product_categories", c.Name)
		if err != nil {
			return err
		}
		c.Slug = s
	}
	return nil
}

// BeforeSave validates the category and checks for self-parenting / cycles.
func (c *ProductCategory) BeforeSave(tx *gorm.DB) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if tx != nil && c.ID != 0 && c.ParentID != nil {
		return c.ValidateNoCycle(tx)
	}
	return nil
}

// Validate checks basic category invariants.
func (c *ProductCategory) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return errors.New("category name is required")
	}
	if c.ID != 0 && c.ParentID != nil && *c.ParentID == c.ID {
		return errors.New("category cannot be its own parent")
	}
	return nil
}

// ValidateNoCycle ensures setting ParentID on c does not create a cycle in the category tree.
func (c *ProductCategory) ValidateNoCycle(tx *gorm.DB) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if tx == nil || c.ID == 0 || c.ParentID == nil || *c.ParentID == 0 {
		return nil
	}
	parent := ProductCategory{Model: gorm.Model{ID: *c.ParentID}}
	ancestors, err := parent.AncestorIDs(tx)
	if err != nil {
		return err
	}
	for _, aid := range ancestors {
		if aid == c.ID {
			return errors.New("category parent assignment would create a cycle")
		}
	}
	return nil
}

// AncestorIDs returns the ordered slice of ancestor IDs from root down to immediate parent
// using a cycle-safe recursive CTE.
func (c *ProductCategory) AncestorIDs(tx *gorm.DB) ([]uint, error) {
	if tx == nil || c.ID == 0 {
		return nil, nil
	}
	var ids []uint
	err := tx.Raw(`
		WITH RECURSIVE anc AS (
			SELECT id, parent_id, 0 AS depth, ARRAY[id] AS path
			FROM product_categories
			WHERE id = ? AND deleted_at IS NULL
			UNION ALL
			SELECT p.id, p.parent_id, anc.depth + 1, anc.path || p.id
			FROM product_categories p
			JOIN anc ON p.id = anc.parent_id
			WHERE p.deleted_at IS NULL AND NOT (p.id = ANY(anc.path)) AND anc.depth < 32
		)
		SELECT id FROM anc WHERE depth > 0 ORDER BY depth DESC
	`, c.ID).Scan(&ids).Error
	return ids, err
}

// DescendantIDs returns all descendant category IDs below c using a cycle-safe recursive CTE.
func (c *ProductCategory) DescendantIDs(tx *gorm.DB) ([]uint, error) {
	if tx == nil || c.ID == 0 {
		return nil, nil
	}
	var ids []uint
	err := tx.Raw(`
		WITH RECURSIVE desc_tree AS (
			SELECT id, parent_id, 0 AS depth, ARRAY[id] AS path
			FROM product_categories
			WHERE id = ? AND deleted_at IS NULL
			UNION ALL
			SELECT ch.id, ch.parent_id, desc_tree.depth + 1, desc_tree.path || ch.id
			FROM product_categories ch
			JOIN desc_tree ON ch.parent_id = desc_tree.id
			WHERE ch.deleted_at IS NULL AND NOT (ch.id = ANY(desc_tree.path)) AND desc_tree.depth < 32
		)
		SELECT id FROM desc_tree WHERE depth > 0 ORDER BY depth ASC, id ASC
	`, c.ID).Scan(&ids).Error
	return ids, err
}

// BuildCategoryTree assembles a flat slice of ProductCategory into a deterministically
// sorted nested tree (by sort_order ASC, name ASC, id ASC).
func BuildCategoryTree(cats []ProductCategory) []ProductCategory {
	byID := make(map[uint]ProductCategory, len(cats))
	childrenMap := make(map[uint][]uint)
	var rootIDs []uint

	for _, c := range cats {
		c.Children = nil
		byID[c.ID] = c
	}
	for _, c := range cats {
		if c.ParentID != nil && *c.ParentID != 0 {
			if _, ok := byID[*c.ParentID]; ok {
				childrenMap[*c.ParentID] = append(childrenMap[*c.ParentID], c.ID)
				continue
			}
		}
		rootIDs = append(rootIDs, c.ID)
	}

	sortIDs := func(ids []uint) {
		sort.Slice(ids, func(i, j int) bool {
			a, b := byID[ids[i]], byID[ids[j]]
			if a.SortOrder != b.SortOrder {
				return a.SortOrder < b.SortOrder
			}
			if a.Name != b.Name {
				return a.Name < b.Name
			}
			return a.ID < b.ID
		})
	}

	var build func(id uint, visited map[uint]bool) ProductCategory
	build = func(id uint, visited map[uint]bool) ProductCategory {
		node := byID[id]
		if visited[id] {
			return node
		}
		visited[id] = true
		cids := childrenMap[id]
		sortIDs(cids)
		if len(cids) > 0 {
			node.Children = make([]ProductCategory, 0, len(cids))
			for _, cid := range cids {
				node.Children = append(node.Children, build(cid, visited))
			}
		}
		return node
	}

	sortIDs(rootIDs)
	roots := make([]ProductCategory, 0, len(rootIDs))
	visited := make(map[uint]bool, len(cats))
	for _, rid := range rootIDs {
		roots = append(roots, build(rid, visited))
	}
	return roots
}
