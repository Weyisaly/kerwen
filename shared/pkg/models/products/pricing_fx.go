package products

import (
	"caravan/shared/pkg/models/location"
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
)

// PriceIn computes the product's price using GetPricing and converts it to targetCurrency
// using location.Convert (rounding once at the end to the target currency's DecimalPlaces).
func (p *Product) PriceIn(ctx context.Context, db *gorm.DB, targetCurrency string, isWholesale, isCredit bool, qty float64, now time.Time) (location.ConversionResult, error) {
	from := strings.ToUpper(strings.TrimSpace(p.CurrencyCode))
	if from == "" {
		from = "TMT"
	}
	price := p.GetPricing(isWholesale, isCredit, qty, now)
	return location.Convert(ctx, db, price, from, targetCurrency)
}

// PriceIn converts the variant's EffectivePriceAt(now) from its parent Product's CurrencyCode
// (defaulting to TMT if Product is not preloaded) to targetCurrency.
func (v *ProductVariant) PriceIn(ctx context.Context, db *gorm.DB, targetCurrency string, now time.Time) (location.ConversionResult, error) {
	from := "TMT"
	if v.Product != nil && strings.TrimSpace(v.Product.CurrencyCode) != "" {
		from = strings.ToUpper(strings.TrimSpace(v.Product.CurrencyCode))
	} else if db != nil && v.ProductID != 0 {
		var code string
		if err := db.WithContext(ctx).Model(&Product{}).Where("id = ?", v.ProductID).Pluck("currency_code", &code).Error; err == nil && strings.TrimSpace(code) != "" {
			from = strings.ToUpper(strings.TrimSpace(code))
		}
	}
	return location.Convert(ctx, db, v.EffectivePriceAt(now), from, targetCurrency)
}
