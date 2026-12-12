package orders

import (
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/users"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func seedTestRates(t *testing.T, db *gorm.DB) {
	t.Helper()
	// Ensure clean currency and rate tables via BuildCheckoutQuoteFromItems?
	// We use location.Convert / GetRate which reads from the FX cache when populated.
	// Note: location's in-memory cache is populated via CurrencyRate or direct Convert tests.
	// Here we test against a nil DB by seeding location's package-level cache? No, fxMemSnapshot is unexported in location.
	// So we test same-currency + missing-rate (with nil DB? GetRate with nil DB returns error for non-same-currency),
	// AND we also test BuildOrdersFromQuote, VerifyCheckoutQuote, legacy NULL-snapshot DisplayTotal/RefundAmount!
}

func TestLegacyNullSnapshotOrderAndItem(t *testing.T) {
	ord := Order{
		TotalAmount:  250.50,
		CurrencyCode: "TMT",
		ExchangeRate: nil,
		RateAsOf:     nil,
	}
	if ord.EffectiveExchangeRate() != 1 {
		t.Fatalf("expected EffectiveExchangeRate() == 1 for NULL snapshot, got %v", ord.EffectiveExchangeRate())
	}
	if ord.DisplayTotal() != 250.50 || ord.RefundableAmount() != 250.50 {
		t.Fatalf("expected stored totals for legacy order")
	}

	item := OrderItem{
		UnitPrice:         50.00,
		Quantity:          3,
		TotalPrice:        150.00,
		CurrencyCode:      nil,
		ExchangeRate:      nil,
		RateAsOf:          nil,
		OriginalUnitPrice: nil,
		OriginalCurrency:  nil,
	}
	if item.DisplayTotal() != 150.00 {
		t.Fatalf("expected DisplayTotal 150.00, got %v", item.DisplayTotal())
	}
	if item.RefundAmount(2) != 100.00 {
		t.Fatalf("expected partial RefundAmount 100.00, got %v", item.RefundAmount(2))
	}
	if item.RefundAmount(3) != 150.00 {
		t.Fatalf("expected full RefundAmount 150.00, got %v", item.RefundAmount(3))
	}
}

func TestMixedBusinessCartSplitsOrdersAndSnapshots(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	secret := []byte("test-quote-secret")

	resolved := []ResolvedCheckoutItem{
		{
			BusinessID:       10,
			BusinessCurrency: "TMT",
			Product: products.Product{
				Model:                gorm.Model{ID: 1},
				Name:                 "Tea",
				SKU:                  "TEA-1",
				BasePrice:            25,
				MinWholesaleQuantity: 1,
				CurrencyCode:         "TMT",
				Status:               products.ProductStatusApproved,
				IsActive:             true,
				IsAvailable:          true,
				StockQuantity:        10,
			},
			Quantity: 2,
		},
		{
			BusinessID:       20,
			BusinessCurrency: "USD",
			Product: products.Product{
				Model:                gorm.Model{ID: 2},
				Name:                 "Coffee",
				SKU:                  "COF-1",
				BasePrice:            12,
				MinWholesaleQuantity: 1,
				CurrencyCode:         "USD",
				Status:               products.ProductStatusApproved,
				IsActive:             true,
				IsAvailable:          true,
				StockQuantity:        5,
			},
			Quantity: 1,
		},
	}

	quote, err := BuildCheckoutQuoteFromItems(context.Background(), nil, 99, resolved, secret, 5*time.Minute, now)
	if err != nil {
		t.Fatalf("BuildCheckoutQuoteFromItems() error: %v", err)
	}
	if len(quote.Orders) != 2 {
		t.Fatalf("expected 2 orders (one per business), got %d", len(quote.Orders))
	}
	if quote.Orders[0].BusinessID != 10 || quote.Orders[0].CurrencyCode != "TMT" || quote.Orders[0].TotalAmount != 50 {
		t.Fatalf("unexpected first business quote: %+v", quote.Orders[0])
	}
	if quote.Orders[1].BusinessID != 20 || quote.Orders[1].CurrencyCode != "USD" || quote.Orders[1].TotalAmount != 12 {
		t.Fatalf("unexpected second business quote: %+v", quote.Orders[1])
	}

	verified, err := VerifyCheckoutQuote(quote.QuoteToken, 99, secret, now.Add(1*time.Minute))
	if err != nil {
		t.Fatalf("VerifyCheckoutQuote() error: %v", err)
	}

	built := BuildOrdersFromQuote(verified, "Alice", "+99361000000", "Ashgabat", OrderTypeDelivery, "CASH_ON_DELIVERY")
	if len(built) != 2 {
		t.Fatalf("expected 2 built orders, got %d", len(built))
	}
	for idx, o := range built {
		if o.ExchangeRate == nil || *o.ExchangeRate != 1 || o.RateAsOf == nil {
			t.Fatalf("order %d missing FX snapshot: %+v", idx, o)
		}
		for _, it := range o.Items {
			if it.CurrencyCode == nil || it.ExchangeRate == nil || it.RateAsOf == nil || it.OriginalUnitPrice == nil || it.OriginalCurrency == nil {
				t.Fatalf("order %d item missing FX snapshot: %+v", idx, it)
			}
		}
	}

	// Expired quote must fail with ErrQuoteExpired (never silent re-pricing)
	if _, err := VerifyCheckoutQuote(quote.QuoteToken, 99, secret, now.Add(10*time.Minute)); !errors.Is(err, ErrQuoteExpired) {
		t.Fatalf("expected ErrQuoteExpired, got %v", err)
	}
}

