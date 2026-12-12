# Caravan Business — Tablet dizaýny

## Umumy
- **Ulanyjylar:** Işgär (POS, aşhana)
- **Giňlik:** 768–1199px

## Gurluş
```
Gapdal zolak 72px | Haryt tory | Sebet 320px
Dik tutulanda: sebet aşaky panel bolýar
```

## Nawigasiýa
```
POS, Aşhana, Stollar, Smena
```

## Platforma düzgünleri
- Ilki kese ýagdaý üçin taslanýar.
- Ýygy işler iň köp 2 basyşda.
- Aşhana teksti uzakdan okalýar.
- Täze sargytda ses we wizual signal bolýar.

## Esasy ekranlar
- POS: kategoriýalar, harytlar, sebet, töleg
- Aşhana: Garaşýar, Taýýarlanýar, Taýýar sütünleri
- Stollar: statusly stol shemasy
- Smena: işe başlamak, gutarmak, kassa

## Reňkler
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

## Tipografiýa (px)
Noto Sans

| Stil | Ölçeg |
|---|---|
| `display` | 32 |
| `h1` | 26 |
| `h2` | 20 |
| `body` | 16 |
| `caption` | 13 |

## Tor we basyş meýdany
| Sütün | Gyra | Basyş |
|---|---|---|
| 8 | 24 | 48 (POS: 56) |

## Sargyt statuslary
| API | Tekst | Token |
|---|---|---|
| `PENDING` | Garaşýar | `warning` |
| `CONFIRMED` | Tassyklandy | `info` |
| `PREPARING` | Taýýarlanýar | `warning` |
| `READY_FOR_PICKUP` | Taýýar | `primary` |
| `OUT_FOR_DELIVERY` | Ýolda | `info` |
| `DELIVERED` | Gowşuryldy | `success` |
| `COMPLETED` | Tamamlandy | `text-muted` |

## Ekran ýagdaýlary
| Ýagdaý | Görkeziliş |
|---|---|
| Ýüklenýär | Gurluşa meňzeş skeleton |
| Boş | «Entek haryt ýok» + «Haryt goş» |
| Ýalňyşlyk | «Sargytlar ýüklenmedi» + «Gaýtadan synanyş» |
| Internetsiz | «Internet ýok. Saklanan maglumat görkezilýär.» |
| Rugsat ýok | «Size rugsat berilmedi» |

## Elýeterlilik we ýerlileşdirme
- Tekst kontrasty azyndan 4.5:1.
- Status nyşan, tekst we reňk bilen görkezilýär.
- prefers-reduced-motion hasaba alynýar.
- Baha formaty: 1 250,00 TMT
