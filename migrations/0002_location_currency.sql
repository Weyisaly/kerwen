-- Phase 3: Reviewable SQL Migration for Location, Currencies & CurrencyRateHistory
-- Do NOT rely on AutoMigrate for partial unique indexes or NOT NULL enforcement.

BEGIN;

-- 1. Verify no NULL city_id rows exist before enforcing NOT NULL on streets and locations.
DO $$
DECLARE
    null_streets INT;
    null_locations INT;
BEGIN
    SELECT COUNT(*) INTO null_streets FROM streets WHERE city_id IS NULL;
    SELECT COUNT(*) INTO null_locations FROM locations WHERE city_id IS NULL;
    IF null_streets > 0 OR null_locations > 0 THEN
        RAISE EXCEPTION 'Cannot enforce NOT NULL on city_id: streets has % NULLs, locations has % NULLs', null_streets, null_locations;
    END IF;
END $$;

ALTER TABLE streets ALTER COLUMN city_id SET NOT NULL;
ALTER TABLE locations ALTER COLUMN city_id SET NOT NULL;

-- 2. Partial unique indexes (WHERE deleted_at IS NULL) for currencies, countries, and currency_rates
DROP INDEX IF EXISTS idx_currencies_code;
CREATE UNIQUE INDEX IF NOT EXISTS uq_currencies_code_active
    ON currencies (code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_countries_code;
CREATE UNIQUE INDEX IF NOT EXISTS uq_countries_code_active
    ON countries (code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_curr_pair;
CREATE UNIQUE INDEX IF NOT EXISTS uq_currency_rates_pair_active
    ON currency_rates (from_currency, to_currency) WHERE deleted_at IS NULL;

-- 3. CurrencyRateHistory table and indexes
CREATE TABLE IF NOT EXISTS currency_rate_histories (
    id               BIGSERIAL PRIMARY KEY,
    created_at       TIMESTAMPTZ,
    updated_at       TIMESTAMPTZ,
    deleted_at       TIMESTAMPTZ,
    currency_rate_id BIGINT NOT NULL,
    from_currency    VARCHAR(3) NOT NULL,
    to_currency      VARCHAR(3) NOT NULL,
    rate             NUMERIC(18,6) NOT NULL,
    is_active        BOOLEAN DEFAULT TRUE,
    effective_at     TIMESTAMPTZ NOT NULL,
    changed_by       BIGINT,
    notes            VARCHAR(255)
);

CREATE INDEX IF NOT EXISTS idx_currency_rate_histories_deleted_at ON currency_rate_histories (deleted_at);
CREATE INDEX IF NOT EXISTS idx_currency_rate_histories_rate_id ON currency_rate_histories (currency_rate_id);
CREATE INDEX IF NOT EXISTS idx_crh_pair ON currency_rate_histories (from_currency, to_currency);
CREATE INDEX IF NOT EXISTS idx_currency_rate_histories_effective_at ON currency_rate_histories (effective_at);

COMMIT;

-- ============================================================================
-- ROLLBACK
-- ============================================================================
-- BEGIN;
-- DROP TABLE IF EXISTS currency_rate_histories;
-- DROP INDEX IF EXISTS uq_currency_rates_pair_active;
-- DROP INDEX IF EXISTS uq_countries_code_active;
-- DROP INDEX IF EXISTS uq_currencies_code_active;
-- CREATE UNIQUE INDEX IF NOT EXISTS idx_curr_pair ON currency_rates (from_currency, to_currency);
-- CREATE UNIQUE INDEX IF NOT EXISTS idx_countries_code ON countries (code);
-- CREATE UNIQUE INDEX IF NOT EXISTS idx_currencies_code ON currencies (code);
-- ALTER TABLE locations ALTER COLUMN city_id DROP NOT NULL;
-- ALTER TABLE streets ALTER COLUMN city_id DROP NOT NULL;
-- COMMIT;
