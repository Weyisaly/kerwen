# Caravan Business Backend API - Complete Project Documentation

## 📋 Executive Summary

**Caravan Business Backend** is a comprehensive, multi-tenant SaaS platform API built in **Go 1.25** using **Gin Framework**, designed for marketplace, e-commerce, food delivery, and logistics operations in Turkmenistan (primary market using TMT currency). The platform serves as the **Business/Vendor/Admin API** for the Caravan ecosystem, handling vendor onboarding, product catalog management, order processing, delivery logistics, subscriptions, advertising, and real-time communications.

---

## 🏗️ Architecture Overview

### Technology Stack
| Component | Technology |
|-----------|------------|
| **Language** | Go 1.25.0 |
| **Web Framework** | Gin v1.12.0 |
| **Database** | PostgreSQL (GORM v1.31.2 + pgx/v5) |
| **Cache/Queue** | Redis v9 (go-redis/v9) |
| **Authentication** | JWT (golang-jwt/v5) + WebSocket (gorilla/websocket) |
| **Image Processing** | webp, brotli, golang.org/x/image |
| **Validation** | go-playground/validator v10 |
| **JSON** | goccy/go-json, sonic (bytedance) |

### Project Structure
```
caravan/
├── cmd/server/main.go          # Application entry point
├── internal/
│   ├── router/router.go        # API routing & middleware composition
│   ├── handlers/               # 30+ handler files (business logic)
│   └── cron/                   # 15+ scheduled background jobs
├── pkg/
│   ├── database/               # GORM connection, migrations, seeders
│   ├── cache/                  # Redis client, keys, catalog, feed
│   ├── middleware/             # Auth, RBAC, logging, compression, abuse
│   ├── models/                 # 80+ GORM models across 9 domains
│   ├── utils/                  # 10+ utility packages
│   ├── uploads/                # File download handling
│   ├── slug/                   # Unique slug generation
│   ├── observability/          # Event logging, error redaction
│   └── abuse/                  # Rate limiting
├── auth/                       # JWT, sessions, WebSocket, password
└── go.mod / go.sum
```

---

## 🎯 Core Domains & Features

### 1. **Multi-Tenant Business Accounts** (`pkg/models/users/`)
- **BusinessAccount**: Core entity with statuses (PENDING_APPROVAL, ACTIVE, SUSPENDED, BLOCKED, INACTIVE, PENDING_PAYMENT, REJECTED)
- **Business Types**: Restaurant, Cafe, Pharmacy, Market, Logistics, Wholesale (B2B), etc.
- **Multi-location**: Branches, employees, shifts, breaks, devices
- **B2B/Wholesale**: Credit limits, payment terms, per-business credit lines
- **Logistics Providers**: Fleet management, delivery availability, dedicated rates
- **API Keys**: Programmatic access for integrations
- **Loyalty Programs**: Customer retention
- **Cash Drawer Sessions**: POS reconciliation
- **Kitchen Stations & Dining Tables**: Restaurant operations
- **Manager Approvals**: Workflow controls

### 2. **Vendor Onboarding & KYC** (`pkg/models/vendors/`, `internal/handlers/vendor_onboarding.go`)
- **VendorApplication**: Public registration flow with statuses (PENDING, UNDER_REVIEW, APPROVED, REJECTED, CANCELLED)
- **Document Verification**: Trade license, tax ID, ID card, bank statement, etc.
- **Admin Review Workflow**: Approve → auto-create/activate BusinessAccount; Reject with reason
- **Document Types**: BUSINESS_LICENSE, TAX_CERTIFICATE, OWNER_ID, BANK_STATEMENT, LEASE_AGREEMENT, FOOD_PERMIT, PHARMACY_LICENSE, OTHER

