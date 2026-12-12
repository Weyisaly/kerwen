# 📦 ЛОГИСТИЧЕСКИЙ БИЗНЕС ПРОЕКТ - ПРОДВИНУТАЯ СИСТЕМА

---

## 📋 ТЕКУЩЕЕ СОСТОЯНИЕ

### ✅ УЖЕ ЕСТЬ (Общая Инфраструктура)

| Model | Назначение | Расположение |
|-------|------------|--------------|
| `DeliveryZone` | Геофенсы: полигоны, радиус, улицы/районы/населенные пункты | `business_logistic/pkg/models/delivery/` |
| `DeliveryRate` | Движок ценообразования: базовый, вес, расстояние, ночь, подъезд, упаковка, тиры, bidirectional | `business_logistic/pkg/models/delivery/` |
| `DeliveryCall` | Жизненный цикл заказа: available→active→in_transit→completed/failed/cancelled | `business_logistic/pkg/models/delivery/` |
| `ZoneLinks` | Отношения Origin↔Destination зон | `business_logistic/pkg/models/delivery/` |
| `RateRepository` | Поиск тарифов с fallback логикой | `business_logistic/pkg/models/delivery/` |

### ⚠️ ОТСУТСТВУЕТ: Хендлеры для Логистического Бизнеса
Сервис `business_logistic` имеет только базовые auth хендлеры - **НЕТ vendor-панели эндпоинтов** для управления операциями логистических бизнесов.

---

## 🚀 РЕКОМЕНДУЕМЫЕ НОВЫЕ МОДЕЛИ (Advanced Logistic Business)

| Model | Причина |
|-------|---------|
| **`LogisticsVehicle`** | Учёт автопарка: тип, грузоподъёмность (кг/м³), номер, GPS трекер, страховка, ТО |
| **`DriverShift`** | Управление сменами: время начала/конца, назначенный ТС, зона, перерывы, сверхурочные |
| **`DeliveryRoute`** | Оптимизированные маршруты: упорядоченные остановки, полилайн, длительность, расстояние |
| **`DeliveryProof`** | Доказательства доставки: фото (забор/доставка), подпись, OTP, штрих-код, время, GPS |
| **`LogisticsSettlement`** | Авто-расчёты: период, заработок водителей, комиссия платформы, наличные, корректировки |
| **`VehicleMaintenance`** | Журнал ТО: вид работ, пробег, стоимость, следующая дата, поставщик, документы |
| **`LogisticsPricingRule`** | Динамическое ценообразование: surge множители, праздничные тарифы, объёмные скидки, tiers клиентов |
| **`DeliveryZoneCoverage`** | Назначение Водитель↔Зона: основной/резерв, лимиты одновременных заказов, график доступности |

---

## 🌐 API ЭНДПОИНТЫ (Vendor Panel - `/vendor/`)

### 1. Управление Автопарком (`/vendor/fleet/`)
```
GET    /vehicles                    # Список ТС с фильтрами
POST   /vehicles                    # Регистрация нового ТС
GET    /vehicles/:id                # Детали ТС + история ТО
PUT    /vehicles/:id                # Обновление данных ТС
DELETE /vehicles/:id                # Списание ТС
POST   /vehicles/:id/maintenance    # Запись ТО
GET    /vehicles/:id/maintenance    # План ТО
GET    /vehicles/:id/location       # Real-time GPS локация
POST   /vehicles/:id/location       # Обновление GPS (от трекера)
```

### 2. Управление Водителями (`/vendor/drivers/`)
```
GET    /drivers                     # Список водителей
POST   /drivers                     # Онбординг (документы, права, проверка)
GET    /drivers/:id                 # Профиль + статистика
PUT    /drivers/:id                 # Обновление данных
POST   /drivers/:id/shifts          # Создание смены
GET    /drivers/:id/shifts          # Расписание смен
PUT    /drivers/:id/shifts/:shiftId # Обновление смены
POST   /drivers/:id/shifts/:shiftId/start # Начало смены
POST   /drivers/:id/shifts/:shiftId/end   # Конец смены
GET    /drivers/:id/earnings        # Разбивка заработка
GET    /drivers/:id/performance     # KPI: % в срок, рейтинги, выполнено/провалено
```

### 3. Оптимизация Маршрутов (`/vendor/routes/`)
```
GET    /routes                      # Список маршрутов
POST   /routes/optimize             # Авто-оптимизация: вход=заказы → выход=оптимальный маршрут
POST   /routes                      # Ручной маршрут
GET    /routes/:id                  # Детали: остановки, полилайн, ETA
PUT    /routes/:id                  # Обновление маршрута
POST   /routes/:id/assign           # Назначить водителя + ТС
POST   /routes/:id/start            # Начало выполнения
GET    /routes/:id/tracking         # Real-time трекинг
POST   /routes/:id/complete         # Завершение маршрута
```

