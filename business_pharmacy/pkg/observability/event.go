package observability

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Event is one structured log record. It deliberately has no request body,
// query string, token, or account name.
type Event struct {
	Timestamp  string `json:"timestamp"`
	RequestID  string `json:"request_id,omitempty"`
	EventType  string `json:"event_type"`
	Severity   string `json:"severity"`
	UserID     string `json:"user_id,omitempty"`
	SourceIP   string `json:"source_ip,omitempty"`
	Endpoint   string `json:"endpoint,omitempty"`
	HTTPStatus int    `json:"http_status,omitempty"`
	LatencyMS  int64  `json:"latency_ms,omitempty"`
	Message    string `json:"message,omitempty"`
}

var (
	bearerPattern = regexp.MustCompile(`(?i)bearer\s+[a-z0-9._~+/-]+=*`)
	assignPattern = regexp.MustCompile(`(?i)(password|passwd|secret|token|api[_-]?key|authorization|refresh[_-]?token|access[_-]?token|otp|cvv|cvc|pin)\s*[=:]\s*[^&\s,;]+`)
	jwtPattern    = regexp.MustCompile(`eyJ[a-zA-Z0-9_-]{8,}\.[a-zA-Z0-9_-]{8,}\.[a-zA-Z0-9_-]{8,}`)
	bcryptPattern = regexp.MustCompile(`\$2[aby]\$[0-9]{2}\$[./A-Za-z0-9]{20,}`)
	pemPattern    = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`)
)

// NewRequestID returns a random identifier safe to return to clients.
func NewRequestID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buf)
}

// Redact removes credential material from a free-text message.
func Redact(text string) string {
	if text == "" {
		return ""
	}
	text = pemPattern.ReplaceAllString(text, "[REDACTED]")
	text = jwtPattern.ReplaceAllString(text, "[REDACTED]")
	text = bcryptPattern.ReplaceAllString(text, "[REDACTED]")
	text = bearerPattern.ReplaceAllString(text, "Bearer [REDACTED]")
	text = assignPattern.ReplaceAllString(text, "$1=[REDACTED]")
	return redactCardNumbers(text)
}

func redactCardNumbers(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	digits := make([]rune, 0, 19)
	flush := func() {
		if len(digits) >= 13 && len(digits) <= 19 && luhn(digits) {
			b.WriteString("[REDACTED]")
		} else {
			for _, r := range digits {
				b.WriteRune(r)
			}
		}
		digits = digits[:0]
	}
	for _, r := range text {
		if unicode.IsDigit(r) {
			digits = append(digits, r)
			continue
		}
		if r == ' ' || r == '-' {
			if len(digits) > 0 {
				digits = append(digits, r)
				continue
			}
		}
		flush()
		b.WriteRune(r)
	}
	flush()
	return b.String()
}

func luhn(raw []rune) bool {
	digits := make([]int, 0, len(raw))
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			digits = append(digits, int(r-'0'))
		}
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

// Write emits one JSON line. The writer defaults to standard output.
func Write(w io.Writer, event Event) {
	if w == nil {
		w = os.Stdout
	}
	if event.Timestamp == "" {
		event.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	event.Message = Redact(event.Message)
	encoded, err := json.Marshal(event)
	if err != nil {
		return
	}
	encoded = append(encoded, '\n')
	_, _ = w.Write(encoded)
}
