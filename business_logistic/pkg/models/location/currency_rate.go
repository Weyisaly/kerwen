package location

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"gorm.io/gorm"
)

// CurrencyRate represents admin-managed exchange conversion rates between currency pairs.
// FromCurrency and ToCurrency are ISO 4217 codes that reference the Currency.Code column
// in the currencies table.
type CurrencyRate struct {
	gorm.Model
	// FromCurrency is the source ISO 4217 code (e.g. "USD").
	FromCurrency string    `json:"from_currency" form:"from_currency" gorm:"size:3;not null;index:idx_curr_pair,unique,where:deleted_at IS NULL;index"`
	From         *Currency `json:"from,omitempty"                     gorm:"foreignKey:FromCurrency;references:Code"`
	// ToCurrency is the target ISO 4217 code (e.g. "TMT").
	ToCurrency string    `json:"to_currency" form:"to_currency" gorm:"size:3;not null;index:idx_curr_pair,unique,where:deleted_at IS NULL;index"`
	To         *Currency `json:"to,omitempty"                   gorm:"foreignKey:ToCurrency;references:Code"`
	// Rate is the multiplier: 1 FromCurrency = Rate ToCurrency.
	Rate     float64 `json:"rate"      form:"rate"      gorm:"type:decimal(18,6);not null"`
	IsActive bool    `json:"is_active" form:"is_active" gorm:"default:true;index"`
	Notes    string  `json:"notes,omitempty" form:"notes" gorm:"size:255"`
}

// CurrencyRateHistory records an immutable audit trail whenever a CurrencyRate is created or updated.
type CurrencyRateHistory struct {
	gorm.Model
	CurrencyRateID uint      `json:"currency_rate_id" gorm:"index;not null"`
	FromCurrency   string    `json:"from_currency" gorm:"size:3;not null;index:idx_crh_pair"`
	ToCurrency     string    `json:"to_currency" gorm:"size:3;not null;index:idx_crh_pair"`
	Rate           float64   `json:"rate" gorm:"type:decimal(18,6);not null"`
	IsActive       bool      `json:"is_active" gorm:"default:true"`
	EffectiveAt    time.Time `json:"effective_at" gorm:"index;not null"`
	ChangedBy      *uint     `json:"changed_by,omitempty" gorm:"index"`
	Notes          string    `json:"notes,omitempty" gorm:"size:255"`
}

func isAlpha3(code string) bool {
	if len(code) != 3 {
		return false
	}
	for i := 0; i < 3; i++ {
		if code[i] < 'A' || code[i] > 'Z' {
			return false
		}
	}
	return true
}

// BeforeSave normalizes currency codes and validates the rate (and currency refs when tx != nil).
func (r *CurrencyRate) BeforeSave(tx *gorm.DB) error {
	r.FromCurrency = strings.ToUpper(strings.TrimSpace(r.FromCurrency))
	r.ToCurrency = strings.ToUpper(strings.TrimSpace(r.ToCurrency))
	if err := r.Validate(); err != nil {
		return err
	}
	if tx != nil {
		return r.ValidateRefs(tx)
	}
	return nil
}

// Validate checks currency code format, distinctness, and positive finite rate.
func (r *CurrencyRate) Validate() error {
	from := strings.ToUpper(strings.TrimSpace(r.FromCurrency))
	to := strings.ToUpper(strings.TrimSpace(r.ToCurrency))
	if !isAlpha3(from) || !isAlpha3(to) {
		return errors.New("from_currency and to_currency must be 3-letter ISO codes")
	}
	if from == to {
		return errors.New("from_currency and to_currency must be different")
	}
	if math.IsNaN(r.Rate) || math.IsInf(r.Rate, 0) || r.Rate <= 0 {
		return errors.New("rate must be a positive finite number")
	}
	return nil
}

// ValidateRefs checks that both FromCurrency and ToCurrency exist and are active.
func (r *CurrencyRate) ValidateRefs(tx *gorm.DB) error {
	if tx == nil {
		return errors.New("database handle is required")
	}
	from := strings.ToUpper(strings.TrimSpace(r.FromCurrency))
	to := strings.ToUpper(strings.TrimSpace(r.ToCurrency))

	var currencies []Currency
	if err := tx.Select("code", "is_active").
		Where("code IN ? AND deleted_at IS NULL", []string{from, to}).
		Find(&currencies).Error; err != nil {
		return err
	}

	activeMap := make(map[string]bool, len(currencies))
	for _, c := range currencies {
		activeMap[strings.ToUpper(strings.TrimSpace(c.Code))] = c.IsActive
	}
	if active, exists := activeMap[from]; !exists || !active {
		return fmt.Errorf("%w: %s", ErrCurrencyInactive, from)
	}
	if active, exists := activeMap[to]; !exists || !active {
		return fmt.Errorf("%w: %s", ErrCurrencyInactive, to)
	}
	return nil
}

// AfterCreate writes an initial CurrencyRateHistory row in the same transaction and invalidates FX cache.
func (r *CurrencyRate) AfterCreate(tx *gorm.DB) error {
	if err := r.recordHistory(tx); err != nil {
		return err
	}
	InvalidateFXCache()
	return nil
}

// AfterUpdate writes a CurrencyRateHistory row in the same transaction and invalidates FX cache.
func (r *CurrencyRate) AfterUpdate(tx *gorm.DB) error {
	if err := r.recordHistory(tx); err != nil {
		return err
	}
	InvalidateFXCache()
	return nil
}

// AfterDelete invalidates the FX cache when a rate is soft-deleted.
func (r *CurrencyRate) AfterDelete(tx *gorm.DB) error {
	InvalidateFXCache()
	return nil
}

func (r *CurrencyRate) recordHistory(tx *gorm.DB) error {
	if tx == nil || r.ID == 0 {
		return nil
	}
	return tx.Create(&CurrencyRateHistory{
		CurrencyRateID: r.ID,
		FromCurrency:   strings.ToUpper(strings.TrimSpace(r.FromCurrency)),
		ToCurrency:     strings.ToUpper(strings.TrimSpace(r.ToCurrency)),
		Rate:           r.Rate,
		IsActive:       r.IsActive,
		EffectiveAt:    time.Now().UTC(),
		Notes:          r.Notes,
	}).Error
}
