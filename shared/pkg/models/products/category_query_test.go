package products

import (
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestBuildCategoryListTreeDeterministic(t *testing.T) {
	p1 := uint(1)
	items := []CategoryListItem{
		{ProductCategory: ProductCategory{Model: gorm.Model{ID: 3}, Name: "Zebra", ParentID: &p1, SortOrder: 1}, ProductCount: 2},
		{ProductCategory: ProductCategory{Model: gorm.Model{ID: 2}, Name: "Alpha", ParentID: &p1, SortOrder: 1}, ProductCount: 4},
		{ProductCategory: ProductCategory{Model: gorm.Model{ID: 1}, Name: "Root", SortOrder: 0}},
	}
	tree := BuildCategoryListTree(items)
	if len(tree) != 1 || len(tree[0].Children) != 2 {
		t.Fatalf("unexpected tree: %+v", tree)
	}
	if tree[0].Children[0].Name != "Alpha" || tree[0].Children[1].Name != "Zebra" {
		t.Fatalf("expected Alpha before Zebra, got %q, %q", tree[0].Children[0].Name, tree[0].Children[1].Name)
	}
}

func TestCategoryCacheInvalidationPaths(t *testing.T) {
	ctx := context.Background()
	p := Product{Model: gorm.Model{ID: 10}, BusinessID: 77, Name: "Item"}

	// Exercise all 5 invalidation paths cleanly when Redis is down / disabled.
	InvalidateBusinessCategoriesCache(ctx, p.BusinessID)
	if err := p.AfterSave(nil); err != nil {
		t.Fatalf("AfterSave: %v", err)
	}
	if err := p.AfterDelete(nil); err != nil {
		t.Fatalf("AfterDelete: %v", err)
	}
	if err := p.Archive(nil); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if err := p.Unarchive(nil); err != nil {
		t.Fatalf("Unarchive: %v", err)
	}
}

func extractPostgresDBName(dsn string) string {
	trimmed := strings.TrimSpace(dsn)
	if strings.HasPrefix(trimmed, "postgres://") || strings.HasPrefix(trimmed, "postgresql://") {
		if u, err := url.Parse(trimmed); err == nil {
			return strings.TrimPrefix(u.Path, "/")
		}
	}
	for _, part := range strings.Fields(trimmed) {
		if strings.HasPrefix(part, "dbname=") {
			return strings.TrimPrefix(part, "dbname=")
		}
	}
	return ""
}

func openTestPostgres(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		if strings.EqualFold(os.Getenv("CI"), "true") {
			t.Fatalf("CI=true and TEST_POSTGRES_DSN is empty: real PostgreSQL integration tests cannot be skipped in CI")
		}
		t.Log("LOUD SKIP: TEST_POSTGRES_DSN is not set; skipping real PostgreSQL integration test")
		t.Skip("TEST_POSTGRES_DSN not set")
	}
	dbName := extractPostgresDBName(dsn)
	if !strings.HasSuffix(dbName, "_test") {
		t.Fatalf("REFUSING TO RUN: target database %q does not end in '_test'", dbName)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("failed to connect to test postgres: %v", err)
	}
	// Run tests in an isolated temporary schema so existing data is untouched.
	schema := fmt.Sprintf("test_cat_%d", time.Now().UnixNano())
	if err := db.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE").Error
	})
	if err := db.Exec("SET search_path TO " + schema).Error; err != nil {
		t.Fatalf("set search_path: %v", err)
	}
	if err := db.AutoMigrate(
		&location.Currency{},
		&location.Country{},
		&location.State{},
		&location.City{},
		&location.District{},
		&location.Location{},
		&users.BusinessCategory{},
		&users.BusinessType{},
		&users.BusinessAccount{},
		&Brand{},
		&ProductType{},
		&ProductCategory{},
		&Product{},
		&ProductVariant{},
	); err != nil {
		t.Fatalf("automigrate test schema: %v", err)
	}
	return db
}

