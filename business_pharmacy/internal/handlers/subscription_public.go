package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/subscriptions"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Public Subscription Plans (no auth required - reference data)
// ---------------------------------------------------------------

// PublicSubscriptionPlanList returns all active subscription plans.
func PublicSubscriptionPlanList(c *gin.Context) {
	q := database.DB.Model(&subscriptions.SubscriptionPlan{}).Where("is_active = ?", true)

	// Filter by country_id if provided
	if countryID := c.Query("country_id"); countryID != "" {
		q = q.Where("country_id = ?", countryID)
	}

	// Filter by business_type_id if provided
	if businessTypeID := c.Query("business_type_id"); businessTypeID != "" {
		q = q.Where("business_type_id = ?", businessTypeID)
	}

	q = q.Order("sort_order ASC, price ASC")

	utils.RespondPaginated[subscriptions.SubscriptionPlan](c, q, "name", "price", "interval", "created_at")
}

// PublicSubscriptionPlanGet returns a single subscription plan by ID or slug.
func PublicSubscriptionPlanGet(c *gin.Context) {
	idOrSlug := c.Param("id_or_slug")

	var plan subscriptions.SubscriptionPlan
	query := database.DB.Where("is_active = ?", true)

	// Filter by country_id if provided
	if countryID := c.Query("country_id"); countryID != "" {
		query = query.Where("country_id = ?", countryID)
	}

	// Filter by business_type_id if provided
	if businessTypeID := c.Query("business_type_id"); businessTypeID != "" {
		query = query.Where("business_type_id = ?", businessTypeID)
	}

	// Try by ID first if numeric
	if strings.TrimSpace(idOrSlug) != "" {
		// Just try by ID first, if it fails try by slug
		query = query.Where("id = ? OR slug = ?", idOrSlug, idOrSlug)
	}

	if err := query.First(&plan).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription plan not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": plan})
}

// PublicSubscriptionPlanByBusinessType returns plans filtered by business type.
func PublicSubscriptionPlanByBusinessType(c *gin.Context) {
	businessTypeID := c.Param("business_type_id")

	var plans []subscriptions.SubscriptionPlan
	q := database.DB.Where("is_active = ?", true).Where("business_type_id = ?", businessTypeID)

	// Filter by country_id if provided
	if countryID := c.Query("country_id"); countryID != "" {
		q = q.Where("country_id = ?", countryID)
	}

	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR slug ILIKE ? OR description ILIKE ?", like, like, like)
	}

	q.Order("sort_order ASC, price ASC").Find(&plans)

	c.JSON(http.StatusOK, gin.H{"data": plans})
}

// PublicSubscriptionPlanBusinessTypes returns all business types that have plans.
func PublicSubscriptionPlanBusinessTypes(c *gin.Context) {
	var businessTypes []struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	database.DB.Raw(`
		SELECT DISTINCT bt.id, bt.name, bt.slug
		FROM business_types bt
		JOIN subscription_plans sp ON sp.business_type_id = bt.id
		WHERE sp.is_active = ? AND bt.is_active = ?
	`, true, true).Scan(&businessTypes)

	c.JSON(http.StatusOK, gin.H{"data": businessTypes})
}
