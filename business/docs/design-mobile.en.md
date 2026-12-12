# Caravan Business — Mobile Design

## Overview
- **Users:** Courier, business owner
- **Width:** 360–767px

## Layout
```
Header
Content (1 column)
Bottom navigation (4 items)
```

## Navigation
```
Business: Orders, Products, Finance, More
Courier: Offers, Active, Earnings, Profile
```

## Platform rules
- Primary action sits at the bottom, within thumb reach.
- Tables become cards.
- Dialogs become bottom sheets.
- Keep typed data when the network drops.

## Key screens
- Orders: card list with next action
- Courier: map with bottom panel, proof photo
- Products: card list with “Add product” button
- Finance: balance and payout button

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
| `display` | 28 |
| `h1` | 22 |
| `h2` | 18 |
| `body` | 16 |
| `caption` | 12 |

## Grid and touch
| Columns | Margin | Touch |
|---|---|---|
| 4 | 16 | 48 |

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
