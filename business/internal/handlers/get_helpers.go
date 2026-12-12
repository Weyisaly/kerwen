package handlers

import (
	"caravan/shared/pkg/database"
	"net/http"

	"github.com/gin-gonic/gin"
)

// getModelByID retrieves a single record of type T by :id with optional GORM preloads.
func getModelByID[T any](c *gin.Context, preloads ...string) {
	q := database.DB
	for _, p := range preloads {
		q = q.Preload(p)
	}
	var item T
	if err := q.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "record not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}
