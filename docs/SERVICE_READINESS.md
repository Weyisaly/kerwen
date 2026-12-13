# Незавершённые сервисы и план работ

## Назначение и статус

Этот документ фиксирует найденные незавершённые области Caravan Backend и практический план доведения до выпуска. Это статический аудит кода, а не гарантия production readiness. Сборки выполняются по модулям; тесты в рамках этой работы не запускались.

**Customer payment gateway сейчас намеренно не интегрируется.** Создание/подтверждение платежей, wallet top-up, refunds и чаевые отвечают кодом 501 до выбора provider и появления подтверждённых callback/webhook flows. Mock-ответы нельзя выдавать клиенту как факт списания.

## Сервисы и незавершённые области

| Модуль | Что уже есть | Что осталось | Рекомендация |
|---|---|---|---|
| `customer` | Каталог, checkout, заказы, wallet, tracking, loyalty, уведомления | Customer payments/refunds отложены; webhook signature/replay/idempotency; обработка отмены с доставкой/остатками; push provider; loyalty redemption; чаевые; генерация рекомендаций; часть realtime tracking | Не включать mock payment flows. Завершить бесплатные пользовательские сценарии независимо, а денежные — отдельным этапом после решения по provider. |
| `business_logistic` | CRUD доставки/зон/водителей/парка, тарифы, аналитика и settlements; auto zone detection; driver/vehicle assignment validation; nearest-neighbor geodesic route estimate | Road-aware маршрут/ETA; realtime zone filtering; payout provider; ML/forecast placeholders; нет источника для ряда fleet метрик (maintenance cost, speed/utilization) | Подключить road-routing provider, если нужен маршрут по дорогам. Добавить источники данных для отсутствующих метрик, не возвращать выдуманные числа. Settlement не переводить в PAID без подтверждения payout. |
| `business_cafe` | Профиль, меню, заказы, сотрудники, финансы; расчёт доставки теперь использует зоны и тарифы | Runtime-валидация конфигураций/согласованность quote с заказом, тестовое покрытие | Проверить цены на границах диапазонов, валюту, радиус и отсутствие тарифа. |
| `business_pharmacy` | Аптечные операции; общий калькулятор доставки; включён в Makefile и Linux verify | Сквозные prescription/expiry/return ограничения; coverage в deployment/security pipeline | Подтвердить prescription rules на каждом канале заказа; прогнать отдельные migration и release проверки. |
| `business` | Основной кабинет; работающий cron admin, cleanup/archive уведомлений и reorder alerts | Автоматическое создание supplier PO не реализовано: отсутствует полноценная модель и согласованный lifecycle заказа поставщику | Сначала определить supplier PO модель, статусы, резервы и audit, затем автоматизировать предложения. |
| `business_api_key` | Storefront каталога бизнеса и публичных данных по API key; персональные cart/order остаются за customer JWT | Нужна проверка изоляции tenant, ротации ключей, квот и CORS/origin политики | Считать ключ браузера публичным; ограничить scope/origin/rate и проверить межбизнесовый доступ. |
| `delivery_agent` | Курьерские задачи, статусы, локация и earnings; добавлены модели tracking/earnings/payout | Выверка ledger и payout lifecycle; offline/retry; доступ только к назначенным доставкам | Сверить начисления с завершёнными delivery calls; добавить негативные сценарии доступа и повторов. |
| `admin` | RBAC API и административные workflow | Действия без тестов на permission matrix и защиту секретов | Проверить deny-by-default и матрицу ролей для опасных операций. |
| `shared` | Общая БД, модели, middleware и delivery integration | Analytics retention/LTV/report execution; experiment targeting; promo/cart validation; group order discount; gift-card notifications; subscription cron parsing; некоторые ML mocks | Для каждого TODO зафиксировать владельца и контракт. Не подменять работу mocks; закрывать функции вместе с правилами, схемой и тестами. |

## Приоритетные незавершённые задачи

### P0 — корректность и безопасность

1. Убрать неоднозначность mock payment: отвечать явным «не настроено» и не отмечать заказ/wallet как оплаченный. Gateway customer пока не подключать.
2. Проверять webhook подпись, timestamp/replay и идемпотентность до включения любой обработки финансовых событий.
3. Сделать отмену заказа транзакционной: допустимые статусы, история, delivery call, фактически зарезервированный stock. Не делать refund до появления provider.
4. Добавить tenant/RBAC negative tests для `business_api_key`, `admin`, `business` и `delivery_agent`.
5. Проверить миграционный порядок новых shared моделей в каждом сервисе и безопасный rollback.

### P1 — логистика и основные операции

1. NEAREST_NEIGHBOR теперь строит упорядоченный stops list и геодезическую оценку при предположении скорости 30 км/ч; это не дорожный маршрут или ETA. Для road-aware результата подключить provider и отделить его контракт/ошибки.
2. Применить зональную фильтрацию к realtime feeds и проверить авторизацию подписчика.
3. Добавить историю обслуживания/топлива и корректные данные использования транспорта; отсутствующие метрики помечать `null`.
4. Подключить payout provider с идемпотентным reference/reconciliation, только затем разрешить `PAID`.
5. Определить supplier purchase order model до создания автоматических PO из reorder alerts.

### P2 — функции расширения

1. Analytics/reporting/experiments и ML: сначала определить входные данные, правила, owner и измеряемое качество.
2. Customer recommendations, loyalty, push, tracking subscription: завершить реальные persistence/provider workflows и retry semantics.
3. Promo/cart/group discounts/gift-card/subscription cron: зафиксировать бизнес-правила, затем внедрить атомарные операции.
4. Добавить OpenAPI контракты, deployment readiness/liveness, rate limits, секрет-хранилище, метрики, backup и recovery-проверку.

## Примечания к текущим изменениям

- Расчёт доставки кафе/аптеки перенесён на общий калькулятор тарифа и зон.
- Логистическая доставка получает origin/destination zones по координатам.
- Route optimizer исполняет NEAREST_NEIGHBOR, проверяет доступность и координаты доставок, учитывает лимиты расстояния/веса/длительности и маркирует результат как geodesic estimate. Неподдерживаемые алгоритмы отклоняются.
- Vehicle delivery stats агрегируются по `vehicle_id`; метрики без источника возвращаются как `null`.
- Водитель назначается только при найденной активной записи того же бизнеса.
- Settlement payout без провайдера не помечается как оплаченный.
- Запрос payout курьера резервирует весь доступный ledger в состоянии `pending_payout`; отмена возвращает резерв. Частичное снятие требует отдельной модели allocations.
- Push test, customer recommendation refresh, reward redemption и live-tracking subscriptions теперь отвечают явной ошибкой «не настроено», не создавая видимость успешного выполнения.
- Customer cancellation транзакционно возвращает stock, отменяет ещё доступный delivery call и записывает customer в статусную историю; оплаченный заказ блокируется до появления refund provider. Customer order reviews сохраняются с проверкой состава заказа и обновляют рейтинги.
- Создание/подтверждение customer payment intents, wallet top-ups и refunds сейчас явно отключено, чтобы mock-платёж не мог зачесть баланс или пометить заказ оплаченным.
- Customer payment integration намеренно исключена из текущей работы.

## Критерий готовности

Для каждого маршрута должны быть определены auth/scope, бизнес-правила, ошибки и side effects. Критические денежные, складские и tenant операции требуют транзакционных integration tests, а сборки, migrations, CI, deployment и rollback должны быть проверены в целевом окружении. До этого общий статус проекта: **готовность к production не подтверждена**.
