package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/utils"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
)

// createModelSimple binds JSON or multipart/form-data into T, inserts into DB, and returns 201.
func createModelSimple[T any](c *gin.Context) {
	var item T
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

// uploadImageField checks each formKey for a file upload, converts it to WebP, and assigns *dst.
func uploadImageField(c *gin.Context, dst *string, subDir string, formKeys ...string) error {
	for _, key := range formKeys {
		url, err := utils.UploadSingleImageFromForm(c, key, subDir)
		if err != nil {
			return err
		}
		if url != "" {
			*dst = url
			return nil
		}
	}
	return nil
}

// uploadMultiImageField checks each formKey for multiple image uploads, converts them to WebP, and sets *dst.
func uploadMultiImageField(c *gin.Context, dst *datatypes.JSONType[[]string], subDir string, formKeys ...string) error {
	for _, key := range formKeys {
		urls, err := utils.UploadMultipleImagesFromForm(c, key, subDir)
		if err != nil {
			return err
		}
		if len(urls) > 0 {
			existing := dst.Data()
			combined := append(existing, urls...)
			*dst = datatypes.NewJSONType(combined)
			return nil
		}
	}
	return nil
}

// uploadVideoField checks each formKey for a video upload, converts it to HLS (.m3u8 + poster.webp),
// and assigns *videoDst (and *posterDst if non-nil and currently empty).
func uploadVideoField(c *gin.Context, videoDst, posterDst *string, subDir string, formKeys ...string) error {
	for _, key := range formKeys {
		res, err := utils.UploadVideoFromForm(c, key, subDir)
		if err != nil {
			return err
		}
		if res != nil {
			*videoDst = res.MasterPlaylistURL
			if posterDst != nil && *posterDst == "" && res.PosterURL != "" {
				*posterDst = res.PosterURL
			}
			return nil
		}
	}
	return nil
}
