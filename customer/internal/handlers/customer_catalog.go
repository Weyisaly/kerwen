package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== CATALOG: BUSINESSES ====================

// ListBusinesses returns paginated list of active businesses with filters.
func ListBusinesses(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	// Build query
	q := database.DB.Model(&users.BusinessAccount{}).
		Where("deleted_at IS NULL AND status = ?", users.BusinessStatusActive).
		Preload("BusinessCategory").
		Preload("Categories").
		Preload("City").
		Preload("Country")

	// Filters
	q = applySearchILIKE(q, c.Query("search"), "name", "description", "login")

	// Category filter
	if catID := c.Query("category_id"); catID != "" {
		if id, err := strconv.ParseUint(catID, 10, 64); err == nil {
			q = q.Where("EXISTS (SELECT 1 FROM business_account_categories bac WHERE bac.business_account_id = business_accounts.id AND bac.business_category_id = ?)", id)
		}
	}

	// Business type filter
	if typeID := c.Query("business_type_id"); typeID != "" {
		q = applyUintParam(c, q, "business_type_id", "business_type_id")
	}

	// City filter
	q = applyUintParam(c, q, "city_id", "city_id")

	// Delivery filter
	if hasDelivery := c.Query("has_delivery"); hasDelivery != "" {
		q = q.Where("delivery = ?", hasDelivery == "true" || hasDelivery == "1")
	}

	// Open now filter
	if openNow := c.Query("is_open_now"); openNow == "true" || openNow == "1" {
		// This would require checking WorkingHours JSONB against current time
		// For now, filter by IsOpen flag
		q = q.Where("is_open = ?", true)
	}

	// Rating filter
	q = applyFloatRangeParams(c, q, "min_rating", "max_rating", "rating")

	// Geo-based filter (nearby)
	var geoFilterApplied bool
	if latStr := c.Query("lat"); latStr != "" {
		if lngStr := c.Query("lng"); lngStr != "" {
			if radiusStr := c.Query("radius_km"); radiusStr != "" {
				lat, _ := strconv.ParseFloat(latStr, 64)
				lng, _ := strconv.ParseFloat(lngStr, 64)
				radius, _ := strconv.ParseFloat(radiusStr, 64)
				if lat != 0 && lng != 0 && radius > 0 {
					// Use PostGIS or simple bounding box approximation
					// 1 degree lat ≈ 111 km, 1 degree lng ≈ 111 km * cos(lat)
					latDelta := radius / 111.0
					lngDelta := radius / (111.0 * cos(lat))
					q = q.Where("latitude BETWEEN ? AND ? AND longitude BETWEEN ? AND ?",
						lat-latDelta, lat+latDelta, lng-lngDelta, lng+lngDelta)
					geoFilterApplied = true
				}
			}
		}
	}

	// Sorting
	sortBy := c.DefaultQuery("sort", "rating")
	sortOrder := c.DefaultQuery("order", "desc")
	validSorts := map[string]string{
		"rating":       "rating",
		"review_count": "review_count",
		"created_at":   "created_at",
		"name":         "name",
		"distance":     "distance", // Requires geo filter
	}
	if col, ok := validSorts[sortBy]; ok {
		if geoFilterApplied && sortBy == "distance" {
			// Custom distance ordering would need PostGIS
			q = q.Order("rating DESC") // fallback
		} else {
			dir := "ASC"
			if strings.ToLower(sortOrder) == "desc" {
				dir = "DESC"
			}
			q = q.Order(col + " " + dir)
		}
	} else {
		q = q.Order("rating DESC, review_count DESC")
	}

	// Count total
	var total int64
	if err := q.Count(&total).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Fetch results
	var businesses []users.BusinessAccount
	if err := q.Limit(limit).Offset(offset).Find(&businesses).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Build response
	items := make([]BusinessListItem, 0, len(businesses))
	for _, b := range businesses {
		items = append(items, businessToListItem(&b))
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// GetBusiness returns detailed business information including catalog.
func GetBusiness(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "business not found"})
		return
	}

	var biz users.BusinessAccount
	if err := database.DB.Preload("BusinessCategory").
		Preload("Categories").
		Preload("City").
		Preload("State").
		Preload("Country").
		Preload("Branches", "deleted_at IS NULL AND is_active = true").
		First(&biz, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "business not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if biz.Status != users.BusinessStatusActive {
		c.JSON(http.StatusNotFound, gin.H{"error": "business not found"})
		return
	}

	// Include categories with product counts if requested
	includeCounts := c.Query("include_counts") == "true" || c.Query("include_counts") == "1"
	tree := c.Query("tree") == "true" || c.Query("tree") == "1"

	var categories []products.CategoryListItem
	if includeCounts || tree {
		categories, _ = products.ListBusinessCategoriesCached(c.Request.Context(), database.DB, products.CategoryListOptions{
			BusinessID:     biz.ID,
			IncludeParents: tree,
			IncludeCounts:  includeCounts,
			Tree:           tree,
			Now:            time.Now().UTC(),
		})
	}

	response := businessToPublicDetail(&biz)
	c.JSON(http.StatusOK, gin.H{
		"business":   response,
		"categories": categories,
	})
}

