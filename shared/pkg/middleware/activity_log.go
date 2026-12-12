package middleware

import (
	"bytes"
	"caravan/shared/pkg/models/system"
	"encoding/json"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const (
	maxCapturedBodyBytes  = 64 * 1024
	activityLogQueueSize  = 4096
	activityLogBatchSize  = 100
	activityLogFlushEvery = 250 * time.Millisecond
)

// ActivityLogger asynchronously batches immutable audit records into PostgreSQL.
// A bounded queue prevents database degradation from exhausting application
// memory. Dropped() exposes overload loss for operational alerting.
type ActivityLogger struct {
	db      *gorm.DB
	queue   chan system.ActivityLog
	closed  atomic.Bool
	dropped atomic.Uint64
	workers sync.WaitGroup
}

func NewActivityLogger(db *gorm.DB) *ActivityLogger {
	logger := &ActivityLogger{
		db:    db,
		queue: make(chan system.ActivityLog, activityLogQueueSize),
	}
	logger.workers.Add(1)
	go logger.runWriter()
	return logger
}

// ActivityLogMiddleware is the named Gin integration point for the shared
// asynchronous logger.
func ActivityLogMiddleware(logger *ActivityLogger) gin.HandlerFunc {
	return logger.Middleware()
}

func (logger *ActivityLogger) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if logger == nil || logger.db == nil || shouldSkipActivityLog(c.Request.URL.Path) {
			c.Next()
			return
		}

		requestBody, requestTruncated, readErr := captureAndRestoreRequestBody(c.Request)
		if readErr != nil {
			requestBody = []byte(`{"capture_error":"request body could not be read"}`)
		}

		startedAt := time.Now()
		capture := &activityResponseWriter{
			ResponseWriter: c.Writer,
			limit:          maxCapturedBodyBytes,
		}
		c.Writer = capture

		writeLog := func() {
			userID := activityActorID(c)
			role := GetUserRole(c)
			if role == "" {
				role = "guest"
			}
			logger.enqueue(system.ActivityLog{
				UserID:            userID,
				UserRole:          role,
				Method:            c.Request.Method,
				Path:              c.Request.URL.Path,
				QueryParams:       sanitizeValues(c.Request.URL.Query()),
				ClientIP:          c.ClientIP(),
				UserAgent:         c.Request.UserAgent(),
				RequestHeaders:    sanitizeHeaders(c.Request.Header),
				RequestBody:       sanitizeBody(requestBody, c.ContentType(), requestTruncated),
				RequestTruncated:  requestTruncated,
				ResponseStatus:    capture.Status(),
				ResponseBody:      sanitizeBody(capture.body.Bytes(), capture.Header().Get("Content-Type"), capture.truncated),
				ResponseTruncated: capture.truncated,
				LatencyMS:         time.Since(startedAt).Milliseconds(),
				CreatedAt:         startedAt.UTC(),
			})
		}

		defer func() {
			if recovered := recover(); recovered != nil {
				if !capture.Written() {
					capture.WriteHeader(http.StatusInternalServerError)
				}
				writeLog()
				panic(recovered)
			}
			writeLog()
		}()

		c.Next()
	}
}

func (logger *ActivityLogger) Dropped() uint64 {
	if logger == nil {
		return 0
	}
	return logger.dropped.Load()
}

// Close flushes queued records. Call it only after the HTTP server stops
// accepting requests.
func (logger *ActivityLogger) Close() {
	if logger == nil || !logger.closed.CompareAndSwap(false, true) {
		return
	}
	close(logger.queue)
	logger.workers.Wait()
}

func (logger *ActivityLogger) enqueue(entry system.ActivityLog) {
	if logger.closed.Load() {
		return
	}
	select {
	case logger.queue <- entry:
	default:
		logger.dropped.Add(1)
		log.Printf("warning: activity log queue full; dropping %s %s", entry.Method, entry.Path)
	}
}

