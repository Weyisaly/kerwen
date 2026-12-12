package orders

import (
	"caravan/shared/pkg/cache"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/products"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	// ErrQuoteInvalid is returned when a quote_token is malformed or fails signature verification.
	ErrQuoteInvalid = errors.New("invalid checkout quote token")
	// ErrQuoteExpired is returned when a quote_token has expired; caller must re-quote.
	ErrQuoteExpired = errors.New("checkout quote has expired, please request a new quote")
	// ErrQuoteMismatch is returned when a quote_token does not match the customer, business, or cart contents.
	ErrQuoteMismatch = errors.New("checkout quote does not match cart or tenant, please re-quote")
	// ErrQuoteAlreadyUsed is returned when a single-use quote_token is replayed.
	ErrQuoteAlreadyUsed = errors.New("checkout quote has already been used, please request a new quote")
	// ErrEmptyCart is returned when checkout is attempted with no items.
	ErrEmptyCart = errors.New("checkout cart cannot be empty")
	// ErrProductNotSellable is returned when a cart item is not sellable.
	ErrProductNotSellable = errors.New("product is not available for purchase")

	usedQuoteJTIsMu sync.Mutex
	usedQuoteJTIs   = make(map[string]time.Time)

	legacyServerSnapshotTotal atomic.Int64
)

// RecordLegacyServerSnapshot increments and returns the count of orders created
// without a quote_token (server-side snapshot fallback).
func RecordLegacyServerSnapshot() int64 {
	return legacyServerSnapshotTotal.Add(1)
}

// LegacyServerSnapshotCount returns the number of orders created via the server-side
// snapshot fallback since process start.
func LegacyServerSnapshotCount() int64 {
	return legacyServerSnapshotTotal.Load()
}

// CheckoutItemInput describes a single item in a checkout quote request.
type CheckoutItemInput struct {
	ProductID   uint    `json:"product_id" binding:"required"`
	VariantID   *uint   `json:"variant_id,omitempty"`
	Quantity    float64 `json:"quantity" binding:"required,gt=0"`
	IsWholesale bool    `json:"is_wholesale"`
	IsCredit    bool    `json:"is_credit"`
}

// QuotedItem is a resolved, converted line item inside a BusinessOrderQuote.
type QuotedItem struct {
	ProductID         uint      `json:"product_id"`
	VariantID         *uint     `json:"variant_id,omitempty"`
	ProductName       string    `json:"product_name"`
	ProductSKU        string    `json:"product_sku,omitempty"`
	VariantName       string    `json:"variant_name,omitempty"`
	Unit              string    `json:"unit,omitempty"`
	Quantity          float64   `json:"quantity"`
	OriginalUnitPrice float64   `json:"original_unit_price"`
	OriginalCurrency  string    `json:"original_currency"`
	UnitPrice         float64   `json:"unit_price"`
	TotalPrice        float64   `json:"total_price"`
	CurrencyCode      string    `json:"currency_code"`
	ExchangeRate      float64   `json:"exchange_rate"`
	RateAsOf          time.Time `json:"rate_as_of"`
	Stale             bool      `json:"stale"`
}

// BusinessOrderQuote is the per-business order preview and snapshot inside a CheckoutQuote.
type BusinessOrderQuote struct {
	BusinessID     uint         `json:"business_id"`
	CurrencyCode   string       `json:"currency_code"`
	ExchangeRate   float64      `json:"exchange_rate"`
	RateAsOf       time.Time    `json:"rate_as_of"`
	Stale          bool         `json:"stale"`
	SubtotalAmount float64      `json:"subtotal_amount"`
	TotalAmount    float64      `json:"total_amount"`
	Items          []QuotedItem `json:"items"`
}

// CheckoutQuote holds the complete multi-business quote and signed quote_token.
type CheckoutQuote struct {
	QuoteID    string               `json:"quote_id"`
	QuoteToken string               `json:"quote_token"`
	CustomerID uint                 `json:"customer_id"`
	CartHash   string               `json:"cart_hash"`
	ExpiresAt  time.Time            `json:"expires_at"`
	Stale      bool                 `json:"stale"`
	Orders     []BusinessOrderQuote `json:"orders"`
}

