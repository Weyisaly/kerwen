# 🎯 ПРОЕКТ CUSTOMER APP - ПРОДВИНУТЫЕ РЕКОМЕНДАЦИИ
## Анализ архитектуры Caravan и дорожная карта для Consumer Marketplace (B2C)

---

## 📊 ТЕКУЩЕЕ СОСТОЯНИЕ ПРОЕКТА

### ✅ Что УЖЕ РЕАЛИЗОВАНО (Foundation)

| Компонент | Статус | Описание |
|-----------|--------|----------|
| **Auth (OTP)** | ✅ Готов | `/customer/otp/send`, `/customer/otp/verify`, refresh tokens |
| **Checkout Engine** | ✅ Готов | Multi-business заказ, FX snapshots, quote tokens, atomic commit |
| **Category Listing** | ✅ Готов | Публичные категории бизнеса с кэшированием |
| **Products Catalog** | ✅ Готов | Product, Variant, Category, Brand, Attributes, B2B цены |
| **Orders System** | ✅ Готов | Order, OrderItem, StatusHistory, 4 типа заказов |
| **Delivery Integration** | ✅ Готов | Unified API, WebSocket tracking, Webhooks, Pricing Engine |
| **Logistics Business** | ✅ Phase 1-3 | Fleet, Drivers, Routes, Proofs, Settlements, Analytics, ML |
| **Multi-currency** | ✅ Готов | Currency snapshots, rate history, conversion |
| **Subscriptions** | ✅ Готов | Business plans, invoices, trial, auto-renew |
| **Notifications** | ✅ Готов | Preferences, in-app, push tokens |
| **Reviews/Feedback** | ✅ Готов | Business reviews, platform feedback |

---

## 🏗️ АРХИТЕКТУРНЫЙ ОБЗОР: ГДЕ НУЖНО РАЗВИВАТЬ CUSTOMER APP

### Сервисы экосистемы Caravan:

```
┌─────────────────────────────────────────────────────────────────┐
│                      CUSTOMER APP (Порт 8084)                   │
│  ┌─────────────┐ ┌─────────────┐ ┌─────────────┐ ┌───────────┐ │
│  │   Catalog   │ │   Cart/     │ │  Orders &   │ │  Profile  │ │
│  │   Browse    │ │   Checkout  │ │  Tracking   │ │  & Loyalty│ │
│  └──────┬──────┘ └──────┬──────┘ └──────┬──────┘ └─────┬─────┘ │
└─────────┼───────────────┼───────────────┼──────────────┼────────┘
          │               │               │              │
          ▼               ▼               ▼              ▼
┌─────────────────────────────────────────────────────────────────┐
│                    INTEGRATION LAYER                            │
│  pkg/integration/delivery/  →  Единый API доставки для всех     │
└─────────────────────────────────────────────────────────────────┘
          │               │               │              │
          ▼               ▼               ▼              ▼
┌─────────────┐ ┌─────────────┐ ┌─────────────┐ ┌─────────────┐
│  business   │ │ business_cafe│ │business_pharm│ │business_logi│
│  (Vendor)   │ │  (Cafe)     │ │  (Pharmacy) │ │  (Logistic) │
└─────────────┘ └─────────────┘ └─────────────┘ └─────────────┘
          │               │               │              │
          └───────────────┼───────────────┼──────────────┘
                          ▼
              ┌─────────────────────┐
              │  delivery_agent     │  ← Courier Mobile App
              │  (Courier API)      │
              └─────────────────────┘
```

---

## 🚀 ПРИОРИТЕТНЫЕ ФУНКЦИИ ДЛЯ CUSTOMER APP (B2C Marketplace)

### 1. КАТАЛОГ И ПОИСК (Priority: CRITICAL)

#### Необходимые эндпоинты:
```
GET  /api/v1/catalog/businesses              # Список бизнесов с фильтрами
GET  /api/v1/catalog/businesses/:id          # Детали бизнеса + меню/каталог
GET  /api/v1/catalog/businesses/:id/products # Продукты бизнеса (пагинация, фильтры)
GET  /api/v1/catalog/products/:id            # Детали продукта + варианты
GET  /api/v1/catalog/search                  # Глобальный поиск (товары, бизнесы)
GET  /api/v1/catalog/categories              # Дерево категорий (кэшированное)
GET  /api/v1/catalog/featured                # Рекомендуемые/популярные/акции
GET  /api/v1/catalog/nearby                  # Бизнесы рядом (geo-based)
```