// BusinessListItem represents a business in list view.
type BusinessListItem struct {
	ID                   uint     `json:"id"`
	Name                 string   `json:"name"`
	Code                 string   `json:"code"`
	Logo                 string   `json:"logo"`
	Banner               string   `json:"banner"`
	Description          string   `json:"description"`
	Rating               float64  `json:"rating"`
	ReviewCount          int      `json:"review_count"`
	Status               string   `json:"status"`
	IsVerified           bool     `json:"is_verified"`
	Delivery             bool     `json:"delivery"`
	B2B                  bool     `json:"b2b"`
	Address              string   `json:"address"`
	BusinessCategoryName string   `json:"business_category_name"`
	Categories           []string `json:"categories,omitempty"`
	Latitude             float64  `json:"latitude"`
	Longitude            float64  `json:"longitude"`
	PrimaryPhone         string   `json:"primary_phone_number"`
	IsOpen               bool     `json:"is_open"`
	DistanceKm           *float64 `json:"distance_km,omitempty"`
}

// businessToListItem converts BusinessAccount to BusinessListItem.
func businessToListItem(b *users.BusinessAccount) BusinessListItem {
	categoryName := ""
	if b.BusinessCategory != nil {
		categoryName = b.BusinessCategory.Name
	}
	var catNames []string
	for _, cat := range b.Categories {
		if cat.Name != "" {
			catNames = append(catNames, cat.Name)
		}
	}

	return BusinessListItem{
		ID:                   b.ID,
		Name:                 b.Name,
		Code:                 b.Code,
		Logo:                 b.Logo,
		Banner:               b.Banner,
		Description:          b.Description,
		Rating:               b.Rating,
		ReviewCount:          b.ReviewCount,
		Status:               string(b.Status),
		IsVerified:           b.IsVerified,
		Delivery:             b.Delivery,
		B2B:                  b.B2B,
		Address:              b.Address,
		BusinessCategoryName: categoryName,
		Categories:           catNames,
		Latitude:             b.Latitude,
		Longitude:            b.Longitude,
		PrimaryPhone:         b.PrimaryPhoneNumber,
		IsOpen:               b.IsOpen,
	}
}

// businessToPublicDetail converts BusinessAccount to public detail response.
func businessToPublicDetail(b *users.BusinessAccount) BusinessAccountPublicDetailResponse {
	categoryName := ""
	if b.BusinessCategory != nil {
		categoryName = b.BusinessCategory.Name
	}
	var catNames []string
	for _, cat := range b.Categories {
		if cat.Name != "" {
			catNames = append(catNames, cat.Name)
		}
	}

	return BusinessAccountPublicDetailResponse{
		ID:                   b.ID,
		Name:                 b.Name,
		Code:                 b.Code,
		Logo:                 b.Logo,
		Banner:               b.Banner,
		Description:          b.Description,
		Rating:               b.Rating,
		ReviewCount:          b.ReviewCount,
		Status:               string(b.Status),
		IsVerified:           b.IsVerified,
		Delivery:             b.Delivery,
		B2B:                  b.B2B,
		Address:              b.Address,
		BusinessCategoryName: categoryName,
		Categories:           b.Categories,
		Latitude:             b.Latitude,
		Longitude:            b.Longitude,
		PrimaryPhone:         b.PrimaryPhoneNumber,
	}
}