func (logger *ActivityLogger) runWriter() {
	defer logger.workers.Done()
	ticker := time.NewTicker(activityLogFlushEvery)
	defer ticker.Stop()

	batch := make([]system.ActivityLog, 0, activityLogBatchSize)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := logger.db.CreateInBatches(&batch, activityLogBatchSize).Error; err != nil {
			log.Printf("activity log batch insert failed: %v", err)
		}
		batch = batch[:0]
	}

	for {
		select {
		case entry, ok := <-logger.queue:
			if !ok {
				flush()
				return
			}
			batch = append(batch, entry)
			if len(batch) >= activityLogBatchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

type activityResponseWriter struct {
	gin.ResponseWriter
	body      bytes.Buffer
	limit     int
	truncated bool
}

func (writer *activityResponseWriter) Write(data []byte) (int, error) {
	writer.capture(data)
	return writer.ResponseWriter.Write(data)
}

func (writer *activityResponseWriter) WriteString(data string) (int, error) {
	writer.capture([]byte(data))
	return writer.ResponseWriter.WriteString(data)
}

func (writer *activityResponseWriter) capture(data []byte) {
	remaining := writer.limit - writer.body.Len()
	if remaining <= 0 {
		if len(data) > 0 {
			writer.truncated = true
		}
		return
	}
	if len(data) > remaining {
		_, _ = writer.body.Write(data[:remaining])
		writer.truncated = true
		return
	}
	_, _ = writer.body.Write(data)
}

type replayReadCloser struct {
	io.Reader
	closer io.Closer
}

func (body *replayReadCloser) Close() error {
	return body.closer.Close()
}

func captureAndRestoreRequestBody(request *http.Request) ([]byte, bool, error) {
	if request.Body == nil || request.Body == http.NoBody {
		return nil, false, nil
	}

	original := request.Body
	prefix, err := io.ReadAll(io.LimitReader(original, maxCapturedBodyBytes+1))
	request.Body = &replayReadCloser{
		Reader: io.MultiReader(bytes.NewReader(prefix), original),
		closer: original,
	}
	if err != nil {
		return prefix, false, err
	}
	if len(prefix) > maxCapturedBodyBytes {
		return prefix[:maxCapturedBodyBytes], true, nil
	}
	return prefix, false, nil
}

func sanitizeHeaders(headers http.Header) datatypes.JSON {
	clean := make(map[string]any, len(headers))
	for key, values := range headers {
		if isSensitiveKey(key) {
			clean[key] = "[REDACTED]"
		} else {
			clean[key] = values
		}
	}
	return marshalJSON(clean)
}

func sanitizeValues(values url.Values) datatypes.JSON {
	clean := make(map[string]any, len(values))
	for key, value := range values {
		if isSensitiveKey(key) {
			clean[key] = "[REDACTED]"
		} else {
			clean[key] = value
		}
	}
	return marshalJSON(clean)
}

func sanitizeBody(data []byte, contentType string, truncated bool) datatypes.JSON {
	if len(data) == 0 {
		return datatypes.JSON([]byte("null"))
	}

	mediaType, _, _ := mime.ParseMediaType(contentType)
	if strings.HasPrefix(mediaType, "multipart/") {
		return marshalJSON(map[string]any{
			"omitted":   "multipart body",
			"truncated": truncated,
		})
	}
	if mediaType == "application/x-www-form-urlencoded" {
		values, err := url.ParseQuery(string(data))
		if err == nil {
			var decoded any
			_ = json.Unmarshal(sanitizeValues(values), &decoded)
			return marshalJSON(map[string]any{
				"data":      decoded,
				"truncated": truncated,
			})
		}
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var decoded any
	if !truncated && decoder.Decode(&decoded) == nil {
		return marshalJSON(redactValue(decoded))
	}
	return marshalJSON(map[string]any{
		"omitted":   "unparsed body",
		"truncated": truncated,
	})
}

func redactValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		clean := make(map[string]any, len(typed))
		for key, item := range typed {
			if isSensitiveKey(key) {
				clean[key] = "[REDACTED]"
			} else {
				clean[key] = redactValue(item)
			}
		}
		return clean
	case []any:
		clean := make([]any, len(typed))
		for index, item := range typed {
			clean[index] = redactValue(item)
		}
		return clean
	case string:
		if luhnDigits(typed) {
			return "[REDACTED]"
		}
		return typed
	default:
		return value
	}
}

func isSensitiveKey(key string) bool {
	normalized := strings.NewReplacer("-", "", "_", "", ".", "").Replace(strings.ToLower(key))
	for _, sensitive := range []string{
		"authorization",
		"cookie",
		"password",
		"passwd",
		"secret",
		"token",
		"otp",
		"apikey",
		"privatekey",
		"pin",
		"cvv",
		"cvc",
		"pan",
		"cardnumber",
	} {
		if strings.Contains(normalized, sensitive) {
			return true
		}
	}
	return false
}

func marshalJSON(value any) datatypes.JSON {
	encoded, err := json.Marshal(value)
	if err != nil {
		return datatypes.JSON([]byte(`{"capture_error":"payload could not be encoded"}`))
	}
	return datatypes.JSON(encoded)
}

func activityActorID(c *gin.Context) *uint {
	for _, key := range []string{ContextActorUserID, ContextUserID} {
		value, exists := c.Get(key)
		if !exists {
			continue
		}
		if id, ok := value.(uint); ok && id > 0 {
			return &id
		}
	}
	return nil
}

func shouldSkipActivityLog(path string) bool {
	return strings.HasPrefix(path, "/api/ws/")
}

func luhnDigits(value string) bool {
	digits := make([]int, 0, len(value))
	for _, r := range value {
		if r >= '0' && r <= '9' {
			digits = append(digits, int(r-'0'))
			continue
		}
		if r == ' ' || r == '-' {
			continue
		}
		return false
	}
	if len(digits) < 13 || len(digits) > 19 {
		return false
	}
	sum := 0
	alt := false
	for i := len(digits) - 1; i >= 0; i-- {
		n := digits[i]
		if alt {
			n *= 2
			if n > 9 {
				n -= 9
			}
		}
		sum += n
		alt = !alt
	}
	return sum%10 == 0
}
