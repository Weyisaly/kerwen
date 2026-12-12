package utils

import (
	"caravan/shared/pkg/observability"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// PublicInternalError is the only internal-failure text returned to clients.
const PublicInternalError = "internal server error"

// InternalError logs the detailed error and returns a generic response.
// SQL text, filesystem paths, and secrets stay in the server log.
func InternalError(c *gin.Context, err error) {
	if err != nil {
		requestID, _ := c.Get("requestID")
		id, _ := requestID.(string)
		observability.Write(os.Stdout, observability.Event{
			RequestID:  id,
			EventType:  "server_error",
			Severity:   "error",
			Endpoint:   c.Request.Method + " " + c.Request.URL.Path,
			HTTPStatus: http.StatusInternalServerError,
			Message:    err.Error(),
		})
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": PublicInternalError})
}

// UploadFailure answers a rejected upload without the driver or filesystem error.
func UploadFailure(c *gin.Context, err error) {
	if errors.Is(err, ErrUploadRejected) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "faýl kabul edilmedi"})
		return
	}
	InternalError(c, err)
}

// ClientMessage returns a business error that is safe to show.
// Driver, SQLSTATE, and GORM errors are replaced with the generic text.
func ClientMessage(err error) string {
	if err == nil || IsDatabaseError(err) {
		return PublicInternalError
	}
	text := err.Error()
	lower := strings.ToLower(text)
	for _, mark := range []string{"sqlstate", "pq:", "pgx:", "gorm:", "syntax error", "duplicate key", "relation \"", "constraint "} {
		if strings.Contains(lower, mark) {
			return PublicInternalError
		}
	}
	return text
}

// IsDatabaseError reports errors that come from PostgreSQL or GORM.
func IsDatabaseError(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return true
	}
	if errors.Is(err, gorm.ErrInvalidDB) || errors.Is(err, gorm.ErrInvalidTransaction) {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, os.ErrDeadlineExceeded) {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "sqlstate") || strings.Contains(text, "gorm:")
}