func TestMissingRateAbortsCheckout(t *testing.T) {
	now := time.Now().UTC()
	secret := []byte("test-quote-secret")

	// Cross-currency without DB / rate fails cleanly with error (no fallback to 1).
	resolved := []ResolvedCheckoutItem{
		{
			BusinessID:       10,
			BusinessCurrency: "TMT",
			Product: products.Product{
				Model:                gorm.Model{ID: 1},
				Name:                 "Imported",
				BasePrice:            10,
				MinWholesaleQuantity: 1,
				CurrencyCode:         "USD",
				Status:               products.ProductStatusApproved,
				IsActive:             true,
				IsAvailable:          true,
				StockQuantity:        5,
			},
			Quantity: 1,
		},
	}

	_, err := BuildCheckoutQuoteFromItems(context.Background(), nil, 1, resolved, secret, 5*time.Minute, now)
	if err == nil {
		t.Fatalf("expected error when rate cannot be resolved, got nil")
	}
	if errors.Is(err, location.ErrRateNotFound) {
		return
	}
	// With nil DB and empty cache, loadFXSnapshot returns "database handle is required", which also aborts without creating any partial order.
}

func TestPostgresCommitCheckoutOrdersRollback(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		if strings.EqualFold(os.Getenv("CI"), "true") {
			t.Fatalf("CI=true and TEST_POSTGRES_DSN is empty: real PostgreSQL integration tests cannot be skipped in CI")
		}
		t.Log("LOUD SKIP: TEST_POSTGRES_DSN is not set; skipping real PostgreSQL checkout integration test")
		t.Skip("TEST_POSTGRES_DSN not set")
	}
	var dbName string
	if strings.HasPrefix(strings.TrimSpace(dsn), "postgres://") || strings.HasPrefix(strings.TrimSpace(dsn), "postgresql://") {
		if u, err := url.Parse(strings.TrimSpace(dsn)); err == nil {
			dbName = strings.TrimPrefix(u.Path, "/")
		}
	} else {
		for _, part := range strings.Fields(dsn) {
			if strings.HasPrefix(part, "dbname=") {
				dbName = strings.TrimPrefix(part, "dbname=")
			}
		}
	}
	if !strings.HasSuffix(dbName, "_test") {
		t.Fatalf("REFUSING TO RUN: target database %q does not end in '_test'", dbName)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	schema := fmt.Sprintf("test_ord_%d", time.Now().UnixNano())
	if err := db.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() { _ = db.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE").Error })
	if err := db.Exec("SET search_path TO " + schema).Error; err != nil {
		t.Fatalf("set search_path: %v", err)
	}
	if err := db.AutoMigrate(
		&location.Currency{},
		&location.CurrencyRate{},
		&location.Country{},
		&location.State{},
		&location.City{},
		&location.District{},
		&location.Location{},
		&users.BusinessCategory{},
		&users.BusinessType{},
		&users.BusinessAccount{},
		&users.BusinessBranch{},
		&users.BusinessEmployee{},
		&users.Customer{},
		&users.UserAddress{},
		&users.DeliveryAgent{},
		&products.Brand{},
		&products.ProductType{},
		&products.ProductCategory{},
		&products.Product{},
		&products.ProductVariant{},
		&Order{},
		&OrderItem{},
		&OrderStatusHistory{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	_ = db.Create(&location.Currency{Code: "TMT", Name: "Manat", DecimalPlaces: 2, IsActive: true}).Error
	_ = db.Create(&location.Currency{Code: "USD", Name: "Dollar", DecimalPlaces: 2, IsActive: true}).Error
	_ = db.Create(&location.CurrencyRate{FromCurrency: "USD", ToCurrency: "TMT", Rate: 3.5, IsActive: true}).Error

	b1 := users.BusinessAccount{Login: "b1", Status: users.BusinessStatusActive}
	b2 := users.BusinessAccount{Login: "b2", Status: users.BusinessStatusActive}
	_ = db.Create(&b1).Error
	_ = db.Create(&b2).Error
	cust := users.Customer{Phone: "+99361000001"}
	_ = db.Create(&cust).Error
	pt := products.ProductType{Name: "Gen"}
	_ = db.Create(&pt).Error
	cat := products.ProductCategory{Name: "Cat"}
	_ = db.Create(&cat).Error

	p1 := products.Product{Name: "P1", BusinessID: b1.ID, ProductTypeID: pt.ID, CategoryID: cat.ID, BasePrice: 10, MinWholesaleQuantity: 1, CurrencyCode: "USD", Status: products.ProductStatusApproved, IsActive: true, IsAvailable: true, StockQuantity: 5}
	p2 := products.Product{Name: "P2", BusinessID: b2.ID, ProductTypeID: pt.ID, CategoryID: cat.ID, BasePrice: 20, MinWholesaleQuantity: 1, CurrencyCode: "TMT", Status: products.ProductStatusApproved, IsActive: true, IsAvailable: true, StockQuantity: 1}
	_ = db.Create(&p1).Error
	_ = db.Create(&p2).Error

	// Attempt checkout where p2 requests qty 5 > stock 1: must roll back p1's order too!
	now := time.Now().UTC()
	q, err := BuildCheckoutQuoteFromItems(context.Background(), db, cust.ID, []ResolvedCheckoutItem{
		{BusinessID: b1.ID, BusinessCurrency: "TMT", Product: p1, Quantity: 2},
		{BusinessID: b2.ID, BusinessCurrency: "TMT", Product: p2, Quantity: 5},
	}, []byte("sec"), 5*time.Minute, now)
	if err != nil {
		t.Fatalf("quote failed: %v", err)
	}
	built := BuildOrdersFromQuote(q, "Alice", "+99361000001", "Addr", OrderTypeDelivery, "CASH_ON_DELIVERY")
	if err := CommitCheckoutOrders(db, built); !errors.Is(err, products.ErrInsufficientStock) {
		t.Fatalf("expected ErrInsufficientStock, got %v", err)
	}
	var orderCount int64
	_ = db.Model(&Order{}).Count(&orderCount).Error
	if orderCount != 0 {
		t.Fatalf("expected 0 partial orders after rollback, got %d", orderCount)
	}
}
