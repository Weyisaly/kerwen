package cache

import (
	"context"
)

// InvalidateProduct drops the detail document, seller inventory pages, and
// bumps the catalog epoch so customer feeds and listing pages miss on next read.
func InvalidateProduct(ctx context.Context, productID, sellerID uint) {
	if ctx == nil {
		ctx = context.Background()
	}
	keys := []string{ProductKey(productID)}
	InvalidateKeys(ctx, keys...)
	if sellerID > 0 {
		InvalidatePattern(ctx, SellerProductsPattern(sellerID))
	}
	BumpEpoch(ctx)
	InvalidateKeys(ctx, CategoriesKey(""), ProductTypesKey(), BusinessCategoriesKey())
	InvalidatePattern(ctx, ns+":catalog:bizcats*")
}

func InvalidateProducts(ctx context.Context, sellerID uint, productIDs ...uint) {
	if ctx == nil {
		ctx = context.Background()
	}
	keys := make([]string, 0, len(productIDs)+3)
	for _, id := range productIDs {
		if id > 0 {
			keys = append(keys, ProductKey(id))
		}
	}
	InvalidateKeys(ctx, keys...)
	if sellerID > 0 {
		InvalidatePattern(ctx, SellerProductsPattern(sellerID))
	}
	BumpEpoch(ctx)
}

func InvalidateCategories(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	BumpEpoch(ctx)
	InvalidatePattern(ctx, ns+":catalog:categories:*")
	// Covers both the unfiltered key and all is_service variants (e.g. bizcats:is_service:true)
	InvalidatePattern(ctx, ns+":catalog:bizcats*")
	InvalidateKeys(ctx, ProductTypesKey())
}

func InvalidateDashboard(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	InvalidateKeys(ctx, AdminDashboardKey())
}

func GoInvalidateProduct(productID, sellerID uint) {
	go func() {
		InvalidateProduct(context.Background(), productID, sellerID)
	}()
}

func GoInvalidateProducts(sellerID uint, productIDs ...uint) {
	ids := append([]uint(nil), productIDs...)
	go func() {
		InvalidateProducts(context.Background(), sellerID, ids...)
	}()
}
