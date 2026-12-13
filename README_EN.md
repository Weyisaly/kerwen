# Caravan Backend — Architecture Overview and Readiness Plan

> This document is based on static inspection of the repository structure and source code. Builds and tests were not run during this review, so release readiness has not been verified.

## Purpose

Caravan is a multi-service marketplace backend. It includes customer APIs, business consoles, administrative APIs, logistics operations, and a delivery-agent API. The services are written in Go, use Gin for HTTP and GORM for PostgreSQL access, and share authentication, models, middleware, caching, and infrastructure code through the `shared` module.

## Repository map

| Directory | Responsibility |
|---|---|
| `admin` | User, business, platform, and finance administration |
| `customer` | Catalog, search, cart, checkout, payment methods, wallet, loyalty, notifications, and tracking |
| `business` | Merchant catalog, orders, inventory, finance, staff, delivery, subscriptions, and reports |
| `business_cafe` | Cafe and restaurant operations |
| `business_pharmacy` | Pharmacy operations |
| `business_api_key` | Integration API product for businesses building their own applications with Caravan; each key is issued to a business account and scopes requests to that business data |
| `business_logistic` | Logistics operations: drivers, fleet, routes, pricing, zones, and settlements |
| `delivery_agent` | Courier API, delivery status, location, and earnings |
| `shared` | Standalone Go module for models, auth, database, middleware, cache, and utilities |
| `migrations` | SQL migrations for selected schema changes |
| `pkg` | Root delivery integration package, also copied to `shared/pkg/integration/delivery` |
| `docs` | Project descriptions and recommendations; some should be checked against current code |

The `Makefile` and `scripts/verify-linux.sh` list seven services. However, `business_pharmacy` has its own `go.mod` and server but is missing from those verification lists. Confirm whether it is a supported service and align CI and documentation accordingly.

## Stack and local configuration

The module files specify Go 1.25.0. Shared infrastructure targets PostgreSQL; Redis is optional and has a fallback mode. `.env.example` documents configuration keys. `shared/pkg/database` opens the connection and runs GORM AutoMigrate during startup.

Provide environment variables from `.env.example` to each service and use a service-local `.env` only for local development. Replace example secrets in every real environment. `docker-compose.test.yml` provides test PostgreSQL infrastructure; it is not a complete production deployment manifest.

## Capabilities visible in the source

- Customer OTP authentication, JWT refresh, and role-aware middleware.
- Catalog, search, categories, cart, checkout quotes, currency snapshots, and orders. `business_api_key` is intended for businesses selling through their own frontend: the business receives an API key and integration documentation, and its application calls the Caravan backend and shared database for that business profile, categories, branches, products, and orders. The key binds requests to that tenant. Protected routes currently require both the business API key and an active customer JWT, and orders are scoped to that customer. The API also supports order quotes and creation. It is an application integration interface, not a business management console.
- Business profiles and branches, products, orders, inventory, staff, and finance operations.
- Subscription, notification, review, promotion, gift-card, and loyalty models.
- Delivery and logistics models and handlers for rates, zones, calls, drivers, routes, proof of delivery, and settlements.
- WebSocket routes, webhook handling, health endpoints, request logging, and observability utilities.

A model or handler in the repository does not by itself prove that a complete business flow, access-control policy, or external integration is ready. Verify each critical flow against routes, tests, and API contracts.

## Readiness risks and recommended work

### P0 — validate the copied delivery package

The root `pkg/integration/delivery` source imports paths such as `caravan/pkg/models/...`, `caravan/pkg/utils`, and `caravan/pkg/middleware`. The service code and shared module use `caravan/shared/pkg/...`. Copying the root sources into `shared/pkg/integration/delivery` preserves the legacy imports. Review module ownership and update imports to the current shared module, or move the integration to the module that owns those packages. Then build every module, including `business_pharmacy`.

### P0 — align services and CI

Include `business_pharmacy` in the Makefile, Linux checks, and integration pipeline if it is supported. Maintain one authoritative service inventory with ports, configuration, and dependencies. Ensure critical checkout, payment, authorization, webhook-signature, and payout flows have test coverage. For `business_api_key`, explicitly test isolation by the business ID bound to the key, denial of access to other businesses, and scoping orders to the authenticated customer. Integration docs should explain customer JWT issuance, API-key transmission, scopes, errors, API versions, and secret handling; never embed the secret in a public frontend bundle.

### P1 — control database schema changes

The schema is primarily managed by AutoMigrate in the shared module, while `migrations` contains standalone SQL changes. Define one controlled schema-change process, including migration ordering, rolling-deployment compatibility, backups, and rollback. Ensure all services deploy compatible model versions and do not apply conflicting changes concurrently.

### P1 — security and operations