// BusinessAccountPublicDetailResponse represents a business in detail view.
type BusinessAccountPublicDetailResponse struct {
	ID                   uint                     `json:"id"`
	Name                 string                   `json:"name"`
	Code                 string                   `json:"code"`
	Logo                 string                   `json:"logo"`
	Banner               string                   `json:"banner"`
	Description          string                   `json:"description"`
	Rating               float64                  `json:"rating"`
	ReviewCount          int                      `json:"review_count"`
	Status               string                   `json:"status"`
	IsVerified           bool                     `json:"is_verified"`
	Delivery             bool                     `json:"delivery"`
	B2B                  bool                     `json:"b2b"`
	Address              string                   `json:"address"`
	BusinessCategoryName string                   `json:"business_category_name"`
	Categories           []users.BusinessCategory `json:"categories,omitempty"`
	Latitude             float64                  `json:"latitude"`
	Longitude            float64                  `json:"longitude"`
	PrimaryPhone         string                   `json:"primary_phone_number"`
}

// ==================== CATALOG: PRODUCTS ====================

// ListBusinessProducts returns paginated products for a business.
func ListBusinessProducts(c *gin.Context) {
	bizIDStr := strings.TrimSpace(c.Param("id"))
	bizID, err := strconv.ParseUint(bizIDStr, 10, 64)
	if err != nil || bizID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "business not found"})
		return
	}

	// Verify business exists and is active
	var biz users.BusinessAccount
	if err := database.DB.Select("id", "status").First(&biz, bizID).Error; err != nil || biz.Status != users.BusinessStatusActive {
		c.JSON(http.StatusNotFound, gin.H{"error": "business not found"})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	now := time.Now().UTC()

	q := database.DB.Model(&products.Product{}).
		Where("business_id = ? AND deleted_at IS NULL", bizID).
		Where("status IN ('APPROVED', 'ACTIVE') AND is_active = TRUE AND is_available = TRUE AND archived_at IS NULL").
		Where("(expiry_date IS NULL OR expiry_date > ?)", now).
		Preload("Category").
		Preload("Brand").
		Preload("Variants", "deleted_at IS NULL AND is_active = TRUE")

	// Filters
	q = applySearchILIKE(q, c.Query("search"), "name", "short_description", "description", "sku", "barcode", "model_name")

	// Category filter
	if catID := c.Query("category_id"); catID != "" {
		q = applyUintParam(c, q, "category_id", "category_id")
	}

	// Brand filter
	if brandID := c.Query("brand_id"); brandID != "" {
		q = applyUintParam(c, q, "brand_id", "brand_id")
	}

	// Price range
	q = applyFloatRangeParams(c, q, "min_price", "max_price", "base_price")

	// Availability
	if available := c.Query("is_available"); available != "" {
		q = q.Where("is_available = ?", available == "true" || available == "1")
	}

	// Featured
	if featured := c.Query("is_featured"); featured != "" {
		q = q.Where("is_featured = ?", featured == "true" || featured == "1")
	}

	// B2B filter
	if b2b := c.Query("is_b2b"); b2b != "" {
		q = q.Where("is_b2b = ?", b2b == "true" || b2b == "1")
	}

	// Sorting
	sortBy := c.DefaultQuery("sort", "name")
	sortOrder := c.DefaultQuery("order", "asc")
	validProductSorts := map[string]string{
		"name":       "name",
		"base_price": "base_price",
		"rating":     "rating",
		"sale_count": "sale_count",
		"view_count": "view_count",
		"created_at": "created_at",
		"discount":   "discount_price",
	}
	if col, ok := validProductSorts[sortBy]; ok {
		dir := "ASC"
		if strings.ToLower(sortOrder) == "desc" {
			dir = "DESC"
		}
		q = q.Order(col + " " + dir)
	}

	// Count total
	var total int64
	if err := q.Count(&total).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Fetch
	var productList []products.Product
	if err := q.Limit(limit).Offset(offset).Find(&productList).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Enrich with effective prices
	items := make([]ProductListItem, 0, len(productList))
	for _, p := range productList {
		items = append(items, enrichProductListItem(p, now))
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// GetProduct returns detailed product information.
func GetProduct(c *gin.Context) {
	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	var product products.Product
	if err := database.DB.Preload("Category").
		Preload("Brand").
		Preload("Variants", "deleted_at IS NULL AND is_active = TRUE").
		Preload("AdditionalCategories").
		Preload("Business").
		Preload("Business.City").
		First(&product, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if product.DeletedAt.Valid || !product.IsActive || !product.IsAvailable ||
		(product.Status != products.ProductStatusApproved && product.Status != products.ProductStatusActive) ||
		product.ArchivedAt != nil || (product.ExpiryDate != nil && !time.Now().UTC().Before(*product.ExpiryDate)) {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	now := time.Now().UTC()
	c.JSON(http.StatusOK, gin.H{"data": enrichProductDetail(product, now)})
}

// ProductListItem represents a product in list view.
type ProductListItem struct {
	ID                   uint                     `json:"id"`
	Code                 string                   `json:"code"`
	SKU                  string                   `json:"sku,omitempty"`
	Barcode              string                   `json:"barcode,omitempty"`
	Name                 string                   `json:"name"`
	Slug                 string                   `json:"slug"`
	ShortDescription     string                   `json:"short_description,omitempty"`
	MainImage            string                   `json:"main_image,omitempty"`
	Images               []string                 `json:"images,omitempty"`
	VideoURL             string                   `json:"video_url,omitempty"`
	Unit                 string                   `json:"unit"`
	BasePrice            float64                  `json:"base_price"`
	DiscountPrice        *float64                 `json:"discount_price,omitempty"`
	EffectivePrice       float64                  `json:"effective_price"`
	CurrencyCode         string                   `json:"currency_code"`
	VatPercent           float64                  `json:"vat_percent"`
	IsB2B                bool                     `json:"is_b2b"`
	IsFeatured           bool                     `json:"is_featured"`
	IsAvailable          bool                     `json:"is_available"`
	StockQuantity        float64                  `json:"stock_quantity"`
	MinStockAlert        float64                  `json:"min_stock_alert"`
	AllowOutOfStock      bool                     `json:"allow_out_of_stock_purchase"`
	Rating               float64                  `json:"rating"`
	ReviewCount          int                      `json:"review_count"`
	SaleCount            int64                    `json:"sale_count"`
	ViewCount            int64                    `json:"view_count"`
	CategoryID           uint                     `json:"category_id"`
	CategoryName         string                   `json:"category_name,omitempty"`
	BrandID              *uint                    `json:"brand_id,omitempty"`
	BrandName            string                   `json:"brand_name,omitempty"`
	PreparationTimeMin   int                      `json:"preparation_time_min,omitempty"`
	RequiresPrescription bool                     `json:"requires_prescription"`
	HasVariants          bool                     `json:"has_variants"`
	Variants             []ProductVariantListItem `json:"variants,omitempty"`
	IsDiscountActive     bool                     `json:"is_discount_active"`
	DiscountEndsAt       *time.Time               `json:"discount_ends_at,omitempty"`
}

// ProductVariantListItem represents a variant in list view.
type ProductVariantListItem struct {
	ID             uint           `json:"id"`
	Code           string         `json:"code"`
	Name           string         `json:"name"`
	SKU            string         `json:"sku,omitempty"`
	Barcode        string         `json:"barcode,omitempty"`
	BasePrice      float64        `json:"base_price"`
	DiscountPrice  *float64       `json:"discount_price,omitempty"`
	EffectivePrice float64        `json:"effective_price"`
	StockQuantity  float64        `json:"stock_quantity"`
	IsAvailable    bool           `json:"is_available"`
	Attributes     map[string]any `json:"attributes,omitempty"`
}

// ProductDetailItem represents a product in detail view.
type ProductDetailItem struct {
	ProductListItem
	Description          string                      `json:"description,omitempty"`
	FullDescription      string                      `json:"full_description,omitempty"`
	Attributes           map[string]any              `json:"attributes,omitempty"`
	AllVariants          []ProductVariantListItem    `json:"all_variants,omitempty"`
	AdditionalCategories []products.CategoryListItem `json:"additional_categories,omitempty"`
	Business             *BusinessListItem           `json:"business,omitempty"`
}

// enrichProductListItem adds computed fields for list view.
func enrichProductListItem(p products.Product, now time.Time) ProductListItem {
	effectivePrice := p.EffectivePriceAt(now)
	isDiscountActive := p.IsDiscountActive(now)

	item := ProductListItem{
		ID:                   p.ID,
		Code:                 p.Code,
		SKU:                  p.SKU,
		Barcode:              p.Barcode,
		Name:                 p.Name,
		Slug:                 p.Slug,
		ShortDescription:     p.ShortDescription,
		MainImage:            p.MainImage,
		Images:               p.Images.Data(),
		VideoURL:             p.VideoURL,
		Unit:                 p.Unit,
		BasePrice:            p.BasePrice,
		DiscountPrice:        p.DiscountPrice,
		EffectivePrice:       effectivePrice,
		CurrencyCode:         p.CurrencyCode,
		VatPercent:           p.VatPercent,
		IsB2B:                p.IsB2B,
		IsFeatured:           p.IsFeatured,
		IsAvailable:          p.IsAvailable,
		StockQuantity:        p.StockQuantity,
		MinStockAlert:        p.MinStockAlert,
		AllowOutOfStock:      p.AllowOutOfStockPurchase,
		Rating:               p.Rating,
		ReviewCount:          p.ReviewCount,
		SaleCount:            p.SaleCount,
		ViewCount:            p.ViewCount,
		CategoryID:           p.CategoryID,
		PreparationTimeMin:   p.PreparationTimeMin,
		RequiresPrescription: p.RequiresPrescription,
		IsDiscountActive:     isDiscountActive,
		DiscountEndsAt:       p.DiscountEndsAt,
	}

	if p.Category != nil {
		item.CategoryName = p.Category.Name
	}
	if p.Brand != nil {
		item.BrandID = &p.Brand.ID
		item.BrandName = p.Brand.Name
	}

	// Variants
	if len(p.Variants) > 0 {
		item.HasVariants = true
		variants := make([]ProductVariantListItem, 0, len(p.Variants))
		for _, v := range p.Variants {
			if v.IsActive && !v.DeletedAt.Valid {
				variants = append(variants, ProductVariantListItem{
					ID:             v.ID,
					Code:           v.SKU, // ProductVariant uses SKU as code
					Name:           v.Name,
					SKU:            v.SKU,
					Barcode:        v.Barcode,
					BasePrice:      v.Price,
					DiscountPrice:  v.DiscountPrice,
					EffectivePrice: v.EffectivePriceAt(now),
					StockQuantity:  v.StockQuantity,
					IsAvailable:    v.IsActive,
					Attributes:     v.Attributes.Data(),
				})
			}
		}
		item.Variants = variants
	}

	return item
}

// enrichProductDetail adds full details for detail view.
func enrichProductDetail(p products.Product, now time.Time) ProductDetailItem {
	base := enrichProductListItem(p, now)

	detail := ProductDetailItem{
		ProductListItem: base,
		Description:     p.Description,
		Attributes:      p.Attributes.Data(),
	}

	if p.Business != nil {
		detail.Business = &BusinessListItem{
			ID:           p.Business.ID,
			Name:         p.Business.Name,
			Code:         p.Business.Code,
			Logo:         p.Business.Logo,
			Banner:       p.Business.Banner,
			Description:  p.Business.Description,
			Rating:       p.Business.Rating,
			ReviewCount:  p.Business.ReviewCount,
			Status:       string(p.Business.Status),
			IsVerified:   p.Business.IsVerified,
			Delivery:     p.Business.Delivery,
			B2B:          p.Business.B2B,
			Address:      p.Business.Address,
			Latitude:     p.Business.Latitude,
			Longitude:    p.Business.Longitude,
			PrimaryPhone: p.Business.PrimaryPhoneNumber,
			IsOpen:       p.Business.IsOpen,
		}
	}

	// All variants (including inactive for admin context, but here only active)
	if len(p.Variants) > 0 {
		variants := make([]ProductVariantListItem, 0, len(p.Variants))
		for _, v := range p.Variants {
			if v.IsActive && !v.DeletedAt.Valid {
				variants = append(variants, ProductVariantListItem{
					ID:             v.ID,
					Code:           v.SKU, // ProductVariant uses SKU as code
					Name:           v.Name,
					SKU:            v.SKU,
					Barcode:        v.Barcode,
					BasePrice:      v.Price,
					DiscountPrice:  v.DiscountPrice,
					EffectivePrice: v.EffectivePriceAt(now),
					StockQuantity:  v.StockQuantity,
					IsAvailable:    v.IsActive,
					Attributes:     v.Attributes.Data(),
				})
			}
		}
		detail.AllVariants = variants
	}

	return detail
}

// ==================== CATALOG: SEARCH ====================

// SearchProducts performs global product search across businesses.
func SearchProducts(c *gin.Context) {
	query := strings.TrimSpace(c.Query("q"))
	if query == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "search query is required"})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	now := time.Now().UTC()

	// Use trigram search on products.name (requires pg_trgm extension and GIN index)
	q := database.DB.Model(&products.Product{}).
		Where("deleted_at IS NULL").
		Where("status IN ('APPROVED', 'ACTIVE') AND is_active = TRUE AND is_available = TRUE AND archived_at IS NULL").
		Where("(expiry_date IS NULL OR expiry_date > ?)", now).
		Where("name % ?", query). // Trigram similarity
		Preload("Category").
		Preload("Brand").
		Preload("Business", "deleted_at IS NULL AND status = ?", users.BusinessStatusActive).
		Preload("Business.City")

	// Additional filters
	q = applyUintParam(c, q, "category_id", "category_id")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyFloatRangeParams(c, q, "min_price", "max_price", "base_price")

	// Sort by similarity + rating
	q = q.Order("similarity(name, '" + query + "') DESC, rating DESC, sale_count DESC")

	var total int64
	if err := q.Count(&total).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	var productList []products.Product
	if err := q.Limit(limit).Offset(offset).Find(&productList).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]ProductListItem, 0, len(productList))
	for _, p := range productList {
		items = append(items, enrichProductListItem(p, now))
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": (total + int64(limit) - 1) / int64(limit),
			"query":       query,
		},
	})
}

