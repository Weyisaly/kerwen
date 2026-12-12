package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/utils"

	"github.com/gin-gonic/gin"
)

// ListPublicProducts exposes the public sellable catalog with composable filters.
func ListPublicProducts(c *gin.Context) {
	page, err := parsePositiveQueryInt(c, "page", 1, 1, 1000000)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	limit, err := parsePositiveQueryInt(c, "limit", 20, 1, 100)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	now := time.Now().UTC()
	q := database.DB.Model(&products.Product{}).
		Where("products.deleted_at IS NULL AND products.status IN ? AND products.is_active = TRUE AND products.is_available = TRUE AND products.archived_at IS NULL", []products.ProductStatus{products.ProductStatusApproved, products.ProductStatusActive}).
		Where("(products.expiry_date IS NULL OR products.expiry_date > ?)", now).
		Where("(products.allow_out_of_stock_purchase = TRUE OR products.stock_quantity >= 1)").
		Where("EXISTS (SELECT 1 FROM business_accounts b WHERE b.id = products.business_id AND b.deleted_at IS NULL AND b.status = ?)", "ACTIVE").
		Preload("Category").Preload("AdditionalCategories").Preload("Brand").
		Preload("Variants", "deleted_at IS NULL AND is_active = TRUE")

	if raw := strings.TrimSpace(c.Query("business_id")); raw != "" {
		id, e := parsePositiveID(raw)
		if e != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "business_id must be a positive integer"})
			return
		}
		q = q.Where("products.business_id = ?", id)
	}
	if raw := strings.TrimSpace(c.Query("business_type_id")); raw != "" {
		id, e := parsePositiveID(raw)
		if e != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "business_type_id must be a positive integer"})
			return
		}
		q = q.Where("EXISTS (SELECT 1 FROM business_accounts b WHERE b.id = products.business_id AND b.business_type_id = ? AND b.deleted_at IS NULL AND b.status = ?)", id, "ACTIVE")
	}
	if raw := strings.TrimSpace(c.Query("business_category_id")); raw != "" {
		id, e := parsePositiveID(raw)
		if e != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "business_category_id must be a positive integer"})
			return
		}
		q = q.Where("EXISTS (SELECT 1 FROM business_account_categories bac WHERE bac.business_account_id = products.business_id AND bac.business_category_id = ?)", id)
	}
	if raw := strings.TrimSpace(c.Query("currency_code")); raw != "" {
		currency := strings.ToUpper(strings.TrimSpace(raw))
		if len(currency) != 3 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "currency_code must be a 3-letter code"})
			return
		}
		q = q.Where("UPPER(products.currency_code) = ?", currency)
	}
	if raw := strings.TrimSpace(c.Query("category_id")); raw != "" {
		id, e := parsePositiveID(raw)
		if e != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "category_id must be a positive integer"})
			return
		}
		q = q.Where(`(products.category_id = ? OR EXISTS (
			SELECT 1 FROM product_additional_categories pac
			WHERE pac.product_id = products.id AND pac.product_category_id = ?
		))`, id, id)
	}
	for _, filter := range []struct{ param, column string }{{"brand_id", "products.brand_id"}, {"product_type_id", "products.product_type_id"}} {
		if raw := strings.TrimSpace(c.Query(filter.param)); raw != "" {
			id, e := parsePositiveID(raw)
			if e != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": filter.param + " must be a positive integer"})
				return
			}
			q = q.Where(filter.column+" = ?", id)
		}
	}
	if raw := strings.TrimSpace(c.Query("city_id")); raw != "" {
		id, e := parsePositiveID(raw)
		if e != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "city_id must be a positive integer"})
			return
		}
		q = q.Where("EXISTS (SELECT 1 FROM business_accounts b WHERE b.id = products.business_id AND b.city_id = ? AND b.deleted_at IS NULL AND b.status = ?)", id, "ACTIVE")
	}
	for _, bound := range []struct{ param, operator string }{{"min_price", ">="}, {"max_price", "<="}, {"min_rating", ">="}, {"max_rating", "<="}} {
		if raw := strings.TrimSpace(c.Query(bound.param)); raw != "" {
			value, e := strconv.ParseFloat(raw, 64)
			if e != nil || value < 0 {
				c.JSON(http.StatusBadRequest, gin.H{"error": bound.param + " must be a non-negative number"})
				return
			}
			column := "products.base_price"
			if strings.Contains(bound.param, "rating") {
				column = "products.rating"
				if value > 5 {
					c.JSON(http.StatusBadRequest, gin.H{"error": bound.param + " cannot exceed 5"})
					return
				}
			}
			q = q.Where(column+" "+bound.operator+" ?", value)
		}
	}
	for _, filter := range []struct{ param, column string }{{"is_featured", "products.is_featured"}, {"is_b2b", "products.is_b2b"}, {"requires_prescription", "products.requires_prescription"}} {
		if raw := strings.TrimSpace(c.Query(filter.param)); raw != "" {
			value, e := strconv.ParseBool(raw)
			if e != nil {
				if raw == "1" {
					value = true
				} else if raw == "0" {
					value = false
				} else {
					c.JSON(http.StatusBadRequest, gin.H{"error": filter.param + " must be true or false"})
					return
				}
			}
			q = q.Where(filter.column+" = ?", value)
		}
	}
	if raw := strings.TrimSpace(c.Query("discounted")); raw != "" {
		value, e := strconv.ParseBool(raw)
		if e != nil && raw != "1" && raw != "0" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "discounted must be true or false"})
			return
		}
		if raw == "1" {
			value = true
		}
		if raw == "0" {
			value = false
		}
		activeDiscount := "(products.discount_price IS NOT NULL AND products.discount_price > 0 AND products.discount_price < products.base_price AND (products.discount_starts_at IS NULL OR products.discount_starts_at <= ?) AND (products.discount_ends_at IS NULL OR products.discount_ends_at >= ?))"
		if value {
			q = q.Where(activeDiscount, now, now)
		} else {
			q = q.Where("NOT "+activeDiscount, now, now)
		}
	}
	if raw := strings.TrimSpace(c.Query("attributes")); raw != "" {
		var attributes map[string]any
		if err := json.Unmarshal([]byte(raw), &attributes); err != nil || len(attributes) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "attributes must be a non-empty JSON object"})
			return
		}
		encoded, _ := json.Marshal(attributes)
		q = q.Where("products.attributes @> ?::jsonb", string(encoded))
	}
	search := strings.TrimSpace(c.Query("search"))
	if search == "" {
		search = strings.TrimSpace(c.Query("q"))
	}
	q = applySearchILIKE(q, search, "products.name", "products.short_description", "products.description", "products.sku", "products.barcode", "products.model_name")

	sortColumns := map[string]string{"name": "products.name", "price": "products.base_price", "base_price": "products.base_price", "rating": "products.rating", "sales": "products.sale_count", "sale_count": "products.sale_count", "views": "products.view_count", "created_at": "products.created_at", "discount": "products.discount_price"}
	sortBy := strings.ToLower(strings.TrimSpace(c.DefaultQuery("sort", "rating")))
	column, ok := sortColumns[sortBy]
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported sort field"})
		return
	}
	direction := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("order", "desc")))
	if direction != "ASC" && direction != "DESC" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "order must be asc or desc"})
		return
	}
	q = q.Order(column + " " + direction).Order("products.id ASC")

	var total int64
	if err := q.Count(&total).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	var found []products.Product
	if err := q.Limit(limit).Offset((page - 1) * limit).Find(&found).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	items := make([]ProductListItem, 0, len(found))
	for _, product := range found {
		items = append(items, enrichProductListItem(product, now))
	}
	pages := (total + int64(limit) - 1) / int64(limit)
	c.JSON(http.StatusOK, gin.H{"data": items, "meta": gin.H{"page": page, "limit": limit, "total": total, "total_pages": pages, "sort": sortBy, "order": strings.ToLower(direction)}})
}

func parsePositiveQueryInt(c *gin.Context, name string, fallback, min, max int) (int, error) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < min || value > max {
		return 0, fmt.Errorf("%s must be between %d and %d", name, min, max)
	}
	return value, nil
}

func parsePositiveID(raw string) (uint64, error) {
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, fmt.Errorf("invalid id")
	}
	return id, nil
}