// ResolvedCheckoutItem is an internal/test-friendly representation of a cart item
// paired with its business target currency and product pricing.
type ResolvedCheckoutItem struct {
	BusinessID       uint
	BusinessCurrency string
	Product          products.Product
	Variant          *products.ProductVariant
	Quantity         float64
	IsWholesale      bool
	IsCredit         bool
}

// QuoteSecret returns the HMAC signing key for checkout quotes.
func QuoteSecret() []byte {
	s := strings.TrimSpace(os.Getenv("CHECKOUT_QUOTE_SECRET"))
	if s == "" {
		s = strings.TrimSpace(os.Getenv("JWT_ACCESS_SECRET"))
	}
	if s == "" {
		s = "caravan-checkout-quote-dev-secret"
	}
	return []byte(s)
}

// BuildCheckoutQuoteFromItems builds a multi-business CheckoutQuote using a single
// consistent FX rate snapshot per (source -> target) currency pair.
// Returns location.ErrRateNotFound if any required conversion rate is missing.
func BuildCheckoutQuoteFromItems(
	ctx context.Context,
	db *gorm.DB,
	customerID uint,
	resolved []ResolvedCheckoutItem,
	secret []byte,
	ttl time.Duration,
	now time.Time,
) (*CheckoutQuote, error) {
	if len(resolved) == 0 {
		return nil, ErrEmptyCart
	}
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}

	// Cache rate lookups within this checkout so all items share one consistent snapshot.
	type pairKey struct{ from, to string }
	rateCache := make(map[pairKey]location.ConversionResult)
	getRateCached := func(from, to string) (location.ConversionResult, error) {
		k := pairKey{from: strings.ToUpper(strings.TrimSpace(from)), to: strings.ToUpper(strings.TrimSpace(to))}
		if res, ok := rateCache[k]; ok {
			return res, nil
		}
		res, err := location.GetRate(ctx, db, k.from, k.to)
		if err != nil {
			return location.ConversionResult{}, err
		}
		rateCache[k] = res
		return res, nil
	}

	byBiz := make(map[uint]*BusinessOrderQuote)
	bizOrder := make([]uint, 0)

	for _, item := range resolved {
		if !item.Product.IsSellable(now, item.Quantity) {
			return nil, fmt.Errorf("%w: %s", ErrProductNotSellable, item.Product.Name)
		}
		targetCurr := strings.ToUpper(strings.TrimSpace(item.BusinessCurrency))
		if targetCurr == "" {
			targetCurr = "TMT"
		}
		origCurr := strings.ToUpper(strings.TrimSpace(item.Product.CurrencyCode))
		if origCurr == "" {
			origCurr = "TMT"
		}

		origPrice := item.Product.GetPricing(item.IsWholesale, item.IsCredit, item.Quantity, now)
		var variantID *uint
		var variantName, sku string
		sku = item.Product.SKU
		if item.Variant != nil {
			if !item.Variant.IsSellable(now, item.Quantity) {
				return nil, fmt.Errorf("%w: %s (%s)", ErrProductNotSellable, item.Product.Name, item.Variant.Name)
			}
			origPrice = item.Variant.EffectivePriceAt(now)
			vid := item.Variant.ID
			variantID = &vid
			variantName = item.Variant.Name
			if item.Variant.SKU != "" {
				sku = item.Variant.SKU
			}
		}

		rateInfo, err := getRateCached(origCurr, targetCurr)
		if err != nil {
			return nil, err
		}
		convRes, err := location.Convert(ctx, db, origPrice, origCurr, targetCurr)
		if err != nil {
			return nil, err
		}

		lineTotal := location.RoundToCurrency(convRes.Amount*item.Quantity, 2)
		if convRes.To == "JPY" {
			lineTotal = location.RoundToCurrency(convRes.Amount*item.Quantity, 0)
		}

		group, exists := byBiz[item.BusinessID]
		if !exists {
			group = &BusinessOrderQuote{
				BusinessID:   item.BusinessID,
				CurrencyCode: targetCurr,
				ExchangeRate: 1,
				RateAsOf:     rateInfo.RateAsOf,
			}
			byBiz[item.BusinessID] = group
			bizOrder = append(bizOrder, item.BusinessID)
		}
		if rateInfo.Stale {
			group.Stale = true
		}
		if origCurr != targetCurr {
			group.ExchangeRate = rateInfo.Rate
			group.RateAsOf = rateInfo.RateAsOf
		}

		group.Items = append(group.Items, QuotedItem{
			ProductID:         item.Product.ID,
			VariantID:         variantID,
			ProductName:       item.Product.Name,
			ProductSKU:        sku,
			VariantName:       variantName,
			Unit:              item.Product.Unit,
			Quantity:          item.Quantity,
			OriginalUnitPrice: origPrice,
			OriginalCurrency:  origCurr,
			UnitPrice:         convRes.Amount,
			TotalPrice:        lineTotal,
			CurrencyCode:      targetCurr,
			ExchangeRate:      rateInfo.Rate,
			RateAsOf:          rateInfo.RateAsOf,
			Stale:             rateInfo.Stale,
		})
		group.SubtotalAmount += lineTotal
		group.TotalAmount += lineTotal
	}

	sort.Slice(bizOrder, func(i, j int) bool { return bizOrder[i] < bizOrder[j] })
	groups := make([]BusinessOrderQuote, 0, len(bizOrder))
	anyStale := false
	for _, bid := range bizOrder {
		g := byBiz[bid]
		g.SubtotalAmount = location.RoundToCurrency(g.SubtotalAmount, 2)
		g.TotalAmount = location.RoundToCurrency(g.TotalAmount, 2)
		if g.Stale {
			anyStale = true
		}
		groups = append(groups, *g)
	}

	quote := &CheckoutQuote{
		QuoteID:    uuid.NewString(),
		CustomerID: customerID,
		CartHash:   computeCartHash(groups),
		ExpiresAt:  now.UTC().Add(ttl),
		Stale:      anyStale,
		Orders:     groups,
	}
	token, err := SignCheckoutQuote(quote, secret)
	if err != nil {
		return nil, err
	}
	quote.QuoteToken = token
	return quote, nil
}

