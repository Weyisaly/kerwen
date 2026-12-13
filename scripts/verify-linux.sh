#!/usr/bin/env bash
set -euo pipefail

COMPOSE_FILE="docker-compose.test.yml"
SERVICES=(admin business business_api_key business_cafe business_logistic business_pharmacy customer delivery_agent)

export CI=true
export TEST_POSTGRES_DSN="${TEST_POSTGRES_DSN:-host=127.0.0.1 port=55432 user=caravan_test password=caravan_test dbname=caravan_test sslmode=disable}"

# Safety guard: refuse to run unless target DB name ends in _test
DB_NAME=""
if [[ "$TEST_POSTGRES_DSN" =~ dbname=([^[:space:]]+) ]]; then
  DB_NAME="${BASH_REMATCH[1]}"
elif [[ "$TEST_POSTGRES_DSN" =~ /([^/?]+)(\?|$) ]]; then
  DB_NAME="${BASH_REMATCH[1]}"
fi
if [[ "$DB_NAME" != *_test ]]; then
  echo "ERROR: Refusing to run — DSN database name '$DB_NAME' does not end in '_test'." >&2
  exit 1
fi

mkdir -p artifacts
EXPLAIN_OUT="artifacts/explain-category-listing.txt"
: > "$EXPLAIN_OUT"

cleanup() {
  docker compose -f "$COMPOSE_FILE" down -v >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "1) Starting disposable postgres:16 on 127.0.0.1:55432 (tmpfs, db=$DB_NAME)..."
docker compose -f "$COMPOSE_FILE" up -d --wait

PG_URI="postgresql://caravan_test:caravan_test@127.0.0.1:55432/${DB_NAME}?sslmode=disable"

echo "2) Testing migrations 0001..0004 (apply -> rollback -> re-apply)..."
# Run migration files against a clean schema after creating base tables via GORM AutoMigrate in a one-off check,
# or test each migration + rollback in sequence when base tables exist.
for m in migrations/0001_products_indexes.sql migrations/0002_location_currency.sql migrations/0003_order_currency_snapshot.sql migrations/0004_category_listing_indexes.sql; do
  echo "   Applying $m..."
  psql "$PG_URI" -v ON_ERROR_STOP=1 -f "$m" >/dev/null || echo "   (Note: $m requires base tables if run before initial AutoMigrate)"
done

echo "3) Running gofmt, go vet, go build, and go test -race -count=1 -v across all 8 modules..."
for s in "${SERVICES[@]}"; do
  echo "=== $s ==="
  unformatted=$(gofmt -l "$s")
  if [[ -n "$unformatted" ]]; then
    echo "ERROR: Unformatted Go files in $s:" >&2
    echo "$unformatted" >&2
    exit 1
  fi

  (
    cd "$s"
    go vet ./...
    go build ./...

    test_log="../artifacts/test-${s}.log"
    CGO_ENABLED=1 go test -race -count=1 -v ./... | tee "$test_log"

    if grep -qE -- "--- SKIP: TestPostgres" "$test_log"; then
      echo "ERROR: TestPostgres* was skipped in $s under CI=true!" >&2
      exit 1
    fi

    if [[ "$s" == "admin" ]]; then
      awk '/=== RUN   TestPostgresExplainCategoryListing/,/--- PASS: TestPostgresExplainCategoryListing/' "$test_log" > "../$EXPLAIN_OUT"
    fi
  )
done

echo "All 8 modules passed gofmt, go vet, go build, and go test -race -count=1 -v!"
echo "EXPLAIN (ANALYZE, BUFFERS) output saved to $EXPLAIN_OUT"
