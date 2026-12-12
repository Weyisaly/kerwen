package slug

import (
	"strings"
	"unicode"

	"github.com/google/uuid"
)

// Auto builds a unique slug from a display name.
// Letters and digits are kept. A short id is appended so a repeated name
// does not hit the unique index.
func Auto(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	base := strings.Trim(b.String(), "-")
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	if base == "" {
		return suffix
	}
	if len(base) > 100 {
		base = base[:100]
		base = strings.Trim(base, "-")
	}
	return base + "-" + suffix
}
