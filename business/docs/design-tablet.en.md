# Caravan Business — Tablet Design

## Overview
- **Users:** Employee (POS, kitchen)
- **Width:** 768–1199px

## Layout
```
Rail 72px | Product grid | Cart 320px
Portrait: cart becomes a bottom sheet
```

## Navigation
```
POS, Kitchen, Tables, Shift
```

## Platform rules
- Design for landscape first.
- Frequent actions take at most 2 taps.
- Kitchen text is readable from a distance.
- New orders use sound and a visual signal.

## Key screens
- POS: categories, product grid, cart, payment
- Kitchen: Waiting, Preparing, Ready columns
- Tables: table map with status
- Shift: clock in, clock out, cash drawer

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
| `display` | 32 |
| `h1` | 26 |
| `h2` | 20 |
| `body` | 16 |
| `caption` | 13 |

## Grid and touch
| Columns | Margin | Touch |
|---|---|---|
| 8 | 24 | 48 (POS: 56) |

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