### 3. **Product Catalog & Inventory** (`pkg/models/products/`)
- **Product**: Multi-pricing (Retail Cash/Credit, Wholesale Cash/Credit), VAT, variants, attributes
- **Dynamic Attributes**: JSON-based flexible schema per ProductType
- **Variants**: Size, color, SKU, barcode, independent pricing & stock
- **Categories & Types**: Hierarchical, linked to business types
- **Brands**: Manufacturer/brand management
- **Stock Management**: Real-time, low-stock alerts, out-of-stock purchase toggle
- **Media**: Main image, gallery (JSON array), video URL
- **Perishable Goods**: Expiry dates, manufacture year
- **Prescription Required**: Pharmacy compliance
- **Multi-currency**: Per-product currency with live FX conversion
- **Search/Filter**: Full-text, category, price range, attributes

#### Pricing Model (Sophisticated Multi-Tier)
```
Retail (B2C):
  Cash:    BasePrice → DiscountPrice (time-windowed)
  Credit:  CreditPrice → BasePrice

Wholesale (B2B, qty >= MinWholesaleQuantity):
  Cash:    WholesalePrice → BasePrice
  Credit:  WholesaleCreditPrice → WholesalePrice → CreditPrice → BasePrice
```

### 4. **Order Management** (`pkg/models/orders/`)
- **Order Types**: DELIVERY, PICKUP, DINE_IN, IN_STORE (POS)
- **Status Lifecycle**: PENDING → CONFIRMED → PREPARING → READY_FOR_PICKUP → OUT_FOR_DELIVERY → DELIVERED → COMPLETED
- **Payment Status**: PENDING, PAID, PARTIAL, REFUNDED, FAILED
- **Payment Methods**: CASH_ON_DELIVERY, POS_TERMINAL, CARD_ONLINE, WALLET
- **Restaurant Features**: Table service, kitchen firing, guest counts, holds, rush orders
- **Delivery Integration**: Courier assignment, proof photos, doorstep fees
- **Settlement**: Direct cash, wallet, credit; agent cash collection tracking
- **Order Items**: Kitchen workflow (FIRE → PREPARE → READY → SERVE → VOID)
- **Claims/Disputes**: Customer complaints, vendor responses, resolution
- **Returns/Refunds**: Full workflow with vendor resolution
- **Recurring Orders**: Subscription-style repeat orders
- **Recently Viewed / Search History**: Personalization
- **Saved Routes**: Delivery optimization

### 5. **Delivery & Logistics** (`pkg/models/delivery/`)
- **DeliveryCall**: Core dispatch entity (available → active → in_transit → completed/failed/cancelled)
- **Multi-party**: Vendor (sender) + Logistics Provider (carrier) + Delivery Agent (courier)
- **Zones & Rates**: Geographic zones, distance/weight-based pricing, time-of-day multipliers
- **Tier System**: STANDARD, EXPRESS, ECONOMY
- **Doorstep Delivery**: Extra fee, GPS verification
- **Cash Collection**: Agent collects from customer, settles with vendor
- **Agent Management**: Shifts, location tracking, assignments, stats
- **Logistics Businesses**: Third-party delivery companies with own fleet/rates
- **Real-time**: WebSocket broadcasts for new orders, status updates

### 6. **Subscriptions & Billing** (`pkg/models/subscriptions/`)
- **Subscription Plans**: Tiered (FREE, BASIC, PRO, ENTERPRISE), per business type
- **BusinessSubscription**: Lifecycle (PENDING_APPROVAL, ACTIVE, TRIAL, EXPIRED, CANCELLED, PAST_DUE, REJECTED)
- **Invoices**: Auto-generated, payment tracking, PDF generation (cron)
- **Delivery Agent Subscriptions**: Separate plans for couriers
- **Auto-renewal**: Configurable with grace periods
- **Payment Methods**: BANK_TRANSFER, CARD, WALLET, ADMIN