#### Фильтры для каталога:
- **Гео**: city_id, district_id, radius_km, lat/lng
- **Категория**: category_id, business_type_id
- **Цена**: min_price, max_price, currency
- **Атрибуты**: is_vegan, is_halal, is_gluten_free, preparation_time_max
- **Рейтинг**: min_rating, min_reviews
- **Доставка**: has_delivery, delivery_time_max, free_delivery_from
- **Статус**: is_open_now, is_busy

#### Модели для поиска (использовать существующие + индексы):
```go
// Использовать: products.Product, users.BusinessAccount
// Добавить GIN/trigram индексы (уже есть в миграции 0001)
// Добавить: SearchQuery логирование для ML рекомендаций
```

---

### 2. КОРЗИНА И CHECKOUT (Priority: CRITICAL)

#### Текущее: `/customer/checkout/quote` + `/customer/checkout` ✅
#### Нужно добавить:

```
POST   /api/v1/cart                          # Создать/обновить корзину
GET    /api/v1/cart                          # Получить корзину
DELETE /api/v1/cart                          # Очистить корзину
POST   /api/v1/cart/items                    # Добавить товар
PUT    /api/v1/cart/items/:id                # Обновить количество/вариант
DELETE /api/v1/cart/items/:id                # Удалить товар
POST   /api/v1/cart/validate                 # Валидация стока, цен, доставки
POST   /api/v1/cart/apply-promo              # Применить промокод
GET    /api/v1/cart/shipping-options         # Варианты доставки с ценами
POST   /api/v1/checkout/preview              # Предпросмотр заказа (без создания)
POST   /api/v1/checkout/confirm              # Создать заказ (уже есть)
```

#### Cart Model (новая модель):
```go
// pkg/models/orders/cart.go
type Cart struct {
    gorm.Model
    CustomerID  uint                    `gorm:"uniqueIndex;not null"`
    Items       []CartItem              `gorm:"foreignKey:CartID"`
    PromoCode   *string
    PromoDiscount float64
    UpdatedAt   time.Time
}

type CartItem struct {
    gorm.Model
    CartID       uint
    ProductID    uint
    VariantID    *uint
    Quantity     float64
    IsWholesale  bool
    IsCredit     bool
    UnitPrice    float64  // Снимок цены
    CurrencyCode string
    Notes        string   // Special instructions
}
```

---

### 3. УПРАВЛЕНИЕ ЗАКАЗАМИ И ТРЕКИНГ (Priority: CRITICAL)

#### Необходимые эндпоинты:
```
GET    /api/v1/orders                         # История заказов (пагинация, фильтры)
GET    /api/v1/orders/:id                     # Детали заказа + items + tracking
GET    /api/v1/orders/:id/tracking            # Real-time трекинг (WebSocket)
GET    /api/v1/orders/:id/timeline            # Таймлайн статусов
POST   /api/v1/orders/:id/cancel              # Отмена (если позволяет статус)
POST   /api/v1/orders/:id/reorder             # Повторить заказ
GET    /api/v1/orders/:id/invoice             # Чек/инвойс (PDF)
POST   /api/v1/orders/:id/rate                # Оценка заказа/доставки
POST   /api/v1/orders/:id/tip                 # Чайные курьеру
GET    /api/v1/orders/active                  # Активные заказы (для главного экрана)
```

#### WebSocket для трекинга:
```javascript
// Frontend подключение
const ws = new WebSocket('wss://api.caravan.tm/api/ws/tracking?token=JWT&order_ids=1,2,3');

// События:
{
  type: 'ORDER_STATUS_CHANGE',
  order_id: 123,
  old_status: 'PREPARING',
  new_status: 'OUT_FOR_DELIVERY',
  timestamp: '2026-12-11T10:30:00Z'
}
{
  type: 'DRIVER_LOCATION_UPDATE',
  order_id: 123,
  driver_id: 456,
  latitude: 37.9601,
  longitude: 58.3261,
  speed: 25,
  heading: 180,
  eta_minutes: 12
}
{
  type: 'DELIVERY_PROOF',
  order_id: 123,
  proof_type: 'DROPOFF_PHOTO',
  url: 'https://cdn.caravan.tm/proofs/...',
  captured_at: '2026-12-11T10:45:00Z'
}
```

