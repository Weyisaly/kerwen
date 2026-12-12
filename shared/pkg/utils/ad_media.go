package utils

import (
	"errors"
	"strings"

	"caravan/shared/pkg/models/ads"

	"github.com/gin-gonic/gin"
)

// ErrMediaRequired means create was called without a media file or media_url.
var ErrMediaRequired = errors.New("media file required")

// StoreAdvertisementFiles saves multipart media_file and thumbnail_file.
// media_type IMAGE is re-encoded to WebP. A video file is stored as HLS.
// thumbnail_file is always stored as WebP. An uploaded file replaces media_url.
func StoreAdvertisementFiles(c *gin.Context, item *ads.Advertisement, requireMedia bool) error {
	file, err := c.FormFile("media_file")
	if err == nil && file != nil {
		kind := ads.MediaType(strings.ToUpper(strings.TrimSpace(string(item.MediaType))))
		switch {
		case kind == ads.MediaTypeImage || (kind == "" && !LooksLikeVideo(file)):
			url, err := SaveImage(c, file, "ads/images")
			if err != nil {
				return err
			}
			item.MediaURL = url
			item.MediaType = ads.MediaTypeImage
		case kind == ads.MediaTypeVideo || LooksLikeVideo(file):
			res, err := SaveVideo(c, file, "ads/videos")
			if err != nil {
				return err
			}
			item.MediaType = ads.MediaTypeVideo
			item.MediaURL = res.MasterPlaylistURL
			if item.ThumbnailURL == "" && res.PosterURL != "" {
				item.ThumbnailURL = res.PosterURL
			}
		default:
			url, err := SaveImage(c, file, "ads/images")
			if err != nil {
				return err
			}
			item.MediaURL = url
			if kind == "" {
				item.MediaType = ads.MediaTypeImage
			}
		}
	}

	thumbURL, err := UploadSingleImageFromForm(c, "thumbnail_file", "ads/thumbnails")
	if err != nil {
		return err
	}
	if thumbURL != "" {
		item.ThumbnailURL = thumbURL
	}

	if requireMedia && strings.TrimSpace(item.MediaURL) == "" {
		return ErrMediaRequired
	}
	return nil
}
