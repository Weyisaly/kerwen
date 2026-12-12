package cron

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"caravan/shared/pkg/models/location"

	"gorm.io/gorm"
)

// JobCurrencyRateRefresh fetches latest FX rates from external API.
var JobCurrencyRateRefresh = &Job{
	Name:     "currency_rate_refresh",
	Interval: 6 * time.Hour,
	Enabled:  true,
	Fn:       runCurrencyRateRefresh,
}

// FXRateResponse is the external API response structure.
// In production, replace with actual provider (e.g., exchangerate.host, fixer.io).
type FXRateResponse struct {
	Base  string             `json:"base"`
	Rates map[string]float64 `json:"rates"`
	Date  string             `json:"date"`
}

func runCurrencyRateRefresh(db *gorm.DB) error {
	// In production, replace with actual API endpoint and API key
	// Example: https://api.exchangerate.host/latest?base=USD&symbols=TMT,EUR,RUB
	url := "https://api.exchangerate.host/latest?base=USD&symbols=TMT,EUR,RUB,CNY"

	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("failed to fetch FX rates: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read FX response: %w", err)
	}

	var fxResp FXRateResponse
	if err := json.Unmarshal(body, &fxResp); err != nil {
		return fmt.Errorf("failed to parse FX response: %w", err)
	}

	if fxResp.Rates == nil || len(fxResp.Rates) == 0 {
		return fmt.Errorf("no rates returned from FX API")
	}

	tx := db.Begin()
	// now := time.Now().UTC()

	for toCurrency, rate := range fxResp.Rates {
		// Only update currencies that exist and are active in our system
		var currency location.Currency
		if err := tx.Where("code = ? AND is_active = ?", toCurrency, true).
			First(&currency).Error; err != nil {
			continue // Skip currencies not in our system
		}

		// USD is base; we need USD->TMT rate
		// If base is not USD, convert appropriately
		fromCurrency := "USD"
		if fxResp.Base != "USD" {
			// Would need cross-rate calculation
			continue
		}

		// Update or create the USD -> toCurrency rate
		var existingRate location.CurrencyRate
		err := tx.Where("from_currency = ? AND to_currency = ?", fromCurrency, toCurrency).
			First(&existingRate).Error

		newRate := location.CurrencyRate{
			FromCurrency: fromCurrency,
			ToCurrency:   toCurrency,
			Rate:         rate,
			IsActive:     true,
			Notes:        "Auto-updated from external FX API",
		}

		if err != nil {
			// Create new
			if err := tx.Create(&newRate).Error; err != nil {
				log.Printf("currency_rate_refresh: failed to create rate %s->%s: %v", fromCurrency, toCurrency, err)
				continue
			}
			log.Printf("currency_rate_refresh: created rate %s->%s = %.6f", fromCurrency, toCurrency, rate)
		} else {
			// Update existing
			existingRate.Rate = rate
			existingRate.Notes = "Auto-updated from external FX API"
			if err := tx.Save(&existingRate).Error; err != nil {
				log.Printf("currency_rate_refresh: failed to update rate %s->%s: %v", fromCurrency, toCurrency, err)
				continue
			}
			log.Printf("currency_rate_refresh: updated rate %s->%s = %.6f", fromCurrency, toCurrency, rate)
		}
	}

	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("currency_rate_refresh: commit failed: %w", err)
	}

	log.Printf("currency_rate_refresh: FX rates refreshed successfully")
	return nil
}
