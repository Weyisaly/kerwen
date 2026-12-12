-- Phase 4: Indexes for Public Category Listing (ListCategoriesWithProducts)
-- IMPORTANT: Uses CONCURRENTLY to avoid blocking writes on `products` (acquires SHARE UPDATE EXCLUSIVE
-- instead of SHARE lock). Must NOT be wrapped in BEGIN...COMMIT (PostgreSQL rejects CONCURRENTLY in a tx).

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_products_biz_sellable_cat
    ON products (business_id, category_id)
    WHERE deleted_at IS NULL AND status IN ('APPROVED', 'ACTIVE') AND is_active = TRUE AND is_available = TRUE AND archived_at IS NULL;

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_product_categories_active_tree
    ON product_categories (parent_id, sort_order, name, id)
    WHERE deleted_at IS NULL AND is_active = TRUE;

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_pac_cat_prod
    ON product_additional_categories (product_category_id, product_id);

-- ============================================================================
-- ROLLBACK (also run outside a transaction block)
-- ============================================================================
-- DROP INDEX CONCURRENTLY IF EXISTS idx_pac_cat_prod;
-- DROP INDEX CONCURRENTLY IF EXISTS idx_product_categories_active_tree;
-- DROP INDEX CONCURRENTLY IF EXISTS idx_products_biz_sellable_cat;
