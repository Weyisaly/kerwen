# Caravan Business — Desktop Design

## Overview
- **Users:** Business, admin
- **Width:** 1200px+

## Layout
```
Sidebar 240px | Table / dashboard | Detail 400px
Below 1440px the detail panel overlays the table
```

## Navigation
```
Business: Orders, Products, Finance, More
Admin: Applications, Businesses, Payouts, Cron
```

## Platform rules
- Full keyboard use with a visible 2px focus ring.
- Sticky table headers, filters and bulk actions.
- Hover never hides the only way to act.
- Confirm destructive actions.

## Key screens
- Dashboard: 4 metrics, sales trend, recent orders
- Products: table with bulk update
- Finance: filterable earnings and payouts
- Admin: application and document review

## Colors
| Token | Light | Dark |
|---|---|---|
| `bg` | `#F6F8F8` | `#101716` |
| `surface` | `#FFFFFF` | `#1A2422` |
| `border` | `#D5DEDC` | `#31403D` |
| `text` | `#17211F` | `#E8EFED` |
| `text-muted` | `#55635F` | `#A3B3AF` |
| `primary` | `#0F6B5C` | `#4FBFA8` |
| `on-primary` | `#FFFFFF` | `#101716` |
| `accent` | `#E0A100` | `#F2BC3D` |
| `success` | `#1E6B34` | `#7DD394` |
| `warning` | `#8A5300` | `#F0B45A` |
| `danger` | `#B3261E` | `#F2857D` |
| `info` | `#1D5A99` | `#85BDF5` |

## Typography (px)
Noto Sans

| Style | Size |
|---|---|
| `display` | 36 |
| `h1` | 28 |
| `h2` | 20 |
| `body` | 14 |
| `caption` | 12 |

## Grid and touch
| Columns | Margin | Touch |
|---|---|---|
| 12 | 32 | 36 |

## Order statuses
| API | Label | Token |
|---|---|---|
| `PENDING` | Pending | `warning` |
| `CONFIRMED` | Confirmed | `info` |
| `PREPARING` | Preparing | `warning` |
| `READY_FOR_PICKUP` | Ready | `primary` |
| `OUT_FOR_DELIVERY` | On the way | `info` |
| `DELIVERED` | Delivered | `success` |
| `COMPLETED` | Completed | `text-muted` |

## Screen states
| State | Display |
|---|---|
| Loading | Skeleton matching the layout |
| Empty | “No products yet” + “Add product” |
| Error | “Could not load orders” + “Try again” |
| Offline | “No internet. Showing saved data.” |
| Forbidden | “You do not have access” |

## Accessibility and localization
- Text contrast at least 4.5:1.
- Status uses icon, text and color.
- Respect prefers-reduced-motion.
- Price format: 1,250.00 TMT
