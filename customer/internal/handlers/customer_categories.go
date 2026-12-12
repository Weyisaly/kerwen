package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/products"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ListPublicBusinessCategories returns active categories containing at least one sellable
// product for an approved/active business. Returns identical 404 when the business does
// not exist or is not active/approved so business existence is never leaked.
func ListPublicBusinessCategories(c *gin.Context) {
	bid, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || bid == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "business_not_found", "message": "business not found"}})
		return
	}

	var biz users.BusinessAccount
	if err := database.DB.Select("id", "status").First(&biz, uint(bid)).Error; err != nil || biz.Status != users.BusinessStatusActive {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "business_not_found", "message": "business not found"}})
		return
	}

	tree := strings.EqualFold(c.Query("tree"), "true") || c.Query("tree") == "1"
	counts := strings.EqualFold(c.Query("counts"), "true") || c.Query("counts") == "1"

	items, err := products.ListBusinessCategoriesCached(c.Request.Context(), database.DB, products.CategoryListOptions{
		BusinessID:     biz.ID,
		IncludeParents: tree,
		IncludeCounts:  counts,
		Tree:           tree,
		Now:            time.Now().UTC(),
	})
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}
