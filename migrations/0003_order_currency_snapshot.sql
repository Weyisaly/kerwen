-- Phase 3 Step 2: Order & OrderItem Currency Snapshot Migration
-- Rollout order:
--   1. Apply this migration (adds NULLABLE columns + review table, runs safe backfill).
--   2. Deploy order-writing services (customer, business_api_key) to populate snapshots.
--   3. Deploy order-reading services (business, business_cafe, business_logistic, admin, delivery_agent).
--   4. Review order_snapshot_backfill_review table.
--   5. Optionally enforce NOT NULL for new rows via CHECK (... ) NOT VALID.

BEGIN;

-- Before row-count check
DO $$
DECLARE
    cnt_orders BIGINT;
    cnt_items  BIGINT;
BEGIN
    SELECT COUNT(*) INTO cnt_orders FROM orders;
    SELECT COUNT(*) INTO cnt_items  FROM order_items;
    RAISE NOTICE 'Before migration: orders=%, order_items=%', cnt_orders, cnt_items;
END $$;

-- 1. Add nullable snapshot columns to orders and order_items
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS exchange_rate   NUMERIC(18,6),
    ADD COLUMN IF NOT EXISTS rate_as_of      TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS snapshot_source VARCHAR(16);

ALTER TABLE order_items
    ADD COLUMN IF NOT EXISTS currency_code       VARCHAR(3),
    ADD COLUMN IF NOT EXISTS exchange_rate       NUMERIC(18,6),
    ADD COLUMN IF NOT EXISTS rate_as_of          TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS original_unit_price NUMERIC(14,2),
    ADD COLUMN IF NOT EXISTS original_currency   VARCHAR(3);

CREATE INDEX IF NOT EXISTS idx_order_items_currency_code ON order_items (currency_code);

-- 2. Review table for historical rows whose currencies cannot be provably matched
CREATE TABLE IF NOT EXISTS order_snapshot_backfill_review (
    id               BIGSERIAL PRIMARY KEY,
    order_id         BIGINT NOT NULL,
    order_item_id    BIGINT,
    order_currency   VARCHAR(3),
    product_currency VARCHAR(3),
    reason           VARCHAR(255) NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_osbr_order_id ON order_snapshot_backfill_review (order_id);

-- 3. Safe backfill: ONLY set exchange_rate = 1 where order currency and product currency are provably identical.
--    Never guess rates for cross-currency or unlinked historical rows.
UPDATE orders
SET exchange_rate = 1.000000,
    rate_as_of    = created_at
WHERE exchange_rate IS NULL
  AND COALESCE(NULLIF(TRIM(currency_code), ''), 'TMT') = 'TMT'
  AND NOT EXISTS (
      SELECT 1
      FROM order_items oi
      LEFT JOIN products p ON p.id = oi.product_id
      WHERE oi.order_id = orders.id
        AND COALESCE(NULLIF(TRIM(p.currency_code), ''), 'TMT') <> COALESCE(NULLIF(TRIM(orders.currency_code), ''), 'TMT')
  );

UPDATE order_items oi
SET currency_code       = COALESCE(NULLIF(TRIM(o.currency_code), ''), 'TMT'),
    original_currency   = COALESCE(NULLIF(TRIM(p.currency_code), ''), 'TMT'),
    original_unit_price = oi.unit_price,
    exchange_rate       = 1.000000,
    rate_as_of          = o.created_at
FROM orders o
JOIN products p ON p.id = oi.product_id
WHERE oi.order_id = o.id
  AND oi.exchange_rate IS NULL
  AND COALESCE(NULLIF(TRIM(o.currency_code), ''), 'TMT') = COALESCE(NULLIF(TRIM(p.currency_code), ''), 'TMT');

-- Record any remaining unbackfilled items for manual review
INSERT INTO order_snapshot_backfill_review (order_id, order_item_id, order_currency, product_currency, reason)
SELECT o.id,
       oi.id,
       COALESCE(NULLIF(TRIM(o.currency_code), ''), 'TMT'),
       p.currency_code,
       CASE
           WHEN oi.product_id IS NULL THEN 'missing product_id on historical order_item'
           ELSE 'product currency differs from order currency; historical rate unknown'
       END
FROM order_items oi
JOIN orders o ON o.id = oi.order_id
LEFT JOIN products p ON p.id = oi.product_id
WHERE oi.exchange_rate IS NULL;

-- After row-count check
DO $$
DECLARE
    cnt_orders       BIGINT;
    cnt_items        BIGINT;
    cnt_review       BIGINT;
BEGIN
    SELECT COUNT(*) INTO cnt_orders FROM orders;
    SELECT COUNT(*) INTO cnt_items  FROM order_items;
    SELECT COUNT(*) INTO cnt_review FROM order_snapshot_backfill_review;
    RAISE NOTICE 'After migration: orders=%, order_items=%, flagged_for_review=%', cnt_orders, cnt_items, cnt_review;
END $$;

COMMIT;

-- ============================================================================
-- OPTIONAL POST-ROLLOUT STEP (run ONLY after order-writing services are live and review is complete):
-- ALTER TABLE orders
--     ADD CONSTRAINT chk_orders_snapshot_after_cutoff
--     CHECK (created_at < '2026-12-06T00:00:00Z' OR (exchange_rate IS NOT NULL AND rate_as_of IS NOT NULL)) NOT VALID;
-- ALTER TABLE order_items
--     ADD CONSTRAINT chk_order_items_snapshot_after_cutoff
--     CHECK (created_at < '2026-12-06T00:00:00Z' OR (currency_code IS NOT NULL AND exchange_rate IS NOT NULL AND original_unit_price IS NOT NULL AND original_currency IS NOT NULL)) NOT VALID;
-- ============================================================================

-- ============================================================================
-- ROLLBACK
-- ============================================================================
-- BEGIN;
-- ALTER TABLE orders DROP CONSTRAINT IF EXISTS chk_orders_snapshot_after_cutoff;
-- ALTER TABLE order_items DROP CONSTRAINT IF EXISTS chk_order_items_snapshot_after_cutoff;
-- DROP TABLE IF EXISTS order_snapshot_backfill_review;
-- DROP INDEX IF EXISTS idx_order_items_currency_code;
-- ALTER TABLE order_items
--     DROP COLUMN IF EXISTS original_currency,
--     DROP COLUMN IF EXISTS original_unit_price,
--     DROP COLUMN IF EXISTS rate_as_of,
--     DROP COLUMN IF EXISTS exchange_rate,
--     DROP COLUMN IF EXISTS currency_code;
-- ALTER TABLE orders
--     DROP COLUMN IF EXISTS snapshot_source,
--     DROP COLUMN IF EXISTS rate_as_of,
--     DROP COLUMN IF EXISTS exchange_rate;
-- COMMIT;
