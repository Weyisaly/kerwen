package handlers

import (
	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/utils"
	"net/http"

	"github.com/gin-gonic/gin"
)

// updateModelSimple fetches an existing record by :id, binds partial JSON or multipart/form-data
// onto it, saves the changes, and returns 200 OK.
func updateModelSimple[T any](c *gin.Context) {
	var item T
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "record not found"})
		return
	}
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

// applyOptionalPasswordUpdate preserves oldHash when no new password is provided,
// or hashes the new password when supplied via form-data.
func applyOptionalPasswordUpdate(c *gin.Context, oldHash string, dst *string) error {
	if pw := c.PostForm("password"); pw != "" {
		hash, err := auth.HashPassword(pw)
		if err != nil {
			return err
		}
		*dst = hash
		return nil
	}
	*dst = oldHash
	return nil
}