### 7. **Advertising Platform** (`pkg/models/ads/`)
- **Ad Formats**: SLIDER, BANNER, NATIVE, INTERSTITIAL, REWARDED, STORY
- **Media Types**: IMAGE, GIF, VIDEO, HTML, LOTTIE
- **Action Types**: OPEN_PRODUCT, OPEN_BUSINESS, OPEN_CATEGORY, OPEN_URL, DEEP_LINK, NONE
- **Rewarded Ads**: FREE_DELIVERY, DISCOUNT_COUPON, BONUS_POINTS, CASHBACK
- **Pricing Models**: CPM, CPC, CPV, FLAT_RATE, FREE
- **Targeting**: Geo (country/city), user roles, platforms, frequency capping
- **Scheduling**: Date ranges, daily time windows, priority/weight
- **Analytics**: Impressions, clicks, views, rewards claimed, CTR

### 8. **Notifications & Feedback** (`pkg/models/notifications/`, `pkg/models/feedback/`)
- **Notifications**: Multi-channel (push, email, SMS), preferences, templates
- **Reviews**: 5-star, vendor replies, moderation, stats
- **Platform Feedback**: General app feedback, bug reports

### 9. **Location & Currency** (`pkg/models/location/`)
- **Hierarchy**: Country → State → City → District → Village → Street → Location
- **Currencies**: Multi-currency with decimal places, symbols
- **Exchange Rates**: Direct, inverse, cross-rate (via USD/TMT), history
- **Geo Utilities**: Distance calculation, point-in-polygon

### 10. **Finance & B2B** (`pkg/models/finance/`)
- **B2B Credit Agreements**: Terms, limits, per-business
- **Commission Reconciliation**: Platform fees, vendor payouts
- **Payouts**: Vendor-initiated, admin-processed, scheduled

---

## 🔐 Authentication & Authorization

### JWT Token System (`auth/`)
- **Access Tokens**: Short-lived (configurable), RS256/HS256
- **Refresh Tokens**: Long-lived, rotation, revocation on password change
- **Password Reset**: OTP-based, single-use, short TTL (10 min default)
- **Token Revocation**: Per-user, persisted in Redis + in-memory fallback

### Role-Based Access Control (`pkg/middleware/auth.go`)
| Role | Scope |
|------|-------|
| `admin` | Platform administration, all vendor data |
| `business` | Vendor panel (own business only) |
| `delivery_agent` | Courier app (delivery calls, earnings) |
| `employee` | Staff POS/kitchen access |
| `user` | Customer app (future) |

### Permission System
- **Admin Permissions**: Module-scoped (e.g., `finance.read`, `vendors.write`, `*`)
- **Super Admin**: Bypasses all checks (`access_role == "super_admin"`)
- **Wildcard Support**: `finance.*` grants all finance permissions
- **Business Middleware**: Validates active status, non-logistics type

---

## 🌐 API Endpoints (Router: `internal/router/router.go`)

### Public Routes (No Auth)
```
GET  /api/health                          # Health check
GET  /api/ws                              # WebSocket
POST /api/business/login                  # Business login
POST /api/business/refresh                # Token refresh
POST /api/business/password/forgot        # Forgot password
POST /api/business/password/verify-otp    # Verify reset OTP
POST /api/business/password/reset         # Reset password
GET  /api/public/terms-and-conditions     # Public T&C
GET  /api/public/subscription-plans       # Public plan listing
```

### Protected Business Routes (`/api/business` + vendor middleware)
```
GET  /business/me                         # Current business profile
PUT  /business/me/password                # Change password
POST /business/logout                     # Logout (revoke tokens)
```

### Vendor Panel (`/api/business/vendor`) - **Core Vendor API**

#### Onboarding & KYC
```
POST   /applications                      # Submit vendor application
GET    /applications                      # List own applications
GET    /applications/:id                  # Get application
POST   /applications/:id/documents        # Upload KYC document
GET    /applications/:id/documents        # List documents
```

#### Profile & Settings
```
GET    /me                                # Vendor dashboard profile
PUT    /profile                           # Update profile
POST   /media                             # Update logo/banner
PUT    /working-hours                     # Update schedule
PUT    /settings                          # Update vendor settings
GET    /status                            # Get status
POST   /status                            # Toggle open/closed
```

