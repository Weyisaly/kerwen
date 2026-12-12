package utils

import (
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/products"
	"math"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// GetTargetCurrency extracts the desired target currency from query parameters or headers.
func GetTargetCurrency(c *gin.Context) string {
	if curr := strings.TrimSpace(c.Query("currency")); curr != "" {
		return strings.ToUpper(curr)
	}
	if curr := strings.TrimSpace(c.Query("target_currency")); curr != "" {
		return strings.ToUpper(curr)
	}
	if curr := strings.TrimSpace(c.GetHeader("X-Currency")); curr != "" {
		return strings.ToUpper(curr)
	}
	if curr := strings.TrimSpace(c.GetHeader("Accept-Currency")); curr != "" {
		return strings.ToUpper(curr)
	}
	return ""
}

// GetExchangeRate calculates the exchange rate from source currency to target currency.
// Multiplier logic: targetAmount = sourceAmount * rate.
func GetExchangeRate(db *gorm.DB, fromCurrency, toCurrency string) (float64, error) {
	from := strings.ToUpper(strings.TrimSpace(fromCurrency))
	to := strings.ToUpper(strings.TrimSpace(toCurrency))

	if from == "" || to == "" || from == to {
		return 1.0, nil
	}

	// 1. Direct active rate: from -> to
	var directRate location.CurrencyRate
	if err := db.Where("from_currency = ? AND to_currency = ? AND is_active = ?", from, to, true).
		First(&directRate).Error; err == nil && directRate.Rate > 0 {
		return directRate.Rate, nil
	}

	// 2. Inverse active rate: to -> from
	var inverseRate location.CurrencyRate
	if err := db.Where("from_currency = ? AND to_currency = ? AND is_active = ?", to, from, true).
		First(&inverseRate).Error; err == nil && inverseRate.Rate > 0 {
		return 1.0 / inverseRate.Rate, nil
	}

	// 3. Cross rate via common anchor currencies: "USD" or "TMT"
	for _, base := range []string{"USD", "TMT"} {
		if from != base && to != base {
			rateFromBase, err1 := getDirectOrInverseRate(db, from, base)
			rateBaseTo, err2 := getDirectOrInverseRate(db, base, to)
			if err1 == nil && err2 == nil && rateFromBase > 0 && rateBaseTo > 0 {
				return rateFromBase * rateBaseTo, nil
			}
		}
	}

	// Default fallback to 1.0 (no conversion)
	return 1.0, nil
}

// getDirectOrInverseRate checks direct or inverse rate between two currencies.
func getDirectOrInverseRate(db *gorm.DB, from, to string) (float64, error) {
	if from == to {
		return 1.0, nil
	}
	var rate location.CurrencyRate
	if err := db.Where("from_currency = ? AND to_currency = ? AND is_active = ?", from, to, true).
		First(&rate).Error; err == nil && rate.Rate > 0 {
		return rate.Rate, nil
	}
	if err := db.Where("from_currency = ? AND to_currency = ? AND is_active = ?", to, from, true).
		First(&rate).Error; err == nil && rate.Rate > 0 {
		return 1.0 / rate.Rate, nil
	}
	return 0, gorm.ErrRecordNotFound
}

// ConvertAmount converts an amount using the rate and rounds to specified decimal places.
func ConvertAmount(amount float64, rate float64, decimalPlaces int) float64 {
	if rate == 1.0 || rate <= 0 {
		return amount
	}
	converted := amount * rate
	pow := math.Pow(10, float64(decimalPlaces))
	return math.Round(converted*pow) / pow
}

// ConvertProductPrices converts all pricing fields of a single Product to the target currency.
func ConvertProductPrices(db *gorm.DB, prod *products.Product, targetCurrency string) {
	if prod == nil {
		return
	}
	target := strings.ToUpper(strings.TrimSpace(targetCurrency))
	if target == "" {
		return
	}
	source := strings.ToUpper(strings.TrimSpace(prod.CurrencyCode))
	if source == "" {
		source = "TMT"
	}
	if source == target {
		return
	}

	rate, err := GetExchangeRate(db, source, target)
	if err != nil || rate == 1.0 || rate <= 0 {
		return
	}

	prod.BasePrice = ConvertAmount(prod.BasePrice, rate, 2)
	if prod.DiscountPrice != nil {
		converted := ConvertAmount(*prod.DiscountPrice, rate, 2)
		prod.DiscountPrice = &converted
	}
	if prod.CreditPrice != nil {
		converted := ConvertAmount(*prod.CreditPrice, rate, 2)
		prod.CreditPrice = &converted
	}
	if prod.WholesalePrice != nil {
		converted := ConvertAmount(*prod.WholesalePrice, rate, 2)
		prod.WholesalePrice = &converted
	}
	if prod.WholesaleCreditPrice != nil {
		converted := ConvertAmount(*prod.WholesaleCreditPrice, rate, 2)
		prod.WholesaleCreditPrice = &converted
	}
	if prod.CostPrice != nil {
		converted := ConvertAmount(*prod.CostPrice, rate, 2)
		prod.CostPrice = &converted
	}

	for i := range prod.Variants {
		prod.Variants[i].Price = ConvertAmount(prod.Variants[i].Price, rate, 2)
		if prod.Variants[i].DiscountPrice != nil {
			converted := ConvertAmount(*prod.Variants[i].DiscountPrice, rate, 2)
			prod.Variants[i].DiscountPrice = &converted
		}
	}

	prod.CurrencyCode = target

	// Update loaded Currency reference
	if prod.Currency != nil && prod.Currency.Code != target {
		var targetCurr location.Currency
		if err := db.Where("code = ?", target).First(&targetCurr).Error; err == nil {
			prod.Currency = &targetCurr
		} else {
			prod.Currency = &location.Currency{Code: target, Name: target, Symbol: target}
		}
	}
}

// ConvertProductSlicePrices converts all prices for a slice of products using an in-memory rate cache.
func ConvertProductSlicePrices(db *gorm.DB, prods []products.Product, targetCurrency string) {
	target := strings.ToUpper(strings.TrimSpace(targetCurrency))
	if target == "" || len(prods) == 0 {
		return
	}

	rateCache := make(map[string]float64)
	currencyObjCache := make(map[string]*location.Currency)

	for i := range prods {
		source := strings.ToUpper(strings.TrimSpace(prods[i].CurrencyCode))
		if source == "" {
			source = "TMT"
		}
		if source == target {
			continue
		}

		cacheKey := source + "_" + target
		rate, ok := rateCache[cacheKey]
		if !ok {
			r, _ := GetExchangeRate(db, source, target)
			rate = r
			rateCache[cacheKey] = rate
		}

		if rate == 1.0 || rate <= 0 {
			continue
		}

		prods[i].BasePrice = ConvertAmount(prods[i].BasePrice, rate, 2)
		if prods[i].DiscountPrice != nil {
			converted := ConvertAmount(*prods[i].DiscountPrice, rate, 2)
			prods[i].DiscountPrice = &converted
		}
		if prods[i].CreditPrice != nil {
			converted := ConvertAmount(*prods[i].CreditPrice, rate, 2)
			prods[i].CreditPrice = &converted
		}
		if prods[i].WholesalePrice != nil {
			converted := ConvertAmount(*prods[i].WholesalePrice, rate, 2)
			prods[i].WholesalePrice = &converted
		}
		if prods[i].WholesaleCreditPrice != nil {
			converted := ConvertAmount(*prods[i].WholesaleCreditPrice, rate, 2)
			prods[i].WholesaleCreditPrice = &converted
		}
		if prods[i].CostPrice != nil {
			converted := ConvertAmount(*prods[i].CostPrice, rate, 2)
			prods[i].CostPrice = &converted
		}

		for j := range prods[i].Variants {
			prods[i].Variants[j].Price = ConvertAmount(prods[i].Variants[j].Price, rate, 2)
			if prods[i].Variants[j].DiscountPrice != nil {
				converted := ConvertAmount(*prods[i].Variants[j].DiscountPrice, rate, 2)
				prods[i].Variants[j].DiscountPrice = &converted
			}
		}

		prods[i].CurrencyCode = target

		if prods[i].Currency != nil && prods[i].Currency.Code != target {
			targetCurr, ok := currencyObjCache[target]
			if !ok {
				var tc location.Currency
				if err := db.Where("code = ?", target).First(&tc).Error; err == nil {
					targetCurr = &tc
				} else {
					targetCurr = &location.Currency{Code: target, Name: target, Symbol: target}
				}
				currencyObjCache[target] = targetCurr
			}
			prods[i].Currency = targetCurr
		}
	}
}
