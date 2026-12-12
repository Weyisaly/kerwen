package products

import (
	"context"
	"testing"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func f64(v float64) *float64 { return &v }
func uPtr(v uint) *uint      { return &v }

func TestEnsureUniqueSlug_NoDB(t *testing.T) {
	got, err := EnsureUniqueSlug(nil, "products", "Apple iPhone 15 Pro!")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "apple-iphone-15-pro" {
		t.Fatalf("got %q, want %q", got, "apple-iphone-15-pro")
	}

	if _, err := EnsureUniqueSlug(nil, "unknown_table", "abc"); err == nil {
		t.Fatalf("expected error for unsupported table")
	}
}

func TestProductValidate(t *testing.T) {
	now := time.Now().UTC()
	later := now.Add(2 * time.Hour)
	earlier := now.Add(-2 * time.Hour)

	tests := []struct {
		name    string
		p       Product
		wantErr bool
	}{
		{
			name: "valid product",
			p: Product{
				Name:                 "Phone",
				BasePrice:            100,
				DiscountPrice:        f64(80),
				DiscountStartsAt:     &now,
				DiscountEndsAt:       &later,
				MinWholesaleQuantity: 5,
				VatPercent:           10,
				StockQuantity:        20,
			},
		},
		{
			name:    "missing name",
			p:       Product{BasePrice: 10, MinWholesaleQuantity: 1},
			wantErr: true,
		},
		{
			name:    "negative base price",
			p:       Product{Name: "A", BasePrice: -1, MinWholesaleQuantity: 1},
			wantErr: true,
		},
		{
			name:    "discount >= base price",
			p:       Product{Name: "A", BasePrice: 50, DiscountPrice: f64(50), MinWholesaleQuantity: 1},
			wantErr: true,
		},
		{
			name: "discount_ends_at before discount_starts_at",
			p: Product{
				Name:                 "A",
				BasePrice:            50,
				DiscountPrice:        f64(40),
				DiscountStartsAt:     &now,
				DiscountEndsAt:       &earlier,
				MinWholesaleQuantity: 1,
			},
			wantErr: true,
		},
		{
			name:    "min_wholesale_quantity < 1",
			p:       Product{Name: "A", BasePrice: 50, MinWholesaleQuantity: 0},
			wantErr: true,
		},
		{
			name:    "vat > 100",
			p:       Product{Name: "A", BasePrice: 50, MinWholesaleQuantity: 1, VatPercent: 101},
			wantErr: true,
		},
		{
			name:    "negative stock",
			p:       Product{Name: "A", BasePrice: 50, MinWholesaleQuantity: 1, StockQuantity: -1},
			wantErr: true,
		},
		{
			name: "perishable without expiry date",
			p: Product{
				Name:                 "Milk",
				BasePrice:            10,
				MinWholesaleQuantity: 1,
				ProductType:          &ProductType{IsPerishable: true},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.p.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() err = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}

func TestProductGetPricing(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	past := now.Add(-24 * time.Hour)
	future := now.Add(24 * time.Hour)

	fullB2B := Product{
		BasePrice:            100,
		DiscountPrice:        f64(80),
		DiscountStartsAt:     &past,
		DiscountEndsAt:       &future,
		CreditPrice:          f64(110),
		WholesalePrice:       f64(70),
		WholesaleCreditPrice: f64(75),
		MinWholesaleQuantity: 10,
		IsB2B:                true,
		CurrencyCode:         "TMT",
	}

	expiredDiscount := Product{
		BasePrice:            100,
		DiscountPrice:        f64(80),
		DiscountStartsAt:     &past,
		DiscountEndsAt:       &past,
		MinWholesaleQuantity: 5,
		IsB2B:                true,
	}

	noWholesaleCredit := Product{
		BasePrice:            100,
		CreditPrice:          f64(110),
		WholesalePrice:       f64(70),
		MinWholesaleQuantity: 5,
		IsB2B:                true,
	}

	noWholesaleAtAll := Product{
		BasePrice:            100,
		CreditPrice:          f64(110),
		MinWholesaleQuantity: 5,
		IsB2B:                true,
	}

	notB2B := Product{
		BasePrice:            100,
		WholesalePrice:       f64(70),
		MinWholesaleQuantity: 5,
		IsB2B:                false,
	}

	tests := []struct {
		name        string
		p           Product
		isWholesale bool
		isCredit    bool
		qty         float64
		want        float64
	}{
		{"retail cash with active discount", fullB2B, false, false, 1, 80},
		{"retail cash with expired discount", expiredDiscount, false, false, 1, 100},
		{"retail credit", fullB2B, false, true, 1, 110},
		{"retail credit fallback to retail cash", expiredDiscount, false, true, 1, 100},
		{"wholesale cash below min qty falls back to retail", fullB2B, true, false, 9, 80},
		{"wholesale cash at min qty", fullB2B, true, false, 10, 70},
		{"wholesale credit at min qty", fullB2B, true, true, 10, 75},
		{"wholesale credit falls back to wholesale cash", noWholesaleCredit, true, true, 5, 70},
		{"wholesale credit falls back to retail credit", noWholesaleAtAll, true, true, 5, 110},
		{"wholesale cash falls back to retail cash", noWholesaleAtAll, true, false, 5, 100},
		{"wholesale ignored when IsB2B is false", notB2B, true, false, 10, 100},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.p.GetPricing(tc.isWholesale, tc.isCredit, tc.qty, now)
			if got != tc.want {
				t.Fatalf("GetPricing() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestProductIsSellableAndApproved(t *testing.T) {
	now := time.Now().UTC()
	future := now.Add(24 * time.Hour)
	past := now.Add(-1 * time.Hour)

	base := func() Product {
		return Product{
			Status:        ProductStatusApproved,
			IsActive:      true,
			IsAvailable:   true,
			StockQuantity: 5,
			ExpiryDate:    &future,
		}
	}

	p := base()
	if !p.IsApproved() || !p.IsSellable(now, 3) {
		t.Fatalf("expected valid product to be approved and sellable")
	}

	pArchived := base()
	pArchived.ArchivedAt = &past
	if pArchived.IsApproved() || pArchived.IsSellable(now, 1) {
		t.Fatalf("expected archived product to not be approved/sellable")
	}

	pExpired := base()
	pExpired.ExpiryDate = &past
	if pExpired.IsSellable(now, 1) {
		t.Fatalf("expected expired product to not be sellable")
	}

	pLow := base()
	if pLow.IsSellable(now, 10) {
		t.Fatalf("expected insufficient stock to fail IsSellable")
	}
	pLow.AllowOutOfStockPurchase = true
	if !pLow.IsSellable(now, 10) {
		t.Fatalf("expected AllowOutOfStockPurchase to allow IsSellable")
	}
}

func TestProductAttributeValidation(t *testing.T) {
	defs := []ProductAttribute{
		{ProductTypeID: uPtr(1), Code: "ram_gb", Name: "RAM", FieldType: FieldTypeNumber, IsRequired: true},
		{ProductTypeID: uPtr(1), Code: "color", Name: "Color", FieldType: FieldTypeSelect, Options: datatypes.NewJSONType([]string{"Black", "White"})},
		{ProductTypeID: uPtr(1), Code: "tags", Name: "Tags", FieldType: FieldTypeMultiSelect, Options: datatypes.NewJSONType([]string{"5G", "NFC"})},
		{ProductTypeID: uPtr(1), Code: "release_date", Name: "Release", FieldType: FieldTypeDate},
		{ProductTypeID: uPtr(1), Code: "hex", Name: "Hex", FieldType: FieldTypeColor},
	}

	for _, d := range defs {
		if err := d.Validate(); err != nil {
			t.Fatalf("definition %q failed Validate(): %v", d.Code, err)
		}
	}

	valid := map[string]any{
		"ram_gb":       16,
		"color":        "Black",
		"tags":         []string{"5G"},
		"release_date": "2026-01-15",
		"hex":          "#FF00AA",
	}
	if err := ValidateAttributes(defs, valid); err != nil {
		t.Fatalf("expected valid attributes, got: %v", err)
	}

	missingReq := map[string]any{"color": "Black"}
	if err := ValidateAttributes(defs, missingReq); err == nil {
		t.Fatalf("expected missing required attribute error")
	}

	badSelect := map[string]any{"ram_gb": 8, "color": "Purple"}
	if err := ValidateAttributes(defs, badSelect); err == nil {
		t.Fatalf("expected invalid select option error")
	}
}

func TestBuildCategoryTree(t *testing.T) {
	cats := []ProductCategory{
		{Model: gorm.Model{ID: 3}, Name: "Apple", ParentID: uPtr(2), SortOrder: 2},
		{Model: gorm.Model{ID: 1}, Name: "Electronics", SortOrder: 1},
		{Model: gorm.Model{ID: 2}, Name: "Phones", ParentID: uPtr(1), SortOrder: 1},
		{Model: gorm.Model{ID: 4}, Name: "Books", SortOrder: 0},
	}

	tree := BuildCategoryTree(cats)
	if len(tree) != 2 {
		t.Fatalf("expected 2 root categories, got %d", len(tree))
	}
	if tree[0].Name != "Books" || tree[1].Name != "Electronics" {
		t.Fatalf("unexpected root order: %q, %q", tree[0].Name, tree[1].Name)
	}
	if len(tree[1].Children) != 1 || tree[1].Children[0].Name != "Phones" {
		t.Fatalf("unexpected children under Electronics: %+v", tree[1].Children)
	}
	if len(tree[1].Children[0].Children) != 1 || tree[1].Children[0].Children[0].Name != "Apple" {
		t.Fatalf("unexpected grandchildren under Phones: %+v", tree[1].Children[0].Children)
	}
}

func TestPriceInSameCurrency(t *testing.T) {
	now := time.Now().UTC()
	p := Product{
		BasePrice:            120,
		MinWholesaleQuantity: 1,
		CurrencyCode:         "TMT",
	}
	res, err := p.PriceIn(context.Background(), nil, "TMT", false, false, 1, now)
	if err != nil {
		t.Fatalf("Product.PriceIn() error: %v", err)
	}
	if res.Amount != 120 || res.Rate != 1 || res.To != "TMT" {
		t.Fatalf("unexpected Product.PriceIn() result: %+v", res)
	}

	v := ProductVariant{
		Price:   45,
		Product: &p,
	}
	vres, err := v.PriceIn(context.Background(), nil, "TMT", now)
	if err != nil {
		t.Fatalf("ProductVariant.PriceIn() error: %v", err)
	}
	if vres.Amount != 45 || vres.Rate != 1 || vres.To != "TMT" {
		t.Fatalf("unexpected ProductVariant.PriceIn() result: %+v", vres)
	}
}