// SignCheckoutQuote serializes and HMAC-SHA256 signs a CheckoutQuote.
func SignCheckoutQuote(q *CheckoutQuote, secret []byte) (string, error) {
	clone := *q
	clone.QuoteToken = ""
	raw, err := json.Marshal(clone)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig, nil
}

// VerifyCheckoutQuote validates the HMAC signature and expiration of quoteToken.
func VerifyCheckoutQuote(quoteToken string, customerID uint, secret []byte, now time.Time) (*CheckoutQuote, error) {
	parts := strings.Split(strings.TrimSpace(quoteToken), ".")
	if len(parts) != 2 {
		return nil, ErrQuoteInvalid
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(parts[0]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expectedSig)) {
		return nil, ErrQuoteInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, ErrQuoteInvalid
	}
	var q CheckoutQuote
	if err := json.Unmarshal(raw, &q); err != nil {
		return nil, ErrQuoteInvalid
	}
	if q.CustomerID != customerID {
		return nil, ErrQuoteMismatch
	}
	if q.CartHash != "" && q.CartHash != computeCartHash(q.Orders) {
		return nil, ErrQuoteMismatch
	}
	if now.UTC().After(q.ExpiresAt) {
		return nil, ErrQuoteExpired
	}
	q.QuoteToken = quoteToken
	return &q, nil
}