### 4. Операции Доставки (`/vendor/deliveries/`)
```
GET    /deliveries                  # Список (фильтры: статус, дата, водитель, зона)
POST   /deliveries                  # Создание заказа (ручное)
GET    /deliveries/:id              # Детали заказа + доказательства
PUT    /deliveries/:id              # Обновление
POST   /deliveries/:id/assign       # Назначить водителю
POST   /deliveries/:id/pickup       # Отметка забора (с доказательством)
POST   /deliveries/:id/deliver      # Отметка доставки (фото, подпись, OTP)
POST   /deliveries/:id/fail         # Отметка провала (с причиной)
POST   /deliveries/:id/cancel       # Отмена
GET    /deliveries/:id/tracking     # Live трекинг
GET    /deliveries/bulk-create      # Массовый импорт (CSV/Excel)
```

### 5. Доказательства Доставки (`/vendor/proofs/`)
```
GET    /proofs/:deliveryId          # Все доказательства для заказа
POST   /proofs                      # Загрузка доказательства (фото, подпись, OTP, баркод)
GET    /proofs/:id                  # Детали доказательства
DELETE /proofs/:id                  # Удаление (только админ)
```

### 6. Расчёты и Выплаты (`/vendor/settlements/`)
```
GET    /settlements                 # Список расчётных периодов
POST   /settlements/generate        # Автогенерация за период
GET    /settlements/:id             # Детали (разбивка по водителям)
POST   /settlements/:id/approve     # Утверждение к выплате
POST   /settlements/:id/payout      # Инициировать выплату
GET    /settlements/driver/:driverId # Водительские расчёты
```

### 7. Зоны и Ценообразование (`/vendor/zones/`, `/vendor/pricing/`)
```
GET    /zones                       # Назначенные зоны
POST   /zones                       # Запрос покрытия зоны
GET    /pricing/rules               # Правила динамического ценообразования
POST   /pricing/rules               # Создание правила (surge, праздники, объёмные скидки)
PUT    /pricing/rules/:id           # Обновление правила
DELETE /pricing/rules/:id           # Удаление правила
POST   /pricing/calculate           # Тестовый расчёт цены
```

### 8. Аналитика и Отчёты (`/vendor/analytics/`)
```
GET    /analytics/overview          # KPI дашборд
GET    /analytics/deliveries        # Объём, % успеха, среднее время
GET    /analytics/drivers           # Рейтинг водителей
GET    /analytics/vehicles          # Утилизация ТС, затраты на ТО
GET    /analytics/zones             # Теплокарта зон, прогноз спроса
GET    /analytics/financial         # Выручка, комиссия, выплаты
GET    /analytics/reports/daily     # Ежедневный отчёт
GET    /analytics/reports/weekly    # Недельные тренды
GET    /analytics/reports/monthly   # Месячный бизнес-ревью
```

### 9. Управление Клиентами (`/vendor/customers/`)
```
GET    /customers                   # B2B клиенты
POST   /customers                   # Добавление корпоративного клиента
GET    /customers/:id               # Профиль + история доставок
PUT    /customers/:id               # Обновление
GET    /customers/:id/contracts     # Договоры сервиса
POST   /customers/:id/contracts     # Создание договора
GET    /customers/:id/invoices      # Счета-фактуры
```

### 10. Webhooks и Интеграции (`/vendor/webhooks/`)
```
GET    /webhooks                    # Зарегистрированные webhooks
POST   /webhooks                    # Регистрация (статус доставки, доказательство, расчёт)
PUT    /webhooks/:id                # Обновление
DELETE /webhooks/:id                # Удаление
GET    /webhooks/:id/logs           # Логи доставок
```

---

## 🏗️ НОВЫЕ МОДЕЛИ (Код + Обоснование)

### 1. `LogisticsVehicle` - Основной актив автопарка
```go
type LogisticsVehicle struct {
    gorm.Model
    BusinessID        uint
    Plate             string `gorm:"uniqueIndex"`    // Госномер
    Type              string // VAN, TRUCK, MOTORCYCLE, BICYCLE, ELECTRIC_VAN
    CapacityKg        float64
    CapacityM3        float64
    GPSDeviceID       string
    InsuranceExpiry   *time.Time
    LastMaintenance   *time.Time
    NextMaintenanceDue *time.Time
    Status            string // ACTIVE, MAINTENANCE, RETIRED
    CurrentDriverID   *uint
    CurrentZoneID     *uint
}
```
**Зачем**: Учёт активов, планирование вместимости, соблюдение ТО, real-time диспетчеризация.