---

### 4. ПРОФИЛЬ ПОЛЬЗОВАТЕЛЯ И ЛОЯЛЬНОСТЬ (Priority: HIGH)

#### Необходимые эндпоинты:
```
GET    /api/v1/profile                        # Профиль пользователя
PUT    /api/v1/profile                        # Обновление профиля
PUT    /api/v1/profile/password               # Смена пароля
POST   /api/v1/profile/avatar                 # Загрузка аватара
GET    /api/v1/profile/addresses              # Сохраненные адреса
POST   /api/v1/profile/addresses              # Добавить адрес
PUT    /api/v1/profile/addresses/:id          # Обновить адрес
DELETE /api/v1/profile/addresses/:id          # Удалить адрес
PUT    /api/v1/profile/addresses/:id/default  # Сделать адресом по умолчанию

// Loyalty & Wallet
GET    /api/v1/wallet                         # Баллет, транзакции
POST   /api/v1/wallet/topup                   # Пополнение (card, bank)
GET    /api/v1/wallet/transactions            # История транзакций
GET    /api/v1/loyalty                        # Баллы, тиры, кэшбэк
GET    /api/v1/loyalty/history                # История начислений/списаний
POST   /api/v1/loyalty/redeem                 # Обмен баллов на скидку

// Referral
GET    /api/v1/referral                       # Реферальный код, статистика
POST   /api/v1/referral/claim                 # Применить реферал при регистрации

// Notifications
GET    /api/v1/notifications                  # Список уведомлений
PUT    /api/v1/notifications/:id/read         # Отметить прочитанным
GET    /api/v1/notifications/preferences      # Настройки уведомлений
PUT    /api/v1/notifications/preferences      # Обновить настройки
```

#### Новые модели:
```go
// pkg/models/users/customer_wallet.go
type CustomerWallet struct {
    gorm.Model
    CustomerID     uint    `gorm:"uniqueIndex;not null"`
    Balance        float64 `gorm:"type:decimal(14,2);default:0"`
    CurrencyCode   string  `gorm:"size:3;default:'TMT'"`
    FrozenBalance  float64 `gorm:"type:decimal(14,2);default:0"` // В ожидании заказов
}

type WalletTransaction struct {
    gorm.Model
    WalletID       uint
    Type           string  // TOPUP, PAYMENT, REFUND, CASHBACK, REFERRAL_BONUS
    Amount         float64 `gorm:"type:decimal(14,2)"`
    BalanceAfter   float64 `gorm:"type:decimal(14,2)"`
    ReferenceID    *uint   // OrderID, PayoutID, etc.
    ReferenceType  string  // ORDER, PAYOUT, REFERRAL
    Description    string
    Status         string  // PENDING, COMPLETED, FAILED
    Metadata       datatypes.JSONType[map[string]any]
}

// pkg/models/users/customer_loyalty.go
type CustomerLoyalty struct {
    gorm.Model
    CustomerID       uint    `gorm:"uniqueIndex;not null"`
    Points           int     `gorm:"default:0"`
    Tier             string  `gorm:"size:32;default:'BRONZE'"` // BRONZE, SILVER, GOLD, PLATINUM
    TotalSpent       float64 `gorm:"type:decimal(14,2);default:0"`
    OrdersCount      int     `gorm:"default:0"`
    CashbackPercent  float64 `gorm:"type:decimal(5,2);default:1.00"`
    NextTierAt       int     // Points needed for next tier
}

type LoyaltyTransaction struct {
    gorm.Model
    LoyaltyID      uint
    Type           string  // EARN_ORDER, EARN_REFERRAL, REDEEM, EXPIRE, ADJUSTMENT
    Points         int     // Положительное или отрицательное
    BalanceAfter   int
    ReferenceID    *uint
    ReferenceType  string
    Description    string
    ExpiresAt      *time.Time
}
```