#### Branches (Multi-location)
```
GET    /branches                          # List branches
POST   /branches                          # Create branch
GET    /branches/:id                      # Get branch
PUT    /branches/:id                      # Update branch
DELETE /branches/:id                      # Delete branch
POST   /branches/:id/toggle               # Toggle active
GET    /branches/:id/employees            # Branch staff
```

#### Employees (Staff Management)
```
GET    /employees                         # List staff
POST   /employees                         # Hire employee
GET    /employees/:id                     # Get employee
PUT    /employees/:id                     # Update employee
DELETE /employees/:id                     # Fire employee
POST   /employees/:id/toggle              # Toggle active
POST   /employees/:id/shift/start         # Clock in
POST   /employees/:id/shift/end           # Clock out
```

#### Product Catalog
```
GET    /products                          # List products (paginated, filtered)
POST   /products                          # Create product
GET    /products/:id                      # Get product
PUT    /products/:id                      # Update product
DELETE /products/:id                      # Delete product
POST   /products/:id/archive              # Archive
POST   /products/:id/unarchive            # Unarchive
POST   /products/bulk-update              # Bulk update
POST   /inventory/bulk-stock              # Bulk stock adjust
```

#### Variants
```
GET    /products/:product_id/variants
POST   /products/:product_id/variants
PUT    /products/:product_id/variants/:id
DELETE /products/:product_id/variants/:id
```

#### Inventory
```
GET    /inventory                         # Stock levels
POST   /inventory/adjust                  # Manual adjustment
GET    /inventory/low-stock               # Low stock alerts
```

#### Orders
```
GET    /orders                            # List orders (filtered)
GET    /orders/:id                        # Order details
POST   /orders/simple                     # Quick create (POS)
PUT    /orders/:id/status                 # Update status
```

#### Order Items (Kitchen Workflow)
```
GET    /orders/:order_id/items            # List items
PUT    /orders/:order_id/items/:item_id   # Update item
POST   /orders/:order_id/items/:item_id/fire      # Kitchen: start
POST   /orders/:order_id/items/:item_id/prepare   # Kitchen: preparing
POST   /orders/:order_id/items/:item_id/ready     # Kitchen: ready
POST   /orders/:order_id/items/:item_id/serve     # Kitchen: served
POST   /orders/:order_id/items/:item_id/void      # Kitchen: void
```

#### Claims & Disputes
```
GET    /claims
GET    /claims/:id
POST   /claims/:id/respond
PUT    /claims/:id/resolve
```

#### Finance (Earnings & Payouts)
```
GET    /finance/summary                   # Dashboard summary
GET    /finance/earnings                  # Earnings list
POST   /finance/payouts                   # Request payout
GET    /finance/payouts                   # List payouts
GET    /finance/payouts/:id               # Payout details
```

#### Coupons
```
GET    /coupons
POST   /coupons
GET    /coupons/:id
PUT    /coupons/:id
DELETE /coupons/:id
GET    /coupons/usage                     # Redemption stats
```

#### Reviews
```
GET    /reviews
GET    /reviews/:id
POST   /reviews/:id/reply                 # Vendor reply
PUT    /reviews/:id/moderate              # Flag/moderate
GET    /reviews/stats                     # Rating summary
```

#### Dashboard & Analytics
```
GET    /dashboard                         # Overview stats
GET    /dashboard/sales-trend             # Time-series sales
```

#### Reports
```
GET    /reports/sales                     # Sales report
GET    /reports/products                  # Product performance
GET    /reports/earnings                  # Earnings report
```

#### Staff Roles (RBAC for employees)
```
GET    /staff/roles
POST   /staff/roles
GET    /staff/roles/:id
PUT    /staff/roles/:id
DELETE /staff/roles/:id
```

#### API Keys
```
GET    /api-keys
POST   /api-keys
POST   /api-keys/:id/revoke
POST   /api-keys/:id/rotate
```

#### Returns/Refunds
```
GET    /returns
GET    /returns/:id
PUT    /returns/:id/resolve
```

