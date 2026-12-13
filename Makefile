SERVICES := admin business business_api_key business_cafe business_logistic business_pharmacy customer delivery_agent
TEST_DSN := host=127.0.0.1 port=55432 user=caravan_test password=caravan_test dbname=caravan_test sslmode=disable

.PHONY: test-integration test-race

test-integration:
	@chmod +x scripts/test-integration.sh
	@./scripts/test-integration.sh

test-race:
	@for s in $(SERVICES); do \
		echo "=== $$s (-race) ==="; \
		(cd $$s && CGO_ENABLED=1 go test -race ./...) || exit 1; \
	done
