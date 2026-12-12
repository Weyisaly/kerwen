package location

import (
	"errors"
	"math"
)

var (
	// ErrInvalidAmount is returned when an amount or rate is negative, NaN, or infinite.
	ErrInvalidAmount = errors.New("amount must be a finite non-negative number")
)

// RoundToCurrency rounds amount to decimalPlaces using half-up rounding.
// This is the single rounding implementation used across all money and FX conversions.
func RoundToCurrency(amount float64, decimalPlaces int) float64 {
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return amount
	}
	if decimalPlaces < 0 {
		decimalPlaces = 0
	}
	if decimalPlaces > 10 {
		decimalPlaces = 10
	}
	pow := math.Pow10(decimalPlaces)
	if amount >= 0 {
		return math.Floor(amount*pow+0.5) / pow
	}
	return -math.Floor(-amount*pow+0.5) / pow
}

func validateFiniteNonNegative(amount float64) error {
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 {
		return ErrInvalidAmount
	}
	return nil
}

func multiplyRate(amount, rate float64) float64 {
	return amount * rate
}

func invertRate(rate float64) float64 {
	return 1.0 / rate
}
