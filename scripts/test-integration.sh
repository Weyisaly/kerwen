#!/usr/bin/env bash
set -euo pipefail

COMPOSE_FILE="docker-compose.test.yml"
export TEST_POSTGRES_DSN="host=127.0.0.1 port=55432 user=caravan_test password=caravan_test dbname=caravan_test sslmode=disable"

cleanup() {
  docker compose -f "$COMPOSE_FILE" down -v >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "Starting postgres-test on port 55432..."
docker compose -f "$COMPOSE_FILE" up -d --wait

for s in admin business business_api_key business_cafe business_logistic customer delivery_agent; do
  echo "=== $s (PostgreSQL integration + unit tests) ==="
  (cd "$s" && go test -v -run "TestPostgres" ./pkg/models/products/... ./pkg/models/orders/...)
done
