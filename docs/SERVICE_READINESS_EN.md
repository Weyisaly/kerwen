# Unfinished Services and Completion Plan

## Purpose and status

This document records unfinished areas found in Caravan Backend and a practical plan to complete them. It is a static code audit, not a production-readiness guarantee. Builds are run by module; tests were not run as part of this work.

**Customer payment gateway integration is intentionally deferred.** Payment intent creation/confirmation, wallet top-ups, refunds, and tips return 501 until a provider and verified callback/webhook flows are selected. Mock responses must never be presented as proof of a charge.

## Services and remaining work

| Module | Implemented scope | Remaining work | Recommendation |
|---|---|---|---|
| `customer` | Catalog, checkout, orders, wallet, tracking, loyalty, notifications | Customer payments/refunds deferred; webhook signature/replay/idempotency; cancellation side effects for deliveries/stock; push provider; loyalty redemption; tips; recommendation generation; some realtime tracking | Keep mock payment flows out of production. Complete non-payment customer features independently; handle money flows in a separate phase after provider selection. |
| `business_logistic` | Delivery/zone/driver/fleet CRUD, pricing, analytics and settlements; zone auto-detection; driver/vehicle assignment validation; nearest-neighbor geodesic route estimate | Road-aware routing/ETA; realtime zone filtering; payout provider; ML/forecast placeholders; missing sources for some fleet metrics (maintenance cost, speed/utilization) | Connect a road-routing provider if road routes are required. Add data sources for missing metrics instead of returning invented values. Never mark a settlement PAID without payout confirmation. |
| `business_cafe` | Profile, menu, orders, staff and finance; delivery pricing now uses shared zones and rates | Runtime configuration validation, quote/order consistency, test coverage | Verify price boundaries, currency, radius, and missing-rate behavior. |
| `business_pharmacy` | Pharmacy operations; shared delivery calculator; included in Makefile and Linux verify | End-to-end prescription/expiry/return constraints; deployment/security pipeline coverage | Confirm prescription rules on every order path and run migration/release checks. |
| `business` | Main business console; working cron admin, notification cleanup/archive, and reorder alerts | Automatic supplier PO creation is not implemented: a complete model and lifecycle are missing | Define supplier PO model, states, reservations, and audit trail before automating suggestions. |
| `business_api_key` | Business storefront catalog and public business data by API key; personal cart/orders remain behind customer JWT | Tenant isolation, key rotation, quotas, and CORS/origin policy need verification | Treat browser keys as public; restrict scope/origin/rate and test cross-business access. |
| `delivery_agent` | Courier tasks, statuses, location and earnings; tracking/earnings/payout models added | Ledger and payout reconciliation; offline/retry; access limited to assigned deliveries | Reconcile earnings with completed calls; add negative access and retry scenarios. |
| `admin` | RBAC API and administrative workflows | Dangerous actions lack permission-matrix and secret-handling tests | Verify deny-by-default and role matrix for sensitive operations. |
| `shared` | Common DB, models, middleware and delivery integration | Analytics retention/LTV/report execution; experiment targeting; promo/cart validation; group-order discounts; gift-card notifications; subscription cron parsing; some ML mocks | Assign an owner and contract to each TODO. Do not substitute mocks for behavior; implement alongside business rules, schema, and tests. |

## Prioritized unfinished work

### P0 — correctness and security

1. Remove ambiguity from mock payment flows: respond clearly that payments are unavailable and never mark an order/wallet as paid. Customer gateway integration remains deferred.
2. Verify webhook signatures, timestamps/replay, and idempotency before processing any financial events.
3. Make order cancellation transactional: allowed states, history, delivery call, and only actually reserved stock. Do not refund until a provider exists.
4. Add negative tenant/RBAC tests for `business_api_key`, `admin`, `business`, and `delivery_agent`.
5. Verify migration ordering for new shared models in every service and a safe rollback path.

### P1 — logistics and core operations

1. NEAREST_NEIGHBOR now creates an ordered stop list and geodesic estimate assuming 30 km/h; it is not a road route or road ETA. Connect a provider for road-aware output and define its contract/errors separately.
2. Apply zone filtering to realtime feeds and verify subscriber authorization.
3. Add maintenance/fuel history and real vehicle utilization data; represent unavailable metrics as `null`.
4. Connect a payout provider with idempotent references and reconciliation, then allow `PAID`.
5. Define a supplier purchase-order model before generating automatic POs from reorder alerts.

### P2 — expanded features

1. Analytics/reports/experiments and ML: first define input data, rules, owner, and measurable quality.
2. Customer recommendations, loyalty, push, and tracking subscriptions: complete persistence/provider workflows and retry semantics.
3. Promo/cart/group discounts/gift-card/subscription cron: document business rules, then implement atomic operations.
4. Add OpenAPI contracts, deployment readiness/liveness, rate limits, secret storage, metrics, backups, and recovery checks.

## Notes on current changes

- Cafe/pharmacy delivery pricing now uses the shared rate and zone calculator.
- Logistics deliveries resolve origin/destination zones from coordinates.
- The route optimizer runs NEAREST_NEIGHBOR, validates delivery availability/coordinates, enforces distance/weight/duration limits, and labels the result as a geodesic estimate. Unsupported algorithms fail explicitly.
- Vehicle delivery stats aggregate by `vehicle_id`; metrics without a source are returned as `null`.
- A driver can be assigned only when an active record for the same business is found.
- Settlement payouts without a provider are not marked paid.
- Courier payout requests reserve the full available ledger as `pending_payout`; cancellation releases the reservation. Partial withdrawals need a dedicated allocation model.
- Push test, customer recommendation refresh, reward redemption, and live-tracking subscriptions now return an explicit unavailable error instead of appearing successful.
- Customer cancellation transactionally restores stock, cancels an available delivery call, and records the customer in order history; paid orders are blocked until a refund provider exists. Customer order reviews are persisted after checking order membership and update aggregate ratings.
- Customer payment intents, wallet top-ups, confirmations, and refunds are explicitly disabled so a mock payment cannot credit a wallet or mark an order paid.
- Customer payment integration is intentionally excluded from this work.

## Readiness criteria

Every endpoint needs defined auth/scope, business rules, errors, and side effects. Critical money, inventory, and tenant operations need transactional integration tests; builds, migrations, CI, deployment, and rollback must be verified in the target environment. Until then, overall production readiness is **unverified**.