---

### 5. ПЛАТЕЖИ (Priority: HIGH)

#### Поддерживаемые методы (All methods):
```go
// pkg/models/orders/payment.go
type PaymentMethod string

const (
    PaymentMethodCashOnDelivery   PaymentMethod = "CASH_ON_DELIVERY"
    PaymentMethodCardOnline       PaymentMethod = "CARD_ONLINE"
    PaymentMethodWallet           PaymentMethod = "WALLET"
    PaymentMethodCardTerminal     PaymentMethod = "CARD_TERMINAL"  // POS при доставке
    PaymentMethodInstallments     PaymentMethod = "INSTALLMENTS"   // BNPL
    PaymentMethodB2BCredit        PaymentMethod = "B2B_CREDIT"     // Для B2B покупателей
    PaymentMethodBankTransfer     PaymentMethod = "BANK_TRANSFER"
    PaymentMethodQRCode           PaymentMethod = "QR_CODE"        // Локальные платежи
    PaymentMethodGiftCard         PaymentMethod = "GIFT_CARD"
)
```

#### Необходимые эндпоинты:
```
POST   /api/v1/payments/initiate              # Инициировать платеж
GET    /api/v1/payments/:id/status            # Статус платежа
POST   /api/v1/payments/:id/capture           # Захват средств (pre-auth)
POST   /api/v1/payments/:id/refund            # Возврат
POST   /api/v1/payments/webhook               # Webhook от платежного шлюза
GET    /api/v1/payments/methods               # Доступные методы для пользователя
POST   /api/v1/payments/save-method           # Сохранить карту (tokenization)
DELETE /api/v1/payments/saved-methods/:id     # Удалить сохраненный метод
```

#### Интеграция с платежными шлюзами:
```go
// pkg/payment/gateway.go
type PaymentGateway interface {
    InitializePayment(ctx context.Context, req PaymentRequest) (*PaymentResponse, error)
    CapturePayment(ctx context.Context, paymentID string, amount float64) error
    RefundPayment(ctx context.Context, paymentID string, amount float64) error
    GetPaymentStatus(ctx context.Context, paymentID string) (*PaymentStatus, error)
    VerifyWebhook(payload []byte, signature string) bool
}

// Реализации:
// - StripeGateway (международные карты)
// - LocalBankGateway (Туркмения: ТМбанк, Сенинбанк, и т.д.)
// - WalletGateway (внутренний кошелек)
// - BNPLGateway (Kaspi, Halyk - если доступны в ТМ)
```

---

### 6. ПРОМОКОДЫ И АКЦИИ (Priority: MEDIUM)

#### Необходимые эндпоинты:
```
GET    /api/v1/promos                         # Активные промо (баннеры)
GET    /api/v1/promos/:code/validate          # Валидация промокода
POST   /api/v1/promos/apply                   # Применить к корзине/заказу
GET    /api/v1/promos/my                      # Персональные промо пользователя
```

#### Модель (расширение существующей VendorCoupon):
```go
// pkg/models/orders/customer_promo.go
type CustomerPromo struct {
    gorm.Model
    Code             string `gorm:"uniqueIndex;size:32"`
    Name             string
    Description      string
    Type             string // PERCENT_OFF, FIXED_OFF, FREE_DELIVERY, BUY_X_GET_Y, LOYALTY_POINTS
    Value            float64
    MaxDiscount      *float64
    MinOrderAmount   float64
    MaxUsesTotal     int
    MaxUsesPerUser   int
    UsedCount        int
    ValidFrom        time.Time
    ValidTo          time.Time
    IsActive         bool
    TargetAudience   string // ALL, NEW_USERS, LOYALTY_TIER_GOLD, SPECIFIC_CUSTOMERS
    TargetBusinesses []uint `gorm:"type:jsonb"` // NULL = все бизнесы
    TargetCategories []uint `gorm:"type:jsonb"`
    Metadata         datatypes.JSONType[map[string]any] // BUY_X_GET_Y config
}
```

---

### 7. ОТЗЫВЫ И РЕЙТИНГИ (Priority: MEDIUM)