func TestPostgresCategoryListingAndSellableParity(t *testing.T) {
	db := openTestPostgres(t)
	now := time.Now().UTC()
	future := now.Add(24 * time.Hour)
	past := now.Add(-24 * time.Hour)

	curr := location.Currency{Code: "TMT", Name: "Manat", DecimalPlaces: 2, IsActive: true}
	if err := db.Create(&curr).Error; err != nil {
		t.Fatalf("create currency: %v", err)
	}
	biz := users.BusinessAccount{Login: "biz1", Status: users.BusinessStatusActive}
	if err := db.Create(&biz).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}
	pt := ProductType{Name: "General"}
	if err := db.Create(&pt).Error; err != nil {
		t.Fatalf("create product type: %v", err)
	}

	root := ProductCategory{Name: "RootCat", SortOrder: 1, IsActive: true}
	if err := db.Create(&root).Error; err != nil {
		t.Fatalf("create root cat: %v", err)
	}
	child := ProductCategory{Name: "ChildCat", ParentID: &root.ID, SortOrder: 1, IsActive: true}
	if err := db.Create(&child).Error; err != nil {
		t.Fatalf("create child cat: %v", err)
	}
	extraCat := ProductCategory{Name: "ExtraCat", SortOrder: 2, IsActive: true}
	if err := db.Create(&extraCat).Error; err != nil {
		t.Fatalf("create extra cat: %v", err)
	}
	emptyCat := ProductCategory{Name: "EmptyCat", SortOrder: 3, IsActive: true}
	if err := db.Create(&emptyCat).Error; err != nil {
		t.Fatalf("create empty cat: %v", err)
	}

	// Build matrix of products covering every status/flag/expiry/archived/stock/deleted combination.
	cases := []struct {
		name string
		prod Product
	}{
		{"sellable approved", Product{Name: "P1", BusinessID: biz.ID, ProductTypeID: pt.ID, CategoryID: child.ID, BasePrice: 10, MinWholesaleQuantity: 1, Status: ProductStatusApproved, IsActive: true, IsAvailable: true, StockQuantity: 5, ExpiryDate: &future}},
		{"sellable active OOS allowed", Product{Name: "P2", BusinessID: biz.ID, ProductTypeID: pt.ID, CategoryID: child.ID, BasePrice: 10, MinWholesaleQuantity: 1, Status: ProductStatusActive, IsActive: true, IsAvailable: true, StockQuantity: 0, AllowOutOfStockPurchase: true}},
		{"draft", Product{Name: "P3", BusinessID: biz.ID, ProductTypeID: pt.ID, CategoryID: emptyCat.ID, BasePrice: 10, MinWholesaleQuantity: 1, Status: ProductStatusDraft, IsActive: true, IsAvailable: true, StockQuantity: 5}},
		{"inactive", Product{Name: "P4", BusinessID: biz.ID, ProductTypeID: pt.ID, CategoryID: emptyCat.ID, BasePrice: 10, MinWholesaleQuantity: 1, Status: ProductStatusApproved, IsActive: false, IsAvailable: true, StockQuantity: 5}},
		{"unavailable", Product{Name: "P5", BusinessID: biz.ID, ProductTypeID: pt.ID, CategoryID: emptyCat.ID, BasePrice: 10, MinWholesaleQuantity: 1, Status: ProductStatusApproved, IsActive: true, IsAvailable: false, StockQuantity: 5}},
		{"archived", Product{Name: "P6", BusinessID: biz.ID, ProductTypeID: pt.ID, CategoryID: emptyCat.ID, BasePrice: 10, MinWholesaleQuantity: 1, Status: ProductStatusApproved, IsActive: true, IsAvailable: true, StockQuantity: 5, ArchivedAt: &past}},
		{"expired", Product{Name: "P7", BusinessID: biz.ID, ProductTypeID: pt.ID, CategoryID: emptyCat.ID, BasePrice: 10, MinWholesaleQuantity: 1, Status: ProductStatusApproved, IsActive: true, IsAvailable: true, StockQuantity: 5, ExpiryDate: &past}},
		{"zero stock", Product{Name: "P8", BusinessID: biz.ID, ProductTypeID: pt.ID, CategoryID: emptyCat.ID, BasePrice: 10, MinWholesaleQuantity: 1, Status: ProductStatusApproved, IsActive: true, IsAvailable: true, StockQuantity: 0, AllowOutOfStockPurchase: false}},
	}

	for i := range cases {
		if err := db.Create(&cases[i].prod).Error; err != nil {
			t.Fatalf("create %s: %v", cases[i].name, err)
		}
		// GORM ignores false booleans on struct Create if default:true, so enforce exact flags via Updates.
		if err := db.Model(&cases[i].prod).Select("is_active", "is_available", "archived_at").Updates(map[string]any{
			"is_active":    cases[i].prod.IsActive,
			"is_available": cases[i].prod.IsAvailable,
			"archived_at":  cases[i].prod.ArchivedAt,
		}).Error; err != nil {
			t.Fatalf("update flags %s: %v", cases[i].name, err)
		}
	}

	// Link P1 to extraCat via product_additional_categories
	if err := db.Model(&cases[0].prod).Association("AdditionalCategories").Append(&extraCat); err != nil {
		t.Fatalf("append additional category: %v", err)
	}

	// Soft-deleted sellable product in emptyCat must NOT count
	softDel := Product{Name: "P9", BusinessID: biz.ID, ProductTypeID: pt.ID, CategoryID: emptyCat.ID, BasePrice: 10, MinWholesaleQuantity: 1, Status: ProductStatusApproved, IsActive: true, IsAvailable: true, StockQuantity: 5}
	if err := db.Create(&softDel).Error; err != nil {
		t.Fatalf("create softDel: %v", err)
	}
	if err := db.Delete(&softDel).Error; err != nil {
		t.Fatalf("soft delete: %v", err)
	}

	// 1. Verify SQL sellable predicate matches Product.IsSellable(now, 1) for every row!
	var sqlSellableIDs []uint
	if err := db.Raw("SELECT p.id FROM products p WHERE p.business_id = ? AND "+SellableSQLPredicate("p"), biz.ID, now).Scan(&sqlSellableIDs).Error; err != nil {
		t.Fatalf("query sqlSellableIDs: %v", err)
	}
	sqlSet := make(map[uint]bool, len(sqlSellableIDs))
	for _, id := range sqlSellableIDs {
		sqlSet[id] = true
	}
	for _, tc := range cases {
		var loaded Product
		if err := db.Unscoped().First(&loaded, tc.prod.ID).Error; err != nil {
			t.Fatalf("reload %s: %v", tc.name, err)
		}
		goSellable := loaded.IsSellable(now, 1)
		if goSellable != sqlSet[loaded.ID] {
			t.Fatalf("DIVERGENCE for %s: Go IsSellable=%v, SQL SellableSQLPredicate=%v", tc.name, goSellable, sqlSet[loaded.ID])
		}
	}
	if sqlSet[softDel.ID] {
		t.Fatalf("soft-deleted product must not be SQL sellable")
	}

	// 2. Verify ListCategoriesWithProducts (IncludeParents + IncludeCounts + Tree) and Redis-down cache fallback
	res, err := ListBusinessCategoriesCached(context.Background(), db, CategoryListOptions{
		BusinessID:     biz.ID,
		IncludeParents: true,
		IncludeCounts:  true,
		Tree:           true,
		Now:            now,
	})
	if err != nil {
		t.Fatalf("ListBusinessCategoriesCached() error: %v", err)
	}
	if len(res) != 2 { // RootCat (with ChildCat) and ExtraCat; EmptyCat excluded
		t.Fatalf("expected 2 root categories, got %d: %+v", len(res), res)
	}

	// 3. Cycle test: insert a cycle directly in SQL (root.parent_id = child.id) and prove recursive CTE terminates
	if err := db.Exec("UPDATE product_categories SET parent_id = ? WHERE id = ?", child.ID, root.ID).Error; err != nil {
		t.Fatalf("create cycle in SQL: %v", err)
	}
	cycled, err := ListCategoriesWithProducts(db, CategoryListOptions{
		BusinessID:     biz.ID,
		IncludeParents: true,
		IncludeCounts:  true,
		Tree:           false,
		Now:            now,
	})
	if err != nil {
		t.Fatalf("ListCategoriesWithProducts on cycled tree failed: %v", err)
	}
	if len(cycled) == 0 {
		t.Fatalf("expected non-empty result on cycled tree")
	}
}