#### Delivery Management
```
GET    /delivery/origin                   # Pickup location
GET    /delivery/zones                    # Delivery zones
POST   /delivery/zones
GET    /delivery/zones/:id
PUT    /delivery/zones/:id
DELETE /delivery/zones/:id
GET    /delivery/rates                    # Rate cards
POST   /delivery/rates
GET    /delivery/rates/:id
PUT    /delivery/rates/:id
DELETE /delivery/rates/:id
POST   /delivery/rates/calculate          # Price quote
GET    /delivery/calls                    # Dispatch calls
POST   /delivery/calls
GET    /delivery/calls/:id
PUT    /delivery/calls/:id/status
```

#### Delivery Agents (Courier Control)
```
GET    /delivery/agents
POST   /delivery/agents
GET    /delivery/agents/:id
PUT    /delivery/agents/:id
PUT    /delivery/agents/:id/status
DELETE /delivery/agents/:id
PUT    /delivery/agents/:id/location
POST   /delivery/agents/assign
POST   /delivery/agents/:id/unassign
GET    /delivery/agents/:id/stats
```

#### Logistics Provider (IsLogistics=true)
```
GET    /delivery/logistics-businesses
POST   /delivery/logistics-businesses/:id/calls
```

#### Subscription & Billing
```
GET    /subscription                      # Current plan
GET    /subscription/plans                # Available plans
POST   /subscription                      # Request subscription
POST   /subscription/cancel               # Cancel
GET    /subscription/invoices             # Invoice history
POST   /subscription/switch               # Change plan
```

#### Reference Data (Read-only)
```
GET    /locations/countries | /:id
GET    /locations/states | /:id
GET    /locations/cities | /:id
GET    /locations/districts | /:id
GET    /locations/villages | /:id
GET    /locations/streets | /:id
GET    /locations/locations | /:id
GET    /currencies | /:id
GET    /currency-rates | /:id
GET    /notifications
GET    /notifications/:id
GET    /notifications/preferences
```

### Admin Routes (`/api/admin`)

#### Vendor Payouts
```
GET    /admin/vendor/payouts
PUT    /admin/vendor/payouts/:id/process
```

#### Cron Management
```
GET    /admin/cron
POST   /admin/cron/:name/enable
POST   /admin/cron/:name/disable
POST   /admin/cron/:name/run
```

---

## ⏰ Cron Jobs (`internal/cron/registry.go`)

| Job | Interval | Priority | Description |
|-----|----------|----------|-------------|
| **SubscriptionExpiry** | 1h | High | Expire subscriptions, transition to PAST_DUE/EXPIRED |
| **InvoiceGenerator** | 1h | High | Generate recurring invoices |
| **EarningsSettlement** | 6h | High | Calculate vendor earnings, create payout records |
| **PayoutProcessor** | 6h | High | Process approved payouts to vendors |
| **CommissionReconciliation** | 24h | High | Platform commission audit |
| **OrderAutoComplete** | 30m | High | Auto-complete delivered orders |
| **OrderAutoCancel** | 15m | High | Auto-cancel stale pending orders |
| **DeliveryCallTimeout** | 5m | Medium | Timeout unaccepted/expired delivery calls |
| **LowStockAlerts** | 6h | Medium | Notify vendors of low inventory |
| **OTPTokenCleanup** | 1h | Low | Clean expired OTP tokens |
| **UploadQuotaReset** | 24h | Low | Reset daily/monthly upload limits |
| **ReviewAutoApprove** | 24h | Low | Auto-approve pending reviews after threshold |
| **VacationModeCheck** | 1h | Low | Check vendor vacation schedules |
| **NotificationCleanup** | 24h | Low | Archive old notifications |
| **CurrencyRateRefresh** | 6h | Low | Fetch/update FX rates from external API |
| **BusinessSuspension** | 24h | Low | Suspend non-compliant businesses |
| **DeliveryAgentShift** | 30m | Medium | Auto-end shifts, track attendance |