#### Необходимые эндпоинты:
```
GET    /api/v1/reviews/business/:id           # Отзывы о бизнесе
GET    /api/v1/reviews/product/:id            # Отзывы о продукте
GET    /api/v1/reviews/driver/:id             # Отзывы о курьере
POST   /api/v1/reviews                        # Создать отзыв (после доставки)
PUT    /api/v1/reviews/:id                    # Обновить отзыв
DELETE /api/v1/reviews/:id                    # Удалить свой отзыв
POST   /api/v1/reviews/:id/helpful            # Отметить полезным
GET    /api/v1/reviews/my                     # Мои отзывы
```

---

### 8. ПОИСК И РЕКОМЕНДАЦИИ (Priority: MEDIUM → HIGH для роста)

#### ML-based рекомендации (используя существующий ML Forecasting в business_logistic):
```
GET    /api/v1/recommendations/home           # Персональные рекомендации на главной
GET    /api/v1/recommendations/similar/:product_id  # Похожие товары
GET    /api/v1/recommendations/frequently-bought/:product_id  # Купают вместе
GET    /api/v1/recommendations/reorder        # Рекомендации для повторного заказа
GET    /api/v1/search/suggestions             # Автодополнение поиска
GET    /api/v1/search/trending                # Трендовые запросы
```

#### Данные для ML (собирать с Day 1):
```go
// pkg/models/analytics/customer_event.go
type CustomerEvent struct {
    gorm.Model
    CustomerID   uint
    SessionID    string
    EventType    string // VIEW_PRODUCT, ADD_TO_CART, REMOVE_FROM_CART, CHECKOUT_START, PURCHASE, SEARCH
    EntityID     *uint
    EntityType   string // PRODUCT, BUSINESS, CATEGORY
    Properties   datatypes.JSONType[map[string]any] // price, category, position, etc.
    Timestamp    time.Time
}
```

---

### 9. ПОДДЕРЖКА И ЧАТ (Priority: MEDIUM)

```
GET    /api/v1/support/tickets                # Мои тикеты
POST   /api/v1/support/tickets                # Создать тикет
GET    /api/v1/support/tickets/:id            # Детали тикета
POST   /api/v1/support/tickets/:id/messages   # Отправить сообщение
GET    /api/v1/support/faq                    # FAQ
GET    /api/v1/support/chat/history           # История чата с поддержкой
POST   /api/v1/support/chat/message           # Отправить сообщение в чат
```

---

## 🎯 ДОРОЖНАЯ КАРТА РЕАЛИЗАЦИИ (Phased Approach)

### Фаза 0: Foundation (Week 1-2) ✅ МНОГО УЖЕ ГОТОВО
- [x] Auth (OTP)
- [x] Checkout Engine (multi-business, FX snapshots)
- [x] Category Listing
- [x] Delivery Integration Layer
- [ ] **Cart Persistence** (новая модель Cart + CartItem)
- [ ] **Customer Profile API** (расширение существующего CustomerMe)
- [ ] **Addresses Management** (CRUD для UserAddress)

### Фаза 1: Core Marketplace (Week 3-5)
- [ ] **Catalog API** (businesses, products, search, filters)
- [ ] **Cart API** (CRUD, validation, promo apply)
- [ ] **Orders History & Details** (pagination, filters, timeline)
- [ ] **Real-time Tracking** (WebSocket integration)
- [ ] **Payment Methods** (COD, Wallet, Card Online - интеграция)
- [ ] **Push Notifications** (Firebase/APNs интеграция)

### Фаза 2: Payments & Wallet (Week 6-8)
- [ ] **Wallet System** (balance, transactions, topup)
- [ ] **Payment Gateway Integration** (Stripe + Local TM banks)
- [ ] **Saved Payment Methods** (tokenization)
- [ ] **Refunds Flow** (автоматические + ручные)
- [ ] **B2B Credit Payments** (для B2B покупателей)

### Фаза 3: Loyalty & Engagement (Week 9-11)
- [ ] **Loyalty Program** (points, tiers, cashback)
- [ ] **Referral System** (invite friends, bonuses)
- [ ] **Promo Codes Engine** (personal, business, platform)
- [ ] **Reviews & Ratings** (business, product, driver)
- [ ] **Gamification** (achievements, streaks, challenges)