- Review JWT and checkout-secret rotation, password storage, refresh-token revocation, and route-level authorization.
- Verify webhook signatures, replay protection, timeouts, retries, and idempotency.
- Apply request-body limits, timeouts, rate limits, and consistent CORS rules across services.
- Ensure logs and errors do not disclose secrets, personal data, tokens, or payment payloads.
- Configure TLS, secret storage, health/readiness probes, metrics, tracing, alerts, and log retention.

### P1 — deployment and recovery

The inspected root contains a test Compose file, but no full production deployment manifest was found. Add reproducible builds and deployment configuration, secret management, readiness checks, a migration job, PostgreSQL and Redis backups, and a tested recovery procedure.

### P2 — API contracts

Compare documents in `docs` with the current Gin routes. Document each service's base URL and port, auth scopes, request and response schemas, error formats, pagination, limits, and examples. Keep OpenAPI current and label historical plans clearly.

## Pre-release verification plan

1. Approve the supported service inventory and align directories, Makefile, and CI.
2. Review module dependencies and import paths after placing packages in `shared`.
3. Run `gofmt`, `go vet`, `go build`, and unit tests for every module; retain results per module.
4. Run integration tests against a disposable test database whose name ends with `_test`; never point cleanup scripts at a production database.
5. Exercise migrations on a clean database and a production-like copy; verify rollback and recovery.
6. Test negative authorization cases and concurrent order, inventory, and payout operations.
7. Prepare deployment and rollback runbooks, monitoring, alerts, backups, and acceptance criteria.

## Business storefront integration API

All endpoints are available under `/api` and `/api/v1`. Business profile, catalog, branches, products, and search require only `X-API-Key: <business_api_key>` plus the required scope. Cart and personal order routes require both `Authorization: Bearer <customer_access_token>` and `X-API-Key`; the JWT identifies the customer and the key selects the business and its scopes. A client-supplied `business_id` never selects the tenant. Obtain the JWT through the customer API OTP endpoints.

| Method and path | Purpose | Scope |
|---|---|---|
| `GET /business` | Public profile for the business bound to the key | `business.read` |
| `GET /categories?tree=1&counts=1` | Categories with sellable products from this business; tree and counts are optional | `catalog.read` |
| `GET /categories/:id/products` | Products in a primary or additional category | `products.read` |
| `GET /branches`, `GET /branches/:id` | Active branches for the selected business | `branches.read` or `business.read` |
| `GET /products`, `GET /products/:id` | Filtered product list and product detail | `products.read` |
| `GET /cart`, `GET /cart/count` | Customer cart with items from the selected business only | `cart.read` or `cart.write` |
| `POST /cart`, `PUT /cart/items/:id`, `DELETE /cart/items/:id`, `DELETE /cart`, `POST /cart/validate` | Add, update, remove, clear this business items, and validate the cart | `cart.write` (and `cart.read` for reads) |
| `GET /search?q=...` | Search within the selected business catalog | `products.read` |
| `GET /search/suggestions?q=...` | Suggestions from product names in this business | `products.read` |
| `GET /featured` | Featured sellable products for the business | `products.read` |
| `GET /trending` | Sellable business products ordered by sales and rating | `products.read` |
| `GET /orders`, `GET /orders/active`, `GET /orders/:id` | History, active orders, and details for this business and customer only | `orders.read` |
| `GET /orders/:id/timeline`, `GET /tracking/:id` | Status history and delivery tracking details | `orders.read` |
| `POST /orders/:id/cancel` | Cancel an order while pending or confirmed | `orders.write` or `orders.create` |
| `POST /orders/quote`, `POST /orders` | Checkout quote and order creation | `orders.read` plus a write/create scope for quote; `orders.write` or `orders.create` for creation |

The category list is derived from products that are active, approved, available, not expired, and either in stock or explicitly allowed to sell out of stock. Both primary and additional product categories are included; parent categories are added with `tree=1`. Empty categories with no currently sellable products are therefore hidden from the storefront. Catalog filters include pagination, search, category, brand, price, featured, and B2B. Orders are also scoped to the customer identified by the JWT. OTP authentication, customer profile, addresses, wallet, payment methods, loyalty, and notifications remain in the `customer` API because they belong to the customer account rather than an individual business. When a key is issued from the business console without an explicit scope list, it receives baseline storefront permissions for business, catalog, branches, orders, and cart read/write; elevated permissions are not granted by default.
## Current assessment

The repository contains a substantial set of services and business models, but static inspection cannot establish production readiness. The module inventory mismatch and the copied integration's legacy import paths need build verification. Treat release readiness as unconfirmed until the checks above are complete and their results are recorded.

For a per-service readiness audit, unfinished features, and a prioritized action plan, see [SERVICE_READINESS_EN.md](docs/SERVICE_READINESS_EN.md) and [Russian version](docs/SERVICE_READINESS.md).