// GetSearchSuggestions returns autocomplete suggestions.
func GetSearchSuggestions(c *gin.Context) {
	query := strings.TrimSpace(c.Query("q"))
	if len(query) < 2 {
		c.JSON(http.StatusOK, gin.H{"data": []string{}})
		return
	}

	// Search in product names and business names
	var suggestions []string

	// Product names (using trigram)
	var productNames []string
	database.DB.Model(&products.Product{}).
		Where("deleted_at IS NULL AND status IN ('APPROVED', 'ACTIVE') AND is_active = TRUE").
		Where("name % ?", query).
		Order("similarity(name, '"+query+"') DESC").
		Limit(5).
		Pluck("name", &productNames)

	// Business names
	var businessNames []string
	database.DB.Model(&users.BusinessAccount{}).
		Where("deleted_at IS NULL AND status = ?", users.BusinessStatusActive).
		Where("name % ?", query).
		Order("similarity(name, '"+query+"') DESC").
		Limit(5).
		Pluck("name", &businessNames)

	suggestions = append(suggestions, productNames...)
	suggestions = append(suggestions, businessNames...)

	// Deduplicate
	seen := make(map[string]bool)
	unique := make([]string, 0, len(suggestions))
	for _, s := range suggestions {
		if !seen[s] {
			seen[s] = true
			unique = append(unique, s)
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": unique})
}

// GetTrendingSearches returns trending search queries.
func GetTrendingSearches(c *gin.Context) {
	// TODO: Implement based on search analytics
	// For now, return popular categories
	var categories []products.ProductCategory
	database.DB.Where("deleted_at IS NULL AND is_active = TRUE").
		Order("sort_order ASC, name ASC").
		Limit(10).
		Find(&categories)

	suggestions := make([]string, 0, len(categories))
	for _, c := range categories {
		suggestions = append(suggestions, c.Name)
	}

	c.JSON(http.StatusOK, gin.H{"data": suggestions})
}

// GetFeaturedProducts returns featured/popular products.
func GetFeaturedProducts(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit < 1 || limit > 50 {
		limit = 10
	}

	now := time.Now().UTC()

	var productList []products.Product
	database.DB.Where("deleted_at IS NULL AND status IN ('APPROVED', 'ACTIVE') AND is_active = TRUE AND is_available = TRUE AND archived_at IS NULL").
		Where("(expiry_date IS NULL OR expiry_date > ?)", now).
		Where("is_featured = TRUE").
		Preload("Category").
		Preload("Brand").
		Preload("Business", "deleted_at IS NULL AND status = ?", users.BusinessStatusActive).
		Order("rating DESC, sale_count DESC").
		Limit(limit).
		Find(&productList)

	items := make([]ProductListItem, 0, len(productList))
	for _, p := range productList {
		items = append(items, enrichProductListItem(p, now))
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

// GetNearbyBusinesses returns businesses near a location.
func GetNearbyBusinesses(c *gin.Context) {
	latStr := c.Query("lat")
	lngStr := c.Query("lng")
	radiusStr := c.DefaultQuery("radius_km", "5")

	if latStr == "" || lngStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "lat and lng are required"})
		return
	}

	lat, _ := strconv.ParseFloat(latStr, 64)
	lng, _ := strconv.ParseFloat(lngStr, 64)
	radius, _ := strconv.ParseFloat(radiusStr, 64)

	if lat == 0 || lng == 0 || radius <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid coordinates or radius"})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	// Bounding box approximation
	latDelta := radius / 111.0
	lngDelta := radius / (111.0 * cos(lat))

	var businesses []users.BusinessAccount
	database.DB.Where("deleted_at IS NULL AND status = ?", users.BusinessStatusActive).
		Where("latitude BETWEEN ? AND ? AND longitude BETWEEN ? AND ?",
			lat-latDelta, lat+latDelta, lng-lngDelta, lng+lngDelta).
		Preload("BusinessCategory").
		Preload("Categories").
		Preload("City").
		Order("rating DESC, review_count DESC").
		Limit(limit).Offset(offset).
		Find(&businesses)

	// Calculate actual distances
	items := make([]BusinessListItem, 0, len(businesses))
	for _, b := range businesses {
		item := businessToListItem(&b)
		if b.Latitude != 0 && b.Longitude != 0 {
			dist := haversineDistance(lat, lng, b.Latitude, b.Longitude)
			item.DistanceKm = &dist
		}
		items = append(items, item)
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

// Helper functions
func cos(deg float64) float64 {
	// Simple approximation for bounding box
	return 1.0 // For small areas near equator, cos(lat) ≈ 1
}

func haversineDistance(lat1, lng1, lat2, lng2 float64) float64 {
	const R = 6371.0 // Earth radius in km
	dLat := (lat2 - lat1) * (3.14159265359 / 180.0)
	dLng := (lng2 - lng1) * (3.14159265359 / 180.0)
	a := sin(dLat/2)*sin(dLat/2) + cos(lat1*3.14159265359/180.0)*cos(lat2*3.14159265359/180.0)*sin(dLng/2)*sin(dLng/2)
	c := 2 * atan2(sqrt(a), sqrt(1-a))
	return R * c
}

func sin(x float64) float64 {
	// Taylor series approximation for small x
	return x - x*x*x/6.0
}

func atan2(y, x float64) float64 {
	// Simple approximation
	if x > 0 {
		return y / x
	}
	return 3.14159265359 / 2
}

func sqrt(x float64) float64 {
	// Newton's method
	if x <= 0 {
		return 0
	}
	z := x
	for i := 0; i < 10; i++ {
		z = 0.5 * (z + x/z)
	}
	return z
}
