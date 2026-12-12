# Caravan Business — Mobile dizaýny

## Umumy
- **Ulanyjylar:** Kurýer, biznes eýesi
- **Giňlik:** 360–767px

## Gurluş
```
Sözbaşy
Mazmun (1 sütün)
Aşaky nawigasiýa (4 bölüm)
```

## Nawigasiýa
```
Biznes: Sargytlar, Harytlar, Maliýe, Ýene
Kurýer: Teklipler, Işjeň, Girdeji, Profil
```

## Platforma düzgünleri
- Esasy düwme aşakda, başam barmak ýetýän ýerde.
- Tablisalar kart görnüşine geçýär.
- Dialoglar aşaky panel bolýar.
- Internet kesilende ýazylan maglumat saklanýar.

## Esasy ekranlar
- Sargytlar: indiki hereketli kart sanawy
- Kurýer: karta, aşaky panel, subut suraty
- Harytlar: kart sanawy we «Haryt goş» düwmesi
- Maliýe: balans we töleg düwmesi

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
| `display` | 28 |
| `h1` | 22 |
| `h2` | 18 |
| `body` | 16 |
| `caption` | 12 |

## Tor we basyş meýdany
| Sütün | Gyra | Basyş |
|---|---|---|
| 4 | 16 | 48 |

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
