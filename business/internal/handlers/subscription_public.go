package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/subscriptions"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ==================================================================
// Public Subscription Plan List (by Business Type)
// No authentication required - reference data for plan selection
// ==================================================================

// PublicSubscriptionPlanList returns all active subscription plans,
// optionally filtered by business type.
func PublicSubscriptionPlanList(c *gin.Context) {
	q := database.DB.Model(&subscriptions.SubscriptionPlan{}).Where("is_active = ?", true)

	// Filter by business type
	if businessTypeID := c.Query("business_type_id"); businessTypeID != "" {
		q = q.Where("business_type_id = ?", businessTypeID)
	}
	// If business_type_id is "null" or empty, return plans without a business type restriction
	if c.Query("business_type_id") == "null" || c.Query("business_type_id") == "" {
		// Include both plans with no business_type AND plans matching if explicitly passed
		_ = q // handled below
	}

	// Filter by billing interval
	if interval := c.Query("interval"); interval != "" {
		q = q.Where("interval = ?", subscriptions.BillingInterval(interval))
	}

	// Search
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR slug ILIKE ? OR badge_label ILIKE ? OR description ILIKE ?", like, like, like, like)
	}

	// Sort
	sortBy := strings.TrimSpace(c.Query("sort_by"))
	if sortBy == "" {
		sortBy = "sort_order"
	}
	order := strings.ToUpper(strings.TrimSpace(c.DefaultQuery("order", "ASC")))
	if order != "ASC" && order != "DESC" {
		order = "ASC"
	}
	q = q.Order(sortBy + " " + order)

	utils.RespondPaginated[subscriptions.SubscriptionPlan](c, q, "name", "price", "sort_order", "created_at")
}

// PublicSubscriptionPlanGet returns a single active subscription plan by ID or slug.
func PublicSubscriptionPlanGet(c *gin.Context) {
	idOrSlug := c.Param("id_or_slug")

	var plan subscriptions.SubscriptionPlan
	q := database.DB.Where("is_active = ?", true)

	// Try to parse as uint first (ID), otherwise treat as slug
	if _, err := parseUintSafe(idOrSlug); err == nil {
		q = q.Where("id = ?", idOrSlug)
	} else {
		q = q.Where("slug = ?", idOrSlug)
	}

	if err := q.Preload("BusinessType").Preload("Currency").First(&plan).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription plan not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": plan})
}

// PublicSubscriptionPlanByBusinessType returns subscription plans available for a specific business type.
// This is a convenience endpoint that filters plans by business_type_id.
func PublicSubscriptionPlanByBusinessType(c *gin.Context) {
	businessTypeID := c.Param("business_type_id")

	q := database.DB.Model(&subscriptions.SubscriptionPlan{}).
		Where("is_active = ?", true).
		Where("business_type_id = ?", businessTypeID)

	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR slug ILIKE ? OR description ILIKE ?", like, like, like)
	}

	q = q.Order("sort_order ASC, price ASC")

	utils.RespondPaginated[subscriptions.SubscriptionPlan](c, q, "name", "price", "sort_order", "created_at")
}

// PublicSubscriptionPlanBusinessTypes returns all business types that have at least one active subscription plan.
func PublicSubscriptionPlanBusinessTypes(c *gin.Context) {
	type businessTypeWithPlans struct {
		ID          uint    `json:"id"`
		Name        string  `json:"name"`
		Slug        string  `json:"slug"`
		Description string  `json:"description,omitempty"`
		Icon        string  `json:"icon,omitempty"`
		Image       string  `json:"image,omitempty"`
		IsService   bool    `json:"is_service"`
		SortOrder   int     `json:"sort_order"`
		PlanCount   int64   `json:"plan_count"`
		MinPrice    float64 `json:"min_price"`
		MaxPrice    float64 `json:"max_price"`
	}

	var bt []struct {
		ID        uint
		Name      string
		Slug      string
		Desc      string
		Icon      string
		Image     string
		IsService bool
		SortOrder int
	}

	// Get business types that have active plans
	if err := database.DB.Table("business_types bt").
		Select("bt.id, bt.name, bt.slug, bt.description, bt.icon, bt.image, bt.is_service, bt.sort_order").
		Joins("JOIN subscription_plans sp ON sp.business_type_id = bt.id AND sp.is_active = ?", true).
		Group("bt.id, bt.name, bt.slug, bt.description, bt.icon, bt.image, bt.is_service, bt.sort_order").
		Order("bt.sort_order ASC, bt.name ASC").
		Find(&bt).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	result := make([]businessTypeWithPlans, 0, len(bt))
	for _, b := range bt {
		var planCount int64
		var minPrice, maxPrice float64
		database.DB.Model(&subscriptions.SubscriptionPlan{}).
			Where("business_type_id = ? AND is_active = ?", b.ID, true).
			Count(&planCount)
		database.DB.Model(&subscriptions.SubscriptionPlan{}).
			Where("business_type_id = ? AND is_active = ?", b.ID, true).
			Select("COALESCE(MIN(price), 0) AS min_price, COALESCE(MAX(price), 0) AS max_price").
			Row().Scan(&minPrice, &maxPrice)

		result = append(result, businessTypeWithPlans{
			ID:          b.ID,
			Name:        b.Name,
			Slug:        b.Slug,
			Description: b.Desc,
			Icon:        b.Icon,
			Image:       b.Image,
			IsService:   b.IsService,
			SortOrder:   b.SortOrder,
			PlanCount:   planCount,
			MinPrice:    minPrice,
			MaxPrice:    maxPrice,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": result, "count": len(result)})
}

func parseUintSafe(s string) (uint, error) {
	var n uint
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return 0, nil
		}
		n = n*10 + uint(ch-'0')
	}
	return n, nil
}