func TestPostgresExplainCategoryListing(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 50k EXPLAIN benchmark in -short mode")
	}
	db := openTestPostgres(t)

	// Apply 0004 indexes inside the isolated test schema
	for _, stmt := range []string{
		`CREATE INDEX IF NOT EXISTS idx_products_biz_sellable_cat ON products (business_id, category_id) WHERE deleted_at IS NULL AND status IN ('APPROVED', 'ACTIVE') AND is_active = TRUE AND is_available = TRUE AND archived_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_product_categories_active_tree ON product_categories (parent_id, sort_order, name, id) WHERE deleted_at IS NULL AND is_active = TRUE`,
		`CREATE INDEX IF NOT EXISTS idx_pac_cat_prod ON product_additional_categories (product_category_id, product_id)`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("create index: %v", err)
		}
	}

	_ = db.Create(&location.Currency{Code: "TMT", Name: "Manat", DecimalPlaces: 2, IsActive: true}).Error
	biz := users.BusinessAccount{Login: "perf_biz", Status: users.BusinessStatusActive}
	_ = db.Create(&biz).Error
	pt := ProductType{Name: "PerfType"}
	_ = db.Create(&pt).Error

	// Seed 2,000 categories across 5 levels
	cats := make([]ProductCategory, 0, 2000)
	for i := 0; i < 2000; i++ {
		cats = append(cats, ProductCategory{
			Code:      fmt.Sprintf("CAT-%d", i),
			Name:      fmt.Sprintf("Category %04d", i),
			Slug:      fmt.Sprintf("category-%04d", i),
			IsActive:  true,
			SortOrder: i % 50,
		})
	}
	if err := db.CreateInBatches(&cats, 500).Error; err != nil {
		t.Fatalf("seed categories: %v", err)
	}
	// Link 5-level hierarchy (0 -> 1..4 -> ... -> level 5)
	for i := 1; i < len(cats); i++ {
		pid := cats[(i-1)/5].ID
		_ = db.Exec("UPDATE product_categories SET parent_id = ? WHERE id = ?", pid, cats[i].ID).Error
	}

	// Seed 50,000 products
	prods := make([]Product, 0, 50000)
	for i := 0; i < 50000; i++ {
		prods = append(prods, Product{
			Code:                 fmt.Sprintf("PRD-%d", i),
			Name:                 fmt.Sprintf("Product %05d", i),
			Slug:                 fmt.Sprintf("product-%05d", i),
			BusinessID:           biz.ID,
			ProductTypeID:        pt.ID,
			CategoryID:           cats[i%len(cats)].ID,
			BasePrice:            10,
			MinWholesaleQuantity: 1,
			Status:               ProductStatusApproved,
			IsActive:             true,
			IsAvailable:          true,
			StockQuantity:        10,
		})
	}
	if err := db.CreateInBatches(&prods, 1000).Error; err != nil {
		t.Fatalf("seed products: %v", err)
	}
	_ = db.Exec("ANALYZE products; ANALYZE product_categories; ANALYZE product_additional_categories;").Error

	now := time.Now().UTC()
	pred := SellableSQLPredicate("p")
	explainSQL := fmt.Sprintf(`
		EXPLAIN (ANALYZE, BUFFERS)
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
		distinct_cats AS (SELECT DISTINCT id FROM tree)
		SELECT c.*, COALESCE(dc.product_count, 0) AS product_count
		FROM product_categories c
		JOIN distinct_cats d ON d.id = c.id
		LEFT JOIN direct_counts dc ON dc.cat_id = c.id
		WHERE c.deleted_at IS NULL AND c.is_active = TRUE
		ORDER BY c.sort_order ASC, c.name ASC, c.id ASC
	`, pred, pred)

	var planLines []string
	if err := db.Raw(explainSQL, biz.ID, now, biz.ID, now).Scan(&planLines).Error; err != nil {
		t.Fatalf("EXPLAIN ANALYZE failed: %v", err)
	}
	for _, line := range planLines {
		t.Log(line)
	}
}