---

## 🗄️ Database Schema (GORM AutoMigrate)

### Core Tables (80+ Models)
```
Location & Currency (8)
├── currencies, currency_rates, currency_rate_history
├── countries, states, cities, districts, villages, streets, locations

Users & Staff (23)
├── admins, permissions, admin_permissions
├── business_categories, business_types, business_accounts, api_keys
├── business_branches, business_employees, employee_shifts, employee_breaks
├── employee_devices, employee_offline_events
├── dining_tables, kitchen_stations
├── cash_drawer_sessions, cash_drawer_events
├── operator_callbacks, manager_approvals
├── loyalty_programs, preferred_logistics, support_ticket_replies
├── payroll_runs, payroll_items
├── merchant_broadcasts, b2b_cart_items, b2b_rfqs, b2b_offers
├── customers, delivery_agents, user_addresses, customer_devices
├── family_members, shared_addresses

Products (7)
├── product_types, product_categories, product_attributes, brands
├── products, product_variants

Orders (12)
├── orders, order_items, order_status_history
├── recently_viewed, search_history, product_alerts
├── recurring_lists, recurring_list_items
├── saved_routes, delivery_stops, order_claims, customer_reports

Delivery (5)
├── delivery_zones, delivery_agent_zones, business_delivery_zones
├── delivery_rates, delivery_calls

Subscriptions (5)
├── subscription_plans, business_subscriptions, subscription_invoices
├── delivery_agent_subscription_plans, delivery_agent_subscriptions

Ads (3)
├── ad_placements, advertisements, ad_interactions

Notifications & Reviews (4)
├── notifications, notification_preferences, reviews, platform_feedback

Vendor/Seller Panel (9)
├── vendor_applications, vendor_documents, vendor_earnings
├── vendor_payouts, vendor_coupons, vendor_settings
├── vendor_staff_roles, return_requests

B2B (1)
├── b2b_credit_agreements

System & Audit (3)
├── activity_logs, active_otps, terms_and_conditions
```

### Key Indexes & Constraints
- Partial unique index on `business_accounts.login` (WHERE deleted_at IS NULL)
- Composite indexes on status, business_id, timestamps
- Foreign keys with CASCADE/SET NULL/RESTRICT as appropriate
- JSONB columns for flexible attributes, media, metadata

---

## 🛠️ Utilities (`pkg/utils/`)

| Utility | Purpose |
|---------|---------|
| `video.go` | Video processing, thumbnails, transcoding |
| `upload_store.go` | File storage abstraction (local/S3) |
| `pagination.go` | Cursor/offset pagination helpers |
| `media_upload.go` | Image upload, validation, WebP conversion |
| `media_resize.go` | Dynamic image resizing, variants |
| `image.go` | Image processing, optimization |
| `http_error.go` | Standardized error responses |
| `geo.go` | Distance, geofencing, coordinate utils |
| `currency_converter.go` | Multi-currency FX conversion with caching |
| `ad_rotator.go` | Weighted random ad selection |
| `ad_media.go` | Ad media handling |

---

## 🔌 Real-time Communication

### WebSocket (`auth/websocket.go`)
- **Connection Manager**: Round-robin + broadcast channels
- **Message Types**: `notification`, `delivery_new_order`, custom
- **Load Balancing**: Distributes delivery orders across connected couriers
- **Auto-reconnect**: Client-side responsibility

### Use Cases
- New delivery order broadcast to available couriers
- Real-time order status updates
- Push notifications to business/vendor apps
- Live kitchen display updates

---

## 📦 Media & File Handling

### Upload Flow
1. Multipart form upload → `utils.UploadSingleImageFromForm()`
2. Validation: MIME type, size limits, dimensions
3. Conversion: Auto WebP, multiple resolutions (thumbnail, medium, large)
4. Storage: Local filesystem (`/uploads`) or S3-compatible
5. CDN-ready URLs returned