### 2. `DriverShift` - Планирование рабочего времени
```go
type DriverShift struct {
    gorm.Model
    BusinessID           uint
    DriverID             uint
    VehicleID            *uint
    ZoneID               *uint
    StartTime            time.Time
    EndTime              time.Time
    BreakMinutes         int
    Status               string // SCHEDULED, ACTIVE, COMPLETED, MISSED
    AssignedDeliveries   int
    CompletedDeliveries  int
    OvertimeMinutes      int
}
```
**Зачем**: ТК РФ/ТМ, планирование мощностей, сменная сдача, учёт сверхурочных.

### 3. `DeliveryRoute` - Оптимизация маршрутов
```go
type DeliveryRoute struct {
    gorm.Model
    BusinessID           uint
    DriverID             *uint
    VehicleID            *uint
    Name                 string
    Stops                []RouteStop `gorm:"type:jsonb"`
    Polyline             string `gorm:"type:text"` // Encoded polyline
    TotalDistanceKm      float64
    EstimatedDurationMin int
    Status               string // PLANNED, ACTIVE, COMPLETED
    StartedAt            *time.Time
    CompletedAt          *time.Time
}
type RouteStop struct {
    OrderID  uint
    Sequence int
    Address  string
    Lat, Lng float64
    ETA      time.Time
    Status   string // PENDING, ARRIVED, COMPLETED, SKIPPED
}
```
**Зачем**: Мульти-стоп оптимизация, real-time трекинг, ETA прогнозы, доказательство последовательности.

### 4. `DeliveryProof` - Юридическое доказательство
```go
type DeliveryProof struct {
    gorm.Model
    DeliveryCallID uint
    Type           string // PICKUP_PHOTO, DROPOFF_PHOTO, SIGNATURE, OTP, BARCODE, CUSTOMER_SELFIE
    URL            string
    Latitude       float64
    Longitude      float64
    CapturedAt     time.Time
    CapturedBy     string // DRIVER, CUSTOMER, SYSTEM
    Verified       bool
    Metadata       datatypes.JSONType[map[string]any] // OTP код, значение баркода
}
```
**Зачем**: Юридическое доказательство, автоверификация, разрешение споров, доверие клиентов.

### 5. `LogisticsSettlement` - Финансовая автоматизация
```go
type LogisticsSettlement struct {
    gorm.Model
    BusinessID            uint
    DriverID              uint
    PeriodStart           time.Time
    PeriodEnd             time.Time
    TotalDeliveries       int
    CompletedDeliveries   int
    GrossEarnings         float64
    PlatformCommission    float64
    CashCollected         float64
    Adjustments           float64 // Бонусы, штрафы, чаевые
    NetPayout             float64
    Status                string // DRAFT, APPROVED, PAID, DISPUTED
    ApprovedBy            *uint
    ApprovedAt            *time.Time
    PaidAt                *time.Time
}
```
**Зачем**: Автоматизация зарплат, прозрачность, аудиторский след, управление спорами.

### 6. `VehicleMaintenance` - ТО и затраты
```go
type VehicleMaintenance struct {
    gorm.Model
    VehicleID        uint
    Type             string // SERVICE, REPAIR, INSPECTION, TYRE_CHANGE, OIL_CHANGE
    Mileage          int
    Cost             float64
    Vendor           string
    Description      string
    Documents        []string `gorm:"type:jsonb"` // Чеки, накладные
    NextDueMileage   int
    NextDueDate      *time.Time
    Status           string // PENDING, COMPLETED, OVERDUE
}
```
**Зачем**: Регуляторный compliance, учёт затрат, предиктивное ТО, остаточная стоимость.

### 7. `LogisticsPricingRule` - Динамическое ценообразование
```go
type LogisticsPricingRule struct {
    gorm.Model
    BusinessID   uint
    Name         string
    Type         string // SURGE, HOLIDAY, VOLUME_DISCOUNT, LOYALTY, TIME_WINDOW
    Conditions   datatypes.JSONType[map[string]any] // Зона, время, вес, tier клиента
    Multiplier   float64 // 1.0 = база, 1.5 = +50% surge
    FixedAmount  float64 // Плоская надбавка
    Priority     int
    ValidFrom    *time.Time
    ValidTo      *time.Time
    IsActive     bool
}
```
**Зачем**: Оптимизация выручки, конкурентное ценообразование, автоуправление тарифами.