### Фаза 4: Intelligence & Growth (Week 12-16)
- [ ] **Event Tracking** (CustomerEvent model)
- [ ] **ML Recommendations** (использовать business_logistic ML)
- [ ] **Search Intelligence** (autocomplete, trending, synonyms)
- [ ] **A/B Testing Framework** (feature flags)
- [ ] **Analytics Dashboard** (conversion funnels, retention)

### Фаза 5: Advanced Features (Week 17+)
- [ ] **Subscription Orders** (регулярные заказы: "каждый понедельник")
- [ ] **Group Orders** (сборный заказ для офиса/дома)
- [ ] **Gift Cards** (покупка, отправка, активация)
- [ ] **Schedule Delivery** (выбор временного слота)
- [ ] **Multi-address Orders** (один заказ - несколько адресов)
- [ ] **Voice/Order via Chat** (WhatsApp/Telegram боты)

---

## 🔧 ТЕХНИЧЕСКИЕ РЕКОМЕНДАЦИИ ПО АРХИТЕКТУРЕ

### 1. Database Design Principles
```sql
-- Использовать partial unique indexes (уже есть в миграциях)
CREATE UNIQUE INDEX uq_carts_customer_active 
ON carts (customer_id) WHERE deleted_at IS NULL;

-- JSONB для гибких данных (атрибуты, метаданные)
-- GIN индексы для поиска (уже есть pg_trgm)

-- Soft delete везде (GORM deleted_at)
-- Партиционирование для больших таблиц (events, transactions)
```

### 2. Caching Strategy
```go
// Redis keys pattern (уже есть в pkg/cache/keys.go)
catalog:businesses:city:{city_id}:page:{page}     // TTL 5min
catalog:business:{id}:products                    // TTL 10min
catalog:search:{hash}:page:{page}                 // TTL 2min
cart:customer:{customer_id}                       // TTL 24h
customer:profile:{customer_id}                    // TTL 1h
customer:loyalty:{customer_id}                    // TTL 30min
```

### 3. API Versioning
```
/api/v1/...           // Current stable
/api/v2/...           // Breaking changes
Header: Accept-Version: v1
```

### 4. Error Handling (Unified)
```go
// pkg/utils/http_error.go - уже есть, использовать
type APIError struct {
    Code    string `json:"code"`
    Message string `json:"message"`
    Details any    `json:"details,omitempty"`
}

// Стандартные коды:
// VALIDATION_ERROR, NOT_FOUND, UNAUTHORIZED, FORBIDDEN
// CONFLICT (stock, quote_used), UNPROCESSABLE_ENTITY
// RATE_LIMITED, SERVICE_UNAVAILABLE, INTERNAL_ERROR
```

### 5. Observability
```go
// Использовать существующее: pkg/observability/event.go
// Метрики: Prometheus + Grafana
// Tracing: OpenTelemetry (Jaeger)
// Logs: Structured JSON (zerolog)
// Alerts: PagerDuty/Telegram для критических ошибок
```

---

## 🔐 БЕЗОПАСНОСТЬ И COMPLIANCE

### Аутентификация и авторизация:
```go
// JWT Claims для Customer:
type CustomerClaims struct {
    UserID       uint     `json:"user_id"`
    UserRole     string   `json:"user_role"`     // "customer"
    CustomerID   uint     `json:"customer_id"`
    Phone        string   `json:"phone"`
    Email        string   `json:"email"`
    IsVerified   bool     `json:"is_verified"`
    LoyaltyTier  string   `json:"loyalty_tier"`
    Permissions  []string `json:"permissions"`
    SessionID    string   `json:"session_id"`
    Exp          int64    `json:"exp"`
}

// Middleware: middleware.RequireCustomer() - уже есть
```

### Защита данных:
- **PCI DSS** для платежей (tokenization, не хранить PAN)
- **GDPR/PDPL** (Turkmenistan Personal Data Protection Law)
- **Encryption at rest** для PII (phone, address, payment tokens)
- **Rate limiting** на auth, checkout, payment endpoints
- **Audit logging** для всех финансовых операций

---

## 🌍 МУЛЬТИЯЗЫЧНОСТЬ (EN + TK + RU)

