package middleware

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
)

func withDeadline(c *gin.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(c.Request.Context(), limit)
}
