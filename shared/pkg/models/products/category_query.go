package products

import (
	"caravan/shared/pkg/cache"
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"
)

const categoryCacheTTL = 3 * time.Minute

// CategoryListOptions controls public category listing for a business.
type CategoryListOptions struct {
	BusinessID     uint
	IncludeParents bool
	IncludeCounts  bool
	Tree           bool
	Now            time.Time
}

// CategoryListItem represents an active category returned by ListCategoriesWithProducts.
type CategoryListItem struct {
	ProductCategory
	ProductCount int64              `json:"product_count,omitempty"`
	Children     []CategoryListItem `json:"children,omitempty"`
}

// SellableSQLPredicate returns the SQL WHERE condition for alias that matches Product.IsSellable(now, 1).
// Arguments required in order: now, now (for expiry_date > now).
func SellableSQLPredicate(alias string) string {
	return fmt.Sprintf(
		"%s.deleted_at IS NULL AND %s.status IN ('APPROVED', 'ACTIVE') AND %s.is_active = TRUE AND %s.is_available = TRUE AND %s.archived_at IS NULL AND (%s.expiry_date IS NULL OR %s.expiry_date > ?) AND (%s.allow_out_of_stock_purchase = TRUE OR %s.stock_quantity >= 1)",
		alias, alias, alias, alias, alias, alias, alias, alias, alias,
	)
}

func categoryCacheKey(businessID uint, tree, counts bool) string {
	return fmt.Sprintf("biz:%d:categories:%t:%t", businessID, tree, counts)
}

// InvalidateBusinessCategoriesCache removes all cached category listings for businessID.
func InvalidateBusinessCategoriesCache(ctx context.Context, businessID uint) {
	if businessID == 0 {
		return
	}
	cache.InvalidateKeys(ctx,
		categoryCacheKey(businessID, false, false),
		categoryCacheKey(businessID, false, true),
		categoryCacheKey(businessID, true, false),
		categoryCacheKey(businessID, true, true),
	)
}

// ListBusinessCategoriesCached uses Redis cache-aside (with circuit breaker fallback to DB).
func ListBusinessCategoriesCached(ctx context.Context, db *gorm.DB, opts CategoryListOptions) ([]CategoryListItem, error) {
	key := categoryCacheKey(opts.BusinessID, opts.Tree, opts.IncludeCounts)
	return cache.GetOrSetJSON[[]CategoryListItem](ctx, key, categoryCacheTTL, func() ([]CategoryListItem, error) {
		return ListCategoriesWithProducts(db, opts)
	})
}