### 8. `DeliveryZoneCoverage` - Назначение водителей на зоны
```go
type DeliveryZoneCoverage struct {
    gorm.Model
    BusinessID                   uint
    DriverID                     uint
    ZoneID                       uint
    Role                         string // PRIMARY, BACKUP, ON_DEMAND
    MaxConcurrentDeliveries      int
    AvailabilitySchedule         datatypes.JSONType[WeeklySchedule] // День/время доступности
    IsActive                     bool
}
type WeeklySchedule map[string]DaySchedule // "monday": {start: "08:00", end: "20:00"}
type DaySchedule struct { Start, End string; Enabled bool }
```
**Зачем**: Оптимизация диспетчеризации, балансировка нагрузки, соблюдение SLA.

---

## ⏳ ПРИОРИТЕТЫ РЕАЛИЗАЦИИ

| Фаза | Компоненты | Трудозатраты |
|------|------------|--------------|
| **Фаза 1** (Core) | Автопарк, Водители, Доставки, Доказательства, Базовые расчёты | ~3-4 недели |
| **Фаза 2** (Оптимизация) | Маршруты, Покрытие зон, Динамическое ценообразование | ~2-3 недели |
| **Фаза 3** (Аналитика) | Дашборд, Отчёты, KPI, Прогнозирование | ~2 недели |
| **Фаза 4** (Advanced) | ТО, Портал клиента, Webhooks, Mobile API | ~2-3 недели |

---

## 🏛️ АРХИТЕКТУРНЫЕ РЕШЕНИЯ

1. **Использовать существующий `DeliveryCall`** - Не дублировать; расширить связью с `DeliveryProof`
2. **Использовать движок `DeliveryRate`** - Добавить `LogisticsPricingRule` как наложение
3. **Переиспользовать `DeliveryZone`** - Добавить `DeliveryZoneCoverage` для назначения водителей
4. **Отдельная `business_logistic` vendor панель** - Отдельно от cafe/pharmacy; логистические workflows
5. **Real-time через WebSocket** - Уже есть WS инфраструктура в auth пакете
6. **Mobile-first driver app** - Отдельный `delivery_agent` сервис уже существует

---

## 📁 СТРУКТУРА ФАЙЛОВ

```
business_logistic/
├── internal/
│   ├── handlers/
│   │   ├── logistic_fleet.go           # Автопарк
│   │   ├── logistic_drivers.go         # Водители
│   │   ├── logistic_routes.go          # Маршруты
│   │   ├── logistic_deliveries.go      # Доставки
│   │   ├── logistic_proofs.go          # Доказательства
│   │   ├── logistic_settlements.go     # Расчёты
│   │   ├── logistic_zones.go           # Зоны
│   │   ├── logistic_pricing.go         # Ценообразование
│   │   ├── logistic_analytics.go       # Аналитика
│   │   ├── logistic_customers.go       # Клиенты
│   │   └── logistic_webhooks.go        # Webhooks
│   └── router/
│       └── router.go                   # Все маршруты
├── pkg/
│   └── models/
│       └── logistics/
│           ├── vehicle.go              # LogisticsVehicle
│           ├── driver_shift.go         # DriverShift
│           ├── delivery_route.go       # DeliveryRoute
│           ├── delivery_proof.go       # DeliveryProof
│           ├── settlement.go           # LogisticsSettlement
│           ├── maintenance.go          # VehicleMaintenance
│           ├── pricing_rule.go         # LogisticsPricingRule
│           └── zone_coverage.go        # DeliveryZoneCoverage
└── go.mod
```

---

## 🚀 НАЧАЛО РАБОТЫ

```bash
# 1. Создать модели
cd business_logistic/pkg/models/logistics
# Каждый файл модели

# 2. Создать хендлеры
cd business_logistic/internal/handlers
# Хендлеры Фазы 1

# 3. Обновить роутер
# business_logistic/internal/router/router.go

# 4. Миграции
go run github.com/golang-migrate/migrate/v4/cmd/migrate create -ext sql -dir migrations create_logistics_models

# 5. Сборка и тест
cd business_logistic && go build ./...
```

---

## 📞 ПОДДЕРЖКА

- **Telegram**: @caravan_support
- **Email**: logistic@caravan.tm
- **Wiki**: https://wiki.caravan.tm/logistic-business

---

> **Важно**: Этот логистический модуль наследует проверенные паттерны из `business_cafe` и `business_pharmacy`, но расширяет их логистико-специфичной функциональностью (автопарк, маршрутизация, динамическое ценообразование, авторасчёты). Существующая инфраструктура (`DeliveryZone`, `DeliveryRate`, `DeliveryCall`) используется на 100%.