### Supported Types
- **Images**: JPEG, PNG, WebP, GIF → converted to WebP
- **Videos**: MP4, HLS → thumbnail extraction
- **Documents**: PDF, JPG/PNG (KYC)

---

## 🌍 Internationalization & Localization

- **Default Language**: Turkmen (`tk`)
- **Currencies**: TMT (primary), USD, EUR, RUB with live rates
- **Date/Time**: UTC storage, client-timezone display
- **Decimal Precision**: Per-currency (TMT=2, USD=2, etc.)

---

## 🔒 Security Features

- **Password Hashing**: bcrypt (golang.org/x/crypto)
- **JWT**: HS256/RS256, short expiry, refresh rotation
- **Rate Limiting**: `pkg/abuse/limiter.go` - per-IP, per-user
- **CORS**: Configurable origins
- **Request Size Limits**: Body limit middleware
- **SQL Injection**: GORM parameterized queries
- **XSS**: JSON encoding, CSP headers
- **Secrets**: Environment variables, `.env` loading (no overrides)

---

## 📊 Observability

- **Request Logging**: `middleware.AccessLog()` - structured JSON
- **Activity Logs**: `middleware.ActivityLogMiddleware()` - audit trail in DB
- **Error Redaction**: `observability.Redact()` - scrubs secrets from logs
- **Cron Metrics**: Duration, success/failure, next run
- **Health Check**: `/api/health` endpoint

---

## ⚙️ Configuration (Environment Variables)

```env
# Server
PORT=8081

# Database
DB_HOST=localhost
DB_PORT=5432
DB_USER=caravan
DB_PASSWORD=secret
DB_NAME=caravan_business
DB_SSLMODE=disable
DB_CONNECT_TIMEOUT=10s

# Redis
REDIS_ADDR=localhost:6379
REDIS_PASSWORD=
REDIS_DB=0

# JWT
JWT_SECRET=your-secret-key
JWT_ACCESS_TTL=15m
JWT_REFRESH_TTL=7d

# Uploads
UPLOAD_DIR=uploads
MAX_UPLOAD_SIZE=10485760

# External APIs
CURRENCY_API_KEY=
CURRENCY_API_URL=
```

---

## 🚀 Deployment

### Build
```bash
go build -o caravan-business ./cmd/server
```

### Run
```bash
./caravan-business
# or
go run ./cmd/server
```

### Docker

```dockerfile
FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY ../go.mod go.sum ./
RUN go mod download
COPY .. .
RUN CGO_ENABLED=0 GOOS=linux go build -o caravan-business ./cmd/server

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/caravan-business .
COPY --from=builder /app/uploads ./uploads
EXPOSE 8081
CMD ["./caravan-business"]
```

### Database Migration
Auto-migration runs on startup via `database.Connect()`. For production, use `golang-migrate` or similar for versioned migrations.

---

## 📈 Scalability Considerations

| Aspect | Implementation |
|--------|----------------|
| **Horizontal Scaling** | Stateless API, Redis session store, shared DB |
| **Caching** | Redis for catalog, feeds, sessions, rate limits |
| **Read Replicas** | GORM supports read/write splitting (configure) |
| **Background Jobs** | In-process cron; can extract to separate worker |
| **WebSocket** | Single-node sticky sessions; Redis pub/sub for multi-node |
| **File Storage** | S3-compatible for multi-node |

---

## 🔄 Data Flow Examples

### Vendor Onboarding → Active Business
```
1. POST /api/vendor/applications (public)
2. Admin: GET /api/admin/vendor/applications → review documents
3. POST /api/admin/vendor/applications/:id/review {status: APPROVED}
4. System: Creates/activates BusinessAccount, links to application
5. Vendor: POST /api/business/login → receives JWT
6. Vendor: Access full /api/business/vendor/* panel
```