// ListCategoriesWithProducts returns active categories containing at least one sellable product
// of opts.BusinessID (checking both primary category_id and product_additional_categories).
// When opts.IncludeParents is true, active ancestor categories are included via a cycle-safe recursive CTE.
func ListCategoriesWithProducts(db *gorm.DB, opts CategoryListOptions) ([]CategoryListItem, error) {
	if db == nil {
		return nil, errors.New("database handle is required")
	}
	if opts.BusinessID == 0 {
		return nil, errors.New("business_id is required")
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	pred := SellableSQLPredicate("p")

	type catRow struct {
		ProductCategory
		ProductCount int64 `gorm:"column:product_count"`
	}

	var rows []catRow
	if opts.IncludeParents {
		sqlQuery := fmt.Sprintf(`
			WITH RECURSIVE direct_counts AS (
				SELECT cat_id, COUNT(DISTINCT prod_id) AS product_count
				FROM (
					SELECT p.category_id AS cat_id, p.id AS prod_id
					FROM products p
					WHERE p.business_id = ? AND %s
					UNION
					SELECT pac.product_category_id AS cat_id, p.id AS prod_id
					FROM product_additional_categories pac
					JOIN products p ON p.id = pac.product_id
					WHERE p.business_id = ? AND %s
				) m
				GROUP BY cat_id
			),
			tree AS (
				SELECT c.id, c.parent_id, ARRAY[c.id] AS path, 0 AS depth
				FROM product_categories c
				JOIN direct_counts dc ON dc.cat_id = c.id
				WHERE c.deleted_at IS NULL AND c.is_active = TRUE
				UNION
				SELECT p.id, p.parent_id, t.path || p.id, t.depth + 1
				FROM product_categories p
				JOIN tree t ON p.id = t.parent_id
				WHERE p.deleted_at IS NULL AND p.is_active = TRUE
				  AND NOT (p.id = ANY(t.path)) AND t.depth < 32
			),
			distinct_cats AS (
				SELECT DISTINCT id FROM tree
			)
			SELECT c.*, COALESCE(dc.product_count, 0) AS product_count
			FROM product_categories c
			JOIN distinct_cats d ON d.id = c.id
			LEFT JOIN direct_counts dc ON dc.cat_id = c.id
			WHERE c.deleted_at IS NULL AND c.is_active = TRUE
			ORDER BY c.sort_order ASC, c.name ASC, c.id ASC
		`, pred, pred)
		if err := db.Raw(sqlQuery, opts.BusinessID, now, opts.BusinessID, now).Scan(&rows).Error; err != nil {
			return nil, err
		}
	} else {
		sqlQuery := fmt.Sprintf(`
			WITH direct_counts AS (
				SELECT cat_id, COUNT(DISTINCT prod_id) AS product_count
				FROM (
					SELECT p.category_id AS cat_id, p.id AS prod_id
					FROM products p
					WHERE p.business_id = ? AND %s
					UNION
					SELECT pac.product_category_id AS cat_id, p.id AS prod_id
					FROM product_additional_categories pac
					JOIN products p ON p.id = pac.product_id
					WHERE p.business_id = ? AND %s
				) m
				GROUP BY cat_id
			)
			SELECT c.*, dc.product_count
			FROM product_categories c
			JOIN direct_counts dc ON dc.cat_id = c.id
			WHERE c.deleted_at IS NULL AND c.is_active = TRUE
			ORDER BY c.sort_order ASC, c.name ASC, c.id ASC
		`, pred, pred)
		if err := db.Raw(sqlQuery, opts.BusinessID, now, opts.BusinessID, now).Scan(&rows).Error; err != nil {
			return nil, err
		}
	}

	items := make([]CategoryListItem, 0, len(rows))
	for _, r := range rows {
		item := CategoryListItem{ProductCategory: r.ProductCategory}
		if opts.IncludeCounts {
			item.ProductCount = r.ProductCount
		}
		items = append(items, item)
	}

	if opts.Tree {
		return BuildCategoryListTree(items), nil
	}
	return items, nil
}

// BuildCategoryListTree assembles flat CategoryListItems into a deterministically ordered tree.
func BuildCategoryListTree(items []CategoryListItem) []CategoryListItem {
	byID := make(map[uint]CategoryListItem, len(items))
	childrenMap := make(map[uint][]uint)
	var rootIDs []uint

	for _, it := range items {
		it.Children = nil
		byID[it.ID] = it
	}
	for _, it := range items {
		if it.ParentID != nil && *it.ParentID != 0 {
			if _, ok := byID[*it.ParentID]; ok {
				childrenMap[*it.ParentID] = append(childrenMap[*it.ParentID], it.ID)
				continue
			}
		}
		rootIDs = append(rootIDs, it.ID)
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

	var build func(id uint, visited map[uint]bool) CategoryListItem
	build = func(id uint, visited map[uint]bool) CategoryListItem {
		node := byID[id]
		if visited[id] {
			return node
		}
		visited[id] = true
		cids := childrenMap[id]
		sortIDs(cids)
		if len(cids) > 0 {
			node.Children = make([]CategoryListItem, 0, len(cids))
			for _, cid := range cids {
				node.Children = append(node.Children, build(cid, visited))
			}
		}
		return node
	}

	sortIDs(rootIDs)
	roots := make([]CategoryListItem, 0, len(rootIDs))
	visited := make(map[uint]bool, len(items))
	for _, rid := range rootIDs {
		roots = append(roots, build(rid, visited))
	}
	return roots
}
