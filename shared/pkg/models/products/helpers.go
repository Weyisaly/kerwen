package products

import (
	"caravan/shared/pkg/slug"
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"gorm.io/gorm"
)

var (
	// ErrInsufficientStock is returned when an atomic stock decrement would drop below zero
	// and backorders are not allowed.
	ErrInsufficientStock = errors.New("insufficient stock")
)

var allowedSlugTables = map[string]bool{
	"products":           true,
	"product_categories": true,
	"product_types":      true,
	"brands":             true,
}

func slugify(raw string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 100 {
		out = strings.Trim(out[:100], "-")
	}
	return out
}

// EnsureUniqueSlug builds a URL-safe slug from base and ensures it does not collide
// with any non-deleted row in table, appending -2, -3, ... when needed.
func EnsureUniqueSlug(tx *gorm.DB, table, base string) (string, error) {
	if !allowedSlugTables[table] {
		return "", fmt.Errorf("unsupported slug table %q", table)
	}
	clean := slugify(base)
	if clean == "" {
		clean = slug.Auto("")
	}
	if tx == nil {
		return clean, nil
	}

	candidate := clean
	for suffix := 2; suffix <= 1000; suffix++ {
		var count int64
		err := tx.Table(table).
			Where("slug = ? AND deleted_at IS NULL", candidate).
			Count(&count).Error
		if err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s-%d", clean, suffix)
	}
	return slug.Auto(clean), nil
}

// AdjustProductStock atomically adjusts stock_quantity on a product.
// Decrements fail with ErrInsufficientStock unless allow_out_of_stock_purchase is true.
func AdjustProductStock(tx *gorm.DB, id uint, delta float64) error {
	if tx == nil {
		return errors.New("database transaction is required")
	}
	res := tx.Model(&Product{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Where("(? >= 0 OR stock_quantity + ? >= 0 OR allow_out_of_stock_purchase = ?)", delta, delta, true).
		UpdateColumn("stock_quantity", gorm.Expr("stock_quantity + ?", delta))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		var exists int64
		if err := tx.Model(&Product{}).Where("id = ? AND deleted_at IS NULL", id).Count(&exists).Error; err != nil {
			return err
		}
		if exists == 0 {
			return gorm.ErrRecordNotFound
		}
		return ErrInsufficientStock
	}
	var bizID uint
	if err := tx.Model(&Product{}).Where("id = ?", id).Pluck("business_id", &bizID).Error; err == nil && bizID != 0 {
		InvalidateBusinessCategoriesCache(context.Background(), bizID)
	}
	return nil
}

// AdjustVariantStock atomically adjusts stock_quantity on a product variant.
// Decrements fail with ErrInsufficientStock if stock would drop below zero unless
// the parent product allows out-of-stock purchases.
func AdjustVariantStock(tx *gorm.DB, id uint, delta float64) error {
	if tx == nil {
		return errors.New("database transaction is required")
	}
	res := tx.Model(&ProductVariant{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Where(
			"(? >= 0 OR stock_quantity + ? >= 0 OR EXISTS (SELECT 1 FROM products p WHERE p.id = product_variants.product_id AND p.deleted_at IS NULL AND p.allow_out_of_stock_purchase = ?))",
			delta, delta, true,
		).
		UpdateColumn("stock_quantity", gorm.Expr("stock_quantity + ?", delta))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		var exists int64
		if err := tx.Model(&ProductVariant{}).Where("id = ? AND deleted_at IS NULL", id).Count(&exists).Error; err != nil {
			return err
		}
		if exists == 0 {
			return gorm.ErrRecordNotFound
		}
		return ErrInsufficientStock
	}
	var bizID uint
	if err := tx.Model(&Product{}).Where("id = ?", id).Pluck("business_id", &bizID).Error; err == nil && bizID != 0 {
		InvalidateBusinessCategoriesCache(context.Background(), bizID)
	}
	return nil
}

// IncrementViewCount atomically increments view_count by 1.
func IncrementViewCount(tx *gorm.DB, id uint) error {
	if tx == nil {
		return errors.New("database transaction is required")
	}
	return tx.Model(&Product{}).
		Where("id = ? AND deleted_at IS NULL", id).
		UpdateColumn("view_count", gorm.Expr("view_count + 1")).Error
}

// ApplyRating atomically updates rating and review_count using the running average.
func ApplyRating(tx *gorm.DB, id uint, newRating float64) error {
	if tx == nil {
		return errors.New("database transaction is required")
	}
	if newRating < 1 || newRating > 5 {
		return errors.New("rating must be between 1 and 5")
	}
	return tx.Model(&Product{}).
		Where("id = ? AND deleted_at IS NULL", id).
		UpdateColumns(map[string]any{
			"rating":       gorm.Expr("ROUND(((rating * review_count + ?) / (review_count + 1))::numeric, 2)", newRating),
			"review_count": gorm.Expr("review_count + 1"),
		}).Error
}
