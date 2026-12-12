package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	// JSONBodyLimit is the maximum non-file request body.
	JSONBodyLimit = 1 << 20
	// MultipartBodyLimit bounds image and video uploads.
	MultipartBodyLimit = 64 << 20
)

// LimitRequestBody caps the request body. Multipart uploads get a larger
// allowance than JSON so video conversion can still receive a file.
func LimitRequestBody() gin.HandlerFunc {
	return func(c *gin.Context) {
		limit := int64(JSONBodyLimit)
		if strings.HasPrefix(c.GetHeader("Content-Type"), "multipart/form-data") {
			limit = MultipartBodyLimit
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}
