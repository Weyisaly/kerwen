package location

import (
	"caravan/shared/pkg/cache"
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

const (
	fxCacheKey = "fx:rates:v1"
	fxCacheTTL = 3 * time.Minute
)

var (
	// ErrCurrencyInactive is returned when a referenced currency does not exist or is inactive.
	ErrCurrencyInactive = errors.New("currency not found or inactive")
	// ErrRateNotFound is returned when no direct, inverse, or 2-hop pivot rate exists.
	ErrRateNotFound = errors.New("exchange rate not found")
)

// ConversionResult holds the outcome of a rate lookup or currency conversion.
type ConversionResult struct {
	Amount   float64   `json:"amount"`     // converted, rounded to target DecimalPlaces
	Raw      float64   `json:"raw"`        // unrounded converted amount
	From     string    `json:"from"`       // source ISO 4217 code
	To       string    `json:"to"`         // target ISO 4217 code
	Rate     float64   `json:"rate"`       // effective rate applied (From -> To)
	Path     []string  `json:"path"`       // e.g. ["USD","TMT"] or ["EUR","USD","TMT"]
	Inverse  bool      `json:"inverse"`    // true if any hop used an inverse pair
	Stale    bool      `json:"stale"`      // true if any used rate is older than FX_MAX_AGE
	RateAsOf time.Time `json:"rate_as_of"` // updated_at of the oldest rate used
}

type fxSnapshot struct {
	Currencies map[string]int          `json:"currencies"` // code -> decimal_places (active only)
	Rates      map[string]fxRateRecord `json:"rates"`      // "FROM:TO" -> record
}

type fxRateRecord struct {
	Rate      float64   `json:"rate"`
	UpdatedAt time.Time `json:"updated_at"`
}

var (
	fxMemMu       sync.RWMutex
	fxMemSnapshot *fxSnapshot
	fxMemExpires  time.Time
)

// InvalidateFXCache clears both the Redis FX rate cache and the local fallback cache.
func InvalidateFXCache() {
	fxMemMu.Lock()
	fxMemSnapshot = nil
	fxMemExpires = time.Time{}
	fxMemMu.Unlock()

	cache.InvalidateKeys(context.Background(), fxCacheKey)
}

func fxMaxAge() time.Duration {
	raw := strings.TrimSpace(os.Getenv("FX_MAX_AGE"))
	if raw == "" {
		return 48 * time.Hour
	}
	if d, err := time.ParseDuration(raw); err == nil && d > 0 {
		return d
	}
	if hrs, err := strconv.Atoi(raw); err == nil && hrs > 0 {
		return time.Duration(hrs) * time.Hour
	}
	return 48 * time.Hour
}

func fxPivotCandidates() []string {
	primary := strings.ToUpper(strings.TrimSpace(os.Getenv("BASE_CURRENCY")))
	if primary == "" {
		primary = "TMT"
	}
	if primary == "USD" {
		return []string{"USD"}
	}
	return []string{primary, "USD"}
}

func loadFXSnapshot(ctx context.Context, db *gorm.DB) (fxSnapshot, error) {
	// 1. Try Redis cache (gracefully ignored if Redis is down or data is invalid).
	if snap, ok := cache.GetJSON[fxSnapshot](ctx, fxCacheKey); ok && len(snap.Currencies) > 0 {
		return snap, nil
	}

	// 2. Try in-memory cache when Redis is unavailable.
	now := time.Now().UTC()
	fxMemMu.RLock()
	if fxMemSnapshot != nil && now.Before(fxMemExpires) {
		snap := *fxMemSnapshot
		fxMemMu.RUnlock()
		return snap, nil
	}
	fxMemMu.RUnlock()

	if db == nil {
		return fxSnapshot{}, errors.New("database handle is required")
	}

	// 3. Load active currencies and active rates in two clean queries (no N+1).
	var currencies []Currency
	if err := db.WithContext(ctx).
		Select("code", "decimal_places").
		Where("is_active = ? AND deleted_at IS NULL", true).
		Find(&currencies).Error; err != nil {
		return fxSnapshot{}, err
	}

	var rates []CurrencyRate
	if err := db.WithContext(ctx).
		Select("from_currency", "to_currency", "rate", "updated_at").
		Where("is_active = ? AND deleted_at IS NULL", true).
		Find(&rates).Error; err != nil {
		return fxSnapshot{}, err
	}

	snap := fxSnapshot{
		Currencies: make(map[string]int, len(currencies)),
		Rates:      make(map[string]fxRateRecord, len(rates)),
	}
	for _, c := range currencies {
		snap.Currencies[strings.ToUpper(strings.TrimSpace(c.Code))] = c.DecimalPlaces
	}
	for _, r := range rates {
		if r.Rate <= 0 {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(r.FromCurrency)) + ":" + strings.ToUpper(strings.TrimSpace(r.ToCurrency))
		snap.Rates[key] = fxRateRecord{
			Rate:      r.Rate,
			UpdatedAt: r.UpdatedAt.UTC(),
		}
	}

	fxMemMu.Lock()
	fxMemSnapshot = &snap
	fxMemExpires = now.Add(fxCacheTTL)
	fxMemMu.Unlock()

	cache.SetJSON(ctx, fxCacheKey, snap, fxCacheTTL)
	return snap, nil
}

func resolveHop(snap fxSnapshot, from, to string) (rate float64, inverse bool, asOf time.Time, ok bool) {
	if rec, exists := snap.Rates[from+":"+to]; exists && rec.Rate > 0 {
		return rec.Rate, false, rec.UpdatedAt, true
	}
	if rec, exists := snap.Rates[to+":"+from]; exists && rec.Rate > 0 {
		return invertRate(rec.Rate), true, rec.UpdatedAt, true
	}
	return 0, false, time.Time{}, false
}

// GetRate resolves the exchange rate from -> to using:
// 1. Same currency (rate 1, no DB access)
// 2. Direct active pair
// 3. Inverse active pair (1 / Rate)
// 4. 2-hop triangulation via BASE_CURRENCY (default TMT) or USD
// 5. ErrRateNotFound
func GetRate(ctx context.Context, db *gorm.DB, from, to string) (ConversionResult, error) {
	fromCode := strings.ToUpper(strings.TrimSpace(from))
	toCode := strings.ToUpper(strings.TrimSpace(to))
	if !isAlpha3(fromCode) || !isAlpha3(toCode) {
		return ConversionResult{}, fmt.Errorf("%w: invalid currency code", ErrCurrencyInactive)
	}

	if fromCode == toCode {
		return ConversionResult{
			Amount:   1,
			Raw:      1,
			From:     fromCode,
			To:       toCode,
			Rate:     1,
			Path:     []string{fromCode},
			Inverse:  false,
			Stale:    false,
			RateAsOf: time.Now().UTC(),
		}, nil
	}

	snap, err := loadFXSnapshot(ctx, db)
	if err != nil {
		return ConversionResult{}, err
	}

	if _, ok := snap.Currencies[fromCode]; !ok {
		return ConversionResult{}, fmt.Errorf("%w: %s", ErrCurrencyInactive, fromCode)
	}
	if _, ok := snap.Currencies[toCode]; !ok {
		return ConversionResult{}, fmt.Errorf("%w: %s", ErrCurrencyInactive, toCode)
	}

	maxAge := fxMaxAge()
	now := time.Now().UTC()

	// 2 & 3. Direct or Inverse
	if rate, inv, asOf, ok := resolveHop(snap, fromCode, toCode); ok {
		return ConversionResult{
			Amount:   rate,
			Raw:      rate,
			From:     fromCode,
			To:       toCode,
			Rate:     rate,
			Path:     []string{fromCode, toCode},
			Inverse:  inv,
			Stale:    !asOf.IsZero() && now.Sub(asOf) > maxAge,
			RateAsOf: asOf,
		}, nil
	}

	// 4. Triangulation via pivot (max 2 hops)
	for _, pivot := range fxPivotCandidates() {
		if pivot == fromCode || pivot == toCode {
			continue
		}
		if _, active := snap.Currencies[pivot]; !active {
			continue
		}
		r1, inv1, asOf1, ok1 := resolveHop(snap, fromCode, pivot)
		if !ok1 {
			continue
		}
		r2, inv2, asOf2, ok2 := resolveHop(snap, pivot, toCode)
		if !ok2 {
			continue
		}
		oldest := asOf1
		if asOf2.Before(oldest) {
			oldest = asOf2
		}
		combined := multiplyRate(r1, r2)
		return ConversionResult{
			Amount:   combined,
			Raw:      combined,
			From:     fromCode,
			To:       toCode,
			Rate:     combined,
			Path:     []string{fromCode, pivot, toCode},
			Inverse:  inv1 || inv2,
			Stale:    !oldest.IsZero() && now.Sub(oldest) > maxAge,
			RateAsOf: oldest,
		}, nil
	}

	return ConversionResult{}, fmt.Errorf("%w: %s -> %s", ErrRateNotFound, fromCode, toCode)
}

// Convert converts amount from -> to using GetRate and rounds once at the end
// to the target currency's DecimalPlaces.
func Convert(ctx context.Context, db *gorm.DB, amount float64, from, to string) (ConversionResult, error) {
	if err := validateFiniteNonNegative(amount); err != nil {
		return ConversionResult{}, err
	}

	rateRes, err := GetRate(ctx, db, from, to)
	if err != nil {
		return ConversionResult{}, err
	}

	decimals := 2
	if rateRes.From != rateRes.To {
		if snap, sErr := loadFXSnapshot(ctx, db); sErr == nil {
			if d, ok := snap.Currencies[rateRes.To]; ok {
				decimals = d
			}
		}
	} else if db != nil {
		if snap, sErr := loadFXSnapshot(ctx, db); sErr == nil {
			if d, ok := snap.Currencies[rateRes.To]; ok {
				decimals = d
			}
		}
	}

	raw := multiplyRate(amount, rateRes.Rate)
	rateRes.Raw = raw
	rateRes.Amount = RoundToCurrency(raw, decimals)
	return rateRes, nil
}

// ConvertWithRate is a pure conversion helper for snapshot reuse (orders/refunds).
func ConvertWithRate(amount, rate float64, toDecimals int) float64 {
	return RoundToCurrency(multiplyRate(amount, rate), toDecimals)
}