### Подход:
```go
// 1. Accept-Language header
// 2. User preference в профиле (Customer.Language)
// 3. Fallback: tk → ru → en

// Структура переводов:
type TranslatableField struct {
    TK string `json:"tk"`
    RU string `json:"ru"`
    EN string `json:"en"`
}

// В моделях:
type Product struct {
    Name        TranslatableField `json:"name" gorm:"type:jsonb"`
    Description TranslatableField `json:"description" gorm:"type:jsonb"`
    // ...
}

// Хелпер:
func (t TranslatableField) Get(lang string) string {
    switch lang {
    case "tk": return t.TK
    case "ru": return t.RU
    default:   return t.EN
    }
}
```

### Локализация контента:
- Бизнесы добавляют переводы при создании продуктов
- Системные сообщения: JSON файлы / БД таблица translations
- Числа/даты/валюты: locale-aware formatting

---

## 📱 MOBILE APP CONSIDERATIONS (Backend for Frontend)

### API Optimization для мобильных:
```
1. GraphQL endpoint (опционально) - гибкие queries
2. Batch API: POST /api/v1/batch { operations: [...] }
3. Conditional requests: ETag, If-None-Match
4. Pagination: cursor-based (after/before) вместо offset
5. Image optimization: WebP, responsive sizes via CDN
6. Offline-first: sync endpoints, conflict resolution
7. Push notifications: FCM/APNs tokens management
```

### WebSocket для Real-time:
```
- Подключение: wss://api.caravan.tm/api/ws?token=JWT
- Подписки: orders:{id}, deliveries:{id}, chat:{ticket_id}
- Heartbeat: ping/pong каждые 30s
- Reconnection: exponential backoff
```

---

## 🧪 ТЕСТИРОВАНИЕ И QUALITY

### Уровни тестов:
```
1. Unit Tests: handlers, services, models (>80% coverage)
2. Integration Tests: API endpoints, DB transactions
3. Contract Tests: API schemas (OpenAPI), WebSocket events
4. E2E Tests: Critical flows (checkout, payment, tracking)
5. Load Tests: k6/Gatling (1000 RPS target)
6. Chaos Tests: DB failover, Redis failover, service degradation
```

### CI/CD Pipeline:
```
Git Push → Lint → Unit Tests → Build → Integration Tests → 
Staging Deploy → E2E Tests → Manual Approve → Production Deploy
```

---

## 📦 ИНТЕГРАЦИЯ С СУЩЕСТВУЮЩИМИ СЕРВИСАМИ

### Использовать готовые компоненты (НЕ дублировать):
| Функция | Где реализовано | Как использовать |
|---------|----------------|------------------|
| Product Catalog | `pkg/models/products/` | Прямое использование моделей |
| Orders/Checkout | `pkg/models/orders/checkout.go` | `BuildCheckoutQuoteFromItems`, `CommitCheckoutOrders` |
| Delivery | `pkg/integration/delivery/` | `UnifiedDeliveryRequest`, WebSocket |
| Pricing | `pkg/models/delivery/rate_repository.go` | `CalculateIntegratedPrice` |
| Logistics | `business_logistic` | Fleet, Drivers, Routes, Proofs |
| Payments | `pkg/integration/delivery/` + новые gateway | Webhooks, COD, Card |
| Notifications | `pkg/models/notifications/` | Preferences, Push |
| Loyalty | **НОВОЕ** | Wallet, Points, Tiers |
| ML/Forecasting | `business_logistic/analytics/forecast` | Demand, ETA, Driver allocation |

---

## 🎯 КЛЮЧЕВЫЕ МЕТРИКИ УСПЕХА (KPIs)

### Business Metrics:
| Метрика | Цель | Измерение |
|---------|------|-----------|
| **Conversion Rate** (visit → order) | > 3.5% | Funnel analytics |
| **Average Order Value (AOV)** | > 150 TMT | Orders analytics |
| **Customer Retention (D30)** | > 40% | Cohort analysis |
| **Delivery On-Time %** | > 95% | Logistics analytics |
| **Customer Satisfaction (CSAT)** | > 4.5/5 | Post-delivery survey |
| **App Crash Rate** | < 0.1% | Firebase Crashlytics |
| **API Latency (p95)** | < 500ms | Prometheus/Grafana |
| **Payment Success Rate** | > 98% | Payment gateway metrics |

