package middleware

import (
	"caravan/shared/pkg/observability"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

const requestIDKey = "requestID"

// RequestID assigns an identifier and returns it on the response.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-ID")
		if len(id) < 8 || len(id) > 80 || !saneToken(id) {
			id = observability.NewRequestID()
		}
		c.Set(requestIDKey, id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}

// AccessLog writes one JSON line per request after the handler finishes.
// The line has no body, query string, or credential.
func AccessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()
		c.Next()
		status := c.Writer.Status()
		if status == 0 {
			status = http.StatusOK
		}
		eventType := "http_request"
		severity := "info"
		switch {
		case status == http.StatusTooManyRequests:
			eventType = "rate_limited"
			severity = "warning"
		case status >= 500:
			eventType = "server_error"
			severity = "error"
		case status >= 400:
			severity = "warning"
		}
		userID := ""
		if id := GetUserID(c); id > 0 {
			userID = strconv.FormatUint(uint64(id), 10)
		}
		requestID, _ := c.Get(requestIDKey)
		observability.Write(os.Stdout, observability.Event{
			RequestID:  fmt.Sprint(requestID),
			EventType:  eventType,
			Severity:   severity,
			UserID:     userID,
			SourceIP:   callerIP(c),
			Endpoint:   c.Request.Method + " " + c.Request.URL.Path,
			HTTPStatus: status,
			LatencyMS:  time.Since(started).Milliseconds(),
		})
	}
}
