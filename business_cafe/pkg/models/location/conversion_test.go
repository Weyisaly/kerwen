package location

import (
	"context"
	"errors"
	"math"
	"sync"
	"testing"
	"time"
)

func setTestFXSnapshot(snap fxSnapshot, ttl time.Duration) {
	fxMemMu.Lock()
	defer fxMemMu.Unlock()
	fxMemSnapshot = &snap
	fxMemExpires = time.Now().UTC().Add(ttl)
}

func TestRoundToCurrency(t *testing.T) {
	tests := []struct {
		name     string
		amount   float64
		decimals int
		want     float64
	}{
		{"0 decimals half-up", 12.5, 0, 13},
		{"0 decimals down", 12.49, 0, 12},
		{"2 decimals half-up", 10.005, 2, 10.01},
		{"2 decimals down", 10.004, 2, 10.00},
		{"3 decimals half-up", 1.2345, 3, 1.235},
		{"large amount", 123456789.125, 2, 123456789.13},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := RoundToCurrency(tc.amount, tc.decimals); got != tc.want {
				t.Fatalf("RoundToCurrency(%v, %d) = %v, want %v", tc.amount, tc.decimals, got, tc.want)
			}
		})
	}
}

func TestCurrencyRateValidate(t *testing.T) {
	tests := []struct {
		name    string
		rate    CurrencyRate
		wantErr bool
	}{
		{"valid", CurrencyRate{FromCurrency: "USD", ToCurrency: "TMT", Rate: 3.5}, false},
		{"same currency", CurrencyRate{FromCurrency: "USD", ToCurrency: "USD", Rate: 1}, true},
		{"zero rate", CurrencyRate{FromCurrency: "USD", ToCurrency: "TMT", Rate: 0}, true},
		{"negative rate", CurrencyRate{FromCurrency: "USD", ToCurrency: "TMT", Rate: -3.5}, true},
		{"NaN rate", CurrencyRate{FromCurrency: "USD", ToCurrency: "TMT", Rate: math.NaN()}, true},
		{"Inf rate", CurrencyRate{FromCurrency: "USD", ToCurrency: "TMT", Rate: math.Inf(1)}, true},
		{"bad code", CurrencyRate{FromCurrency: "US", ToCurrency: "TMT", Rate: 3.5}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.rate.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() err = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}

func TestConvertAndGetRate(t *testing.T) {
	t.Setenv("BASE_CURRENCY", "TMT")
	t.Setenv("FX_MAX_AGE", "48h")

	fresh := time.Now().UTC().Add(-1 * time.Hour)
	staleTime := time.Now().UTC().Add(-72 * time.Hour)

	snap := fxSnapshot{
		Currencies: map[string]int{
			"TMT": 2,
			"USD": 2,
			"EUR": 2,
			"JPY": 0,
			"BHD": 3,
		},
		Rates: map[string]fxRateRecord{
			"USD:TMT": {Rate: 3.5, UpdatedAt: fresh},
			"EUR:TMT": {Rate: 3.85, UpdatedAt: fresh},
			"JPY:USD": {Rate: 0.006667, UpdatedAt: staleTime},
		},
	}
	setTestFXSnapshot(snap, 5*time.Minute)
	t.Cleanup(InvalidateFXCache)

	ctx := context.Background()

	t.Run("same currency requires no DB", func(t *testing.T) {
		res, err := Convert(ctx, nil, 100, "TMT", "TMT")
		if err != nil || res.Rate != 1 || res.Amount != 100 {
			t.Fatalf("got (%+v, %v)", res, err)
		}
	})

	t.Run("direct pair", func(t *testing.T) {
		res, err := Convert(ctx, nil, 10, "USD", "TMT")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Amount != 35 || res.Inverse || res.Stale || len(res.Path) != 2 {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("inverse pair", func(t *testing.T) {
		res, err := Convert(ctx, nil, 35, "TMT", "USD")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Inverse || res.Amount != 10 {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("triangulation via TMT pivot (direct + inverse)", func(t *testing.T) {
		res, err := Convert(ctx, nil, 10, "EUR", "USD")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// 10 EUR * 3.85 = 38.5 TMT / 3.5 = 11.00 USD
		if res.Amount != 11.00 || len(res.Path) != 3 || res.Path[1] != "TMT" || !res.Inverse {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("3 decimal places & stale flag", func(t *testing.T) {
		snapWithBHD := snap
		snapWithBHD.Rates["USD:BHD"] = fxRateRecord{Rate: 0.3765, UpdatedAt: staleTime}
		setTestFXSnapshot(snapWithBHD, 5*time.Minute)

		res, err := Convert(ctx, nil, 10, "USD", "BHD")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Amount != 3.765 || !res.Stale {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("0 decimal places (JPY)", func(t *testing.T) {
		res, err := Convert(ctx, nil, 10, "USD", "JPY")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Amount != 1500 || !res.Stale {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("zero amount allowed", func(t *testing.T) {
		res, err := Convert(ctx, nil, 0, "USD", "TMT")
		if err != nil || res.Amount != 0 {
			t.Fatalf("got (%+v, %v)", res, err)
		}
	})

	t.Run("invalid amounts rejected", func(t *testing.T) {
		for _, bad := range []float64{-1, math.NaN(), math.Inf(1)} {
			if _, err := Convert(ctx, nil, bad, "USD", "TMT"); !errors.Is(err, ErrInvalidAmount) {
				t.Fatalf("expected ErrInvalidAmount for %v, got %v", bad, err)
			}
		}
	})

	t.Run("inactive currency rejected", func(t *testing.T) {
		if _, err := Convert(ctx, nil, 10, "GBP", "TMT"); !errors.Is(err, ErrCurrencyInactive) {
			t.Fatalf("expected ErrCurrencyInactive, got %v", err)
		}
	})

	t.Run("missing rate rejected", func(t *testing.T) {
		snapIsolated := fxSnapshot{
			Currencies: map[string]int{"TMT": 2, "USD": 2, "GBP": 2},
			Rates:      map[string]fxRateRecord{"USD:TMT": {Rate: 3.5, UpdatedAt: fresh}},
		}
		setTestFXSnapshot(snapIsolated, 5*time.Minute)
		if _, err := Convert(ctx, nil, 10, "GBP", "TMT"); !errors.Is(err, ErrRateNotFound) {
			t.Fatalf("expected ErrRateNotFound, got %v", err)
		}
	})

	t.Run("cache fallback works when Redis is down and concurrent calls are safe", func(t *testing.T) {
		setTestFXSnapshot(snap, 5*time.Minute)
		var wg sync.WaitGroup
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res, err := Convert(ctx, nil, 10, "USD", "TMT")
				if err != nil || res.Amount != 35 {
					t.Errorf("concurrent Convert failed: %+v, %v", res, err)
				}
			}()
		}
		wg.Wait()
	})
}

func TestConvertWithRate(t *testing.T) {
	if got := ConvertWithRate(12.34, 3.5, 2); got != 43.19 {
		t.Fatalf("ConvertWithRate = %v, want 43.19", got)
	}
}
