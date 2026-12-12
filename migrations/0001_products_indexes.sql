-- Phase 2: Reviewable SQL Migration for Products & Catalog Indexes
-- Run manually or via migration runner (do NOT rely on GORM AutoMigrate for partial/GIN/trigram indexes).

BEGIN;

CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- 1. Replace plain unique indexes with soft-delete-aware partial unique indexes (WHERE deleted_at IS NULL)
DROP INDEX IF EXISTS idx_products_code;
DROP INDEX IF EXISTS idx_products_slug;
CREATE UNIQUE INDEX IF NOT EXISTS uq_products_code_active ON products (code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_products_slug_active ON products (slug) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_products_business_sku_active ON products (business_id, sku) WHERE deleted_at IS NULL AND sku IS NOT NULL AND sku <> '';
CREATE UNIQUE INDEX IF NOT EXISTS uq_products_business_barcode_active ON products (business_id, barcode) WHERE deleted_at IS NULL AND barcode IS NOT NULL AND barcode <> '';

DROP INDEX IF EXISTS idx_product_categories_code;
DROP INDEX IF EXISTS idx_product_categories_slug;
CREATE UNIQUE INDEX IF NOT EXISTS uq_product_categories_code_active ON product_categories (code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_product_categories_slug_active ON product_categories (slug) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_product_types_code;
DROP INDEX IF EXISTS idx_product_types_name;
DROP INDEX IF EXISTS idx_product_types_slug;
CREATE UNIQUE INDEX IF NOT EXISTS uq_product_types_code_active ON product_types (code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_product_types_name_active ON product_types (name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_product_types_slug_active ON product_types (slug) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_brands_name;
DROP INDEX IF EXISTS idx_brands_slug;
CREATE UNIQUE INDEX IF NOT EXISTS uq_brands_name_active ON brands (name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_brands_slug_active ON brands (slug) WHERE deleted_at IS NULL;

-- 2. Prevent duplicate attribute codes per (product_type_id, category_id)
CREATE UNIQUE INDEX IF NOT EXISTS uq_product_attributes_scope_code
    ON product_attributes (COALESCE(product_type_id, 0), COALESCE(category_id, 0), code)
    WHERE deleted_at IS NULL;

-- 3. Search, JSONB attribute filtering, and tenant catalog listing indexes
CREATE INDEX IF NOT EXISTS idx_products_name_trgm ON products USING gin (name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_products_attributes_gin ON products USING gin (attributes);
CREATE INDEX IF NOT EXISTS idx_products_tenant_catalog
    ON products (business_id, status, is_active, is_available, category_id)
    WHERE deleted_at IS NULL;

COMMIT;