func computeCartHash(groups []BusinessOrderQuote) string {
	h := sha256.New()
	for _, g := range groups {
		_, _ = fmt.Fprintf(h, "b:%d:%s|", g.BusinessID, g.CurrencyCode)
		for _, it := range g.Items {
			var vid uint
			if it.VariantID != nil {
				vid = *it.VariantID
			}
			_, _ = fmt.Fprintf(h, "i:%d:%d:%.4f:%.2f|", it.ProductID, vid, it.Quantity, it.OriginalUnitPrice)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ConsumeQuoteJTI marks a quote's single-use jti as consumed in Redis (or in-memory fallback).
// Returns ErrQuoteAlreadyUsed if the quote_id was already redeemed.
func ConsumeQuoteJTI(ctx context.Context, quoteID string, expiresAt time.Time) error {
	if strings.TrimSpace(quoteID) == "" {
		return ErrQuoteInvalid
	}
	ttl := time.Until(expiresAt)
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	key := "checkout:quote:jti:" + quoteID
	if c := cache.Client(); c != nil {
		ok, err := c.SetNX(ctx, key, "1", ttl).Result()
		if err == nil {
			if !ok {
				return ErrQuoteAlreadyUsed
			}
			return nil
		}
	}

	now := time.Now().UTC()
	usedQuoteJTIsMu.Lock()
	defer usedQuoteJTIsMu.Unlock()
	for k, exp := range usedQuoteJTIs {
		if now.After(exp) {
			delete(usedQuoteJTIs, k)
		}
	}
	if exp, exists := usedQuoteJTIs[quoteID]; exists && now.Before(exp) {
		return ErrQuoteAlreadyUsed
	}
	usedQuoteJTIs[quoteID] = now.Add(ttl)
	return nil
}

// BuildOrdersFromQuote materializes one Order per BusinessOrderQuote with full FX snapshots
// on both Order and OrderItem.
func BuildOrdersFromQuote(q *CheckoutQuote, customerName, customerPhone, address string, orderType OrderType, paymentMethod string) []Order {
	if orderType == "" {
		orderType = OrderTypeDelivery
	}
	if strings.TrimSpace(paymentMethod) == "" {
		paymentMethod = "CASH_ON_DELIVERY"
	}

	out := make([]Order, 0, len(q.Orders))
	for _, g := range q.Orders {
		rate := g.ExchangeRate
		asOf := g.RateAsOf
		cid := q.CustomerID

		items := make([]OrderItem, 0, len(g.Items))
		for _, qi := range g.Items {
			curr := qi.CurrencyCode
			origCurr := qi.OriginalCurrency
			origPrice := qi.OriginalUnitPrice
			itemRate := qi.ExchangeRate
			itemAsOf := qi.RateAsOf
			pid := qi.ProductID

			items = append(items, OrderItem{
				ProductID:         &pid,
				VariantID:         qi.VariantID,
				ProductName:       qi.ProductName,
				ProductSKU:        qi.ProductSKU,
				VariantName:       qi.VariantName,
				Unit:              qi.Unit,
				UnitPrice:         qi.UnitPrice,
				Quantity:          qi.Quantity,
				TotalPrice:        qi.TotalPrice,
				CurrencyCode:      &curr,
				ExchangeRate:      &itemRate,
				RateAsOf:          &itemAsOf,
				OriginalUnitPrice: &origPrice,
				OriginalCurrency:  &origCurr,
			})
		}

		out = append(out, Order{
			BusinessID:     g.BusinessID,
			CustomerID:     &cid,
			CustomerName:   strings.TrimSpace(customerName),
			CustomerPhone:  strings.TrimSpace(customerPhone),
			OrderType:      orderType,
			Status:         StatusPending,
			Address:        strings.TrimSpace(address),
			SubtotalAmount: g.SubtotalAmount,
			TotalAmount:    g.TotalAmount,
			CurrencyCode:   g.CurrencyCode,
			ExchangeRate:   &rate,
			RateAsOf:       &asOf,
			PaymentMethod:  paymentMethod,
			Items:          items,
		})
	}
	return out
}

// CommitCheckoutOrders persists all orders from a quote inside a single database transaction,
// adjusting product/variant stock atomically so any failure rolls back the entire checkout.
func CommitCheckoutOrders(db *gorm.DB, ordersList []Order) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for i := range ordersList {
			for _, item := range ordersList[i].Items {
				if item.VariantID != nil && *item.VariantID != 0 {
					if err := products.AdjustVariantStock(tx, *item.VariantID, -item.Quantity); err != nil {
						return err
					}
				} else if item.ProductID != nil && *item.ProductID != 0 {
					if err := products.AdjustProductStock(tx, *item.ProductID, -item.Quantity); err != nil {
						return err
					}
				}
			}
			if err := tx.Create(&ordersList[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