### Order → Delivery → Settlement
```
1. Customer places order (external API)
2. Order created with Status=PENDING
3. Vendor: PUT /orders/:id/status {status: CONFIRMED}
4. Vendor: Kitchen workflow (FIRE→PREPARE→READY)
5. Vendor: POST /delivery/calls (create dispatch)
6. Courier: WebSocket receives offer → accepts
7. Courier: PUT /delivery/calls/:id/status {status: ACTIVE}
8. Courier: Delivers → PUT status=COMPLETED + proof photo
9. Cron (EarningsSettlement): Calculates vendor earnings
10. Vendor: POST /finance/payouts (request withdrawal)
11. Admin: PUT /admin/vendor/payouts/:id/process
12. Funds transferred → VendorPayout status=COMPLETED
```

### Multi-Currency Product Display
```
1. Client: GET /api/business/vendor/products?currency=USD
2. Middleware: Extracts target currency
3. Handler: Fetches products in TMT
4. utils.ConvertProductSlicePrices(): Batch FX conversion (cached rates)
5. Response: Products with USD prices, updated CurrencyCode
```

---

## 🧪 Testing

- **Unit Tests**: `*_test.go` files (e.g., `products_test.go`, `checkout_test.go`)
- **Integration**: Run against test database
- **Key Test Areas**: Category queries, checkout flow, pricing calculations

```bash
go test ./...
go test -v ./pkg/models/products/...
```

---

## 📝 Code Conventions

### Naming
- **Packages**: Lowercase, singular (`models`, `handlers`, `utils`)
- **Structs**: PascalCase (`BusinessAccount`, `VendorApplication`)
- **Methods**: Receiver `(b *BusinessAccount)`, PascalCase
- **JSON Tags**: snake_case (`business_id`, `created_at`)
- **DB Columns**: snake_case via GORM tags

### Error Handling
- Standardized via `utils.InternalError()`, `utils.UploadFailure()`
- HTTP status codes: 400 (validation), 401 (auth), 403 (forbidden), 404 (not found), 409 (conflict), 500 (server)
- Error responses: `{"error": "message"}`

### Database
- Soft deletes: `gorm.DeletedAt` on all models
- UUIDs: `Code` field (uniqueIndex) for external references
- Timestamps: `CreatedAt`, `UpdatedAt`, `DeletedAt` via `gorm.Model`

---

## 🗺️ Future Extensibility Points

1. **Customer API**: Separate `/api/customer` router (models exist)
2. **Delivery Agent App**: Dedicated WebSocket + REST endpoints
3. **Admin Dashboard**: Full CRUD for all entities
4. **Analytics Pipeline**: Event streaming to ClickHouse/BigQuery
5. **Payment Gateway**: Stripe/PayPal/local provider integration
6. **Multi-language**: i18n middleware + translation tables
7. **GraphQL**: Schema stitching for flexible queries
8. **Event Sourcing**: Outbox pattern for audit + async processing

---

## 📚 Key Files Quick Reference

| File | Purpose |
|------|---------|
| `cmd/server/main.go` | App bootstrap, cron, server |
| `internal/router/router.go` | All routes, middleware chains |
| `pkg/database/database.go` | DB connection, migrations, seeders |
| `pkg/middleware/auth.go` | JWT auth, RBAC, permissions |
| `auth/session.go` | Token revocation, password reset |
| `auth/websocket.go` | Real-time manager |
| `internal/cron/registry.go` | Job registration |
| `pkg/models/users/business_account.go` | Core tenant entity |
| `pkg/models/products/product.go` | Product with multi-tier pricing |
| `pkg/models/orders/order.go` | Order with full lifecycle |
| `pkg/models/delivery/delivery_call.go` | Dispatch entity |
| `pkg/models/subscriptions/subscription.go` | Billing lifecycle |
| `pkg/models/ads/advertisement.go` | Ad platform core |
| `pkg/utils/currency_converter.go` | FX conversion engine |

---

## 📄 License & Credits

**Caravan Business Backend** - Proprietary platform for Caravan ecosystem.
Built with Go, Gin, GORM, PostgreSQL, Redis.

---

*Generated from source code analysis - December 2026*