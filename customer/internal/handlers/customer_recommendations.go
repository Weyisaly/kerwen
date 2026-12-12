package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/recommendations"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== RECOMMENDATIONS ====================

// GetRecommendations returns personalized recommendations for the customer.
func GetRecommendations(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	recTypeStr := c.Query("type")
	sourceStr := c.Query("source")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))

	if limit <= 0 || limit > 100 {
		limit = 20
	}

	var recType *recommendations.RecommendationType
	if recTypeStr != "" {
		t := recommendations.RecommendationType(strings.ToUpper(recTypeStr))
		recType = &t
	}

	var source *recommendations.RecommendationSource
	if sourceStr != "" {
		s := recommendations.RecommendationSource(strings.ToUpper(sourceStr))
		source = &s
	}

	recs, total, err := recommendations.GetRecommendations(database.DB, customerID, recType, source, limit, offset)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]gin.H, 0, len(recs))
	for _, r := range recs {
		items = append(items, recommendationToResponse(r))
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"limit":  limit,
			"offset": offset,
			"total":  total,
		},
	})
}

// GetRecommendationsByType returns recommendations grouped by type.
func GetRecommendationsByType(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	types := []recommendations.RecommendationType{
		recommendations.RecommendationTypePersonalized,
		recommendations.RecommendationTypeSimilar,
		recommendations.RecommendationTypeFrequent,
		recommendations.RecommendationTypeReorder,
		recommendations.RecommendationTypeTrending,
		recommendations.RecommendationTypeNewArrival,
	}

	result := make(map[string][]gin.H)
	for _, recType := range types {
		recs, _, err := recommendations.GetRecommendations(database.DB, customerID, &recType, nil, 10, 0)
		if err != nil {
			continue
		}

		items := make([]gin.H, 0, len(recs))
		for _, r := range recs {
			items = append(items, recommendationToResponse(r))
		}
		result[string(recType)] = items
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// TrackRecommendationImpression tracks that recommendations were shown to the user.
func TrackRecommendationImpression(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req struct {
		RecommendationIDs []uint `json:"recommendation_ids" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify ownership
	var count int64
	database.DB.Model(&recommendations.Recommendation{}).
		Where("id IN ? AND customer_id = ?", req.RecommendationIDs, customerID).
		Count(&count)

	if int(count) != len(req.RecommendationIDs) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid recommendation IDs"})
		return
	}

	if err := recommendations.MarkImpressed(database.DB, req.RecommendationIDs); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "impressions tracked"})
}

// TrackRecommendationClick tracks that a recommendation was clicked.
func TrackRecommendationClick(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid recommendation id"})
		return
	}

	// Verify ownership
	var rec recommendations.Recommendation
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "recommendation not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if err := recommendations.MarkClicked(database.DB, uint(id)); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "click tracked"})
}

// TrackRecommendationAddToCart tracks that a recommended item was added to cart.
func TrackRecommendationAddToCart(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid recommendation id"})
		return
	}

	var rec recommendations.Recommendation
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "recommendation not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if err := recommendations.MarkAddedToCart(database.DB, uint(id)); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "add to cart tracked"})
}

// TrackRecommendationPurchase tracks that a recommended item was purchased.
func TrackRecommendationPurchase(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid recommendation id"})
		return
	}

	var rec recommendations.Recommendation
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "recommendation not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	if err := recommendations.MarkPurchased(database.DB, uint(id)); err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "purchase tracked"})
}

// GetRecommendationStats returns recommendation performance stats.
func GetRecommendationStats(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	if days <= 0 || days > 365 {
		days = 30
	}

	stats, err := recommendations.GetRecommendationStats(database.DB, customerID, days)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": stats})
}

// RefreshRecommendations triggers generation of new recommendations.
func RefreshRecommendations(c *gin.Context) {
	var req struct {
		Types []string `json:"types"` // Types to generate
	}
	utils.BindAny(c, &req)

	recTypes := make([]recommendations.RecommendationType, 0, len(req.Types))
	for _, t := range req.Types {
		recTypes = append(recTypes, recommendations.RecommendationType(strings.ToUpper(t)))
	}
	if len(recTypes) == 0 {
		recTypes = []recommendations.RecommendationType{
			recommendations.RecommendationTypePersonalized,
			recommendations.RecommendationTypeSimilar,
			recommendations.RecommendationTypeReorder,
		}
	}

	// TODO: Call recommendation service to generate new recommendations
	// For now, return mock response
	c.JSON(http.StatusOK, gin.H{
		"message": "recommendation generation triggered",
		"types":   recTypes,
	})
}

// ==================== RESPONSE HELPERS ====================

func recommendationToResponse(r recommendations.Recommendation) gin.H {
	return gin.H{
		"id":               r.ID,
		"product_id":       r.ProductID,
		"variant_id":       r.VariantID,
		"type":             string(r.Type),
		"source":           string(r.Source),
		"score":            r.Score,
		"rank":             r.Rank,
		"reason":           r.Reason,
		"reason_code":      r.ReasonCode,
		"context":          r.Context.Data(),
		"experiment_id":    r.ExperimentID,
		"impressed_at":     r.ImpressedAt,
		"clicked_at":       r.ClickedAt,
		"added_to_cart_at": r.AddedToCartAt,
		"purchased_at":     r.PurchasedAt,
		"created_at":       r.CreatedAt,
	}
}