---

## 💡 ПРОДВИНУТЫЕ ИДЕИ ДЛЯ ДИФФЕРЕНЦИАЦИИ

### 1. **Smart Cart** - AI-предложения в корзине
- "Добавьте X для бесплатной доставки"
- "Часто покупают вместе с Y"
- "У вас есть промокод на Z%"

### 2. **Dynamic Delivery Slots** - ML-based slot pricing
- Дешевле в непик, дороже в пик
- Предлагать оптимальные слоты

### 3. **Subscription Commerce** - Регулярные заказы
- "Каждый понедельник: кофе + круассан"
- Автоматическое списание, управление пропусками

### 4. **Social Features** - Отзывы друзей, общие корзины
- "Ваш друг Иван заказывал здесь"
- Совместный заказ для офиса (один платит, все добавляют)

### 5. **Sustainability** - Углеродный след, эко-упаковка
- Показывать CO2 экономию при самовывозе
- Бонусы за возврат упаковки

### 6. **Voice/Chat Commerce** - Telegram/WhatsApp боты
- Заказ через чат-бота
- Уведомления в мессенджерах

---

## 📋 ЧЕКЛИСТ MVP ДЛЯ ЗАПУСКА (Minimum Lovable Product)

### Must Have (Launch Blockers):
- [ ] OTP Auth + Session management
- [ ] Catalog browse (businesses, products, categories)
- [ ] Search with filters
- [ ] Cart persistence (local + server sync)
- [ ] Multi-business checkout (existing)
- [ ] Order history + details
- [ ] Real-time delivery tracking (WebSocket)
- [ ] COD + Wallet payments
- [ ] Push notifications (order updates)
- [ ] Addresses management
- [ ] Basic profile (name, phone, avatar)
- [ ] Language selector (TK/RU/EN)
- [ ] Error handling + offline support

### Should Have (Week 2-4 post-launch):
- [ ] Card payments (Stripe + Local)
- [ ] Promo codes
- [ ] Reviews/ratings
- [ ] Referral program
- [ ] Loyalty points (basic)
- [ ] Reorder button
- [ ] Scheduled delivery
- [ ] Favorite businesses/products

### Nice to Have (Month 2-3):
- [ ] Full loyalty tiers + cashback
- [ ] ML recommendations
- [ ] Group orders
- [ ] Subscription orders
- [ ] Gift cards
- [ ] In-app chat support
- [ ] Advanced analytics dashboard

---

## 🏁 ЗАКЛЮЧЕНИЕ

**Caravan имеет исключительно сильную основу** для Customer Marketplace:
- ✅ Mature checkout engine с multi-business и FX
- ✅ Полная интеграция доставки (WebSocket, Webhooks, ML routing)
- ✅ Готовый Logistics Business (fleet, drivers, settlements, analytics)
- ✅ Multi-currency, Subscriptions, Notifications, Reviews

**Главные пробелы для Customer App:**
1. **Cart Persistence** (модель + API)
2. **Catalog/ Search API** (фасад над существующими моделями)
3. **Wallet & Payments** (интеграция шлюзов)
4. **Loyalty & Referral** (новые модели)
5. **Real-time Tracking UI** (WebSocket consumer)
6. **ML Recommendations** (переиспользовать business_logistic)

**Рекомендация**: Начать с Фазы 0-1 (4-5 недель) для MVP, затем итеративно добавлять платежи, лояльность, ML. Архитектура позволяет масштабироваться без рефакторинга.

---

## 📞 ПОДДЕРЖКА И РЕСУРСЫ

- **Architecture Wiki**: https://wiki.caravan.tm/customer-app
- **API Docs (OpenAPI)**: https://docs.caravan.tm/customer-api
- **Integration Examples**: https://github.com/caravan/customer-integration-examples
- **Telegram Dev Chat**: @caravan_dev
- **Email**: customer-api@caravan.tm

---

> **Важно**: Этот документ является живым - обновляется по мере развития проекта. Все архитектурные решения должны согласовываться с Tech Lead и документироваться в ADR (Architecture Decision Records).