package utils

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	_ "golang.org/x/image/webp"
)

const (
	// MaxRequestBytes is the multipart body cap enforced by middleware.
	MaxRequestBytes = 64 << 20
	// MaxImageBytes is the largest accepted image, independent of the request cap.
	MaxImageBytes = 8 << 20
	// MaxVideoBytes is the largest accepted video.
	MaxVideoBytes = 48 << 20
	// MaxFilesPerRequest limits how many parts one request may store.
	MaxFilesPerRequest = 8
	// MaxImageEdge rejects decompression bombs before the pixels are expanded.
	MaxImageEdge = 8000
	// MaxImagePixels is the second bound on a decoded image.
	MaxImagePixels = 20_000_000
	// MaxStoredBytesPerDay is the per-account storage quota.
	MaxStoredBytesPerDay = 200 << 20
	// MaxAnonymousBytesPerDay applies when the upload has no authenticated account.
	MaxAnonymousBytesPerDay = 64 << 20
	// MaxHostBytesPerDay stops one process from filling the disk.
	MaxHostBytesPerDay = 2 << 30

	dirPerm  = 0o750
	filePerm = 0o640
)

var (
	accountQuota = int64(MaxStoredBytesPerDay)
	anonQuota    = int64(MaxAnonymousBytesPerDay)
	hostQuota    = int64(MaxHostBytesPerDay)
)

// ErrUploadRejected means the client bytes, name, or quota were not accepted.
var ErrUploadRejected = errors.New("upload rejected")

var allowedSubdirs = map[string]struct{}{
	"products/main": {}, "products/gallery": {}, "products/videos": {},
	"variants/images": {},
	"ads/videos":      {}, "ads/images": {}, "ads/thumbnails": {},
	"customers/avatars": {},
	"drivers/avatars":   {}, "drivers/documents": {}, "drivers/vehicles": {},
	"drivers/proof": {}, "drivers/fail": {}, "drivers/checklist": {},
	"employees/avatars": {},
	"business/logos":    {}, "business/banners": {},
	"admins/avatars":       {},
	"feedback/attachments": {},
	"kyc":                  {},
	"vendors/documents":    {},
	"vendors/logos":        {},
	"vendors/banners":      {},
	"claims":               {},
	"reviews/photos":       {}, "reviews/images": {}, "reviews/videos": {},
	"types/icons": {}, "types/images": {},
	"notifications/icons": {}, "notifications/images": {},
	"business_categories/icons": {}, "business_categories/images": {},
	"delivery_categories/icons": {}, "delivery_categories/images": {},
	"categories/icons": {}, "categories/images": {},
	"brands/logos": {}, "brands/images": {},
}

// StorageRoot is the only directory the download handler will read.
// It is not mounted as a static site. The default stays under the path the
// service is already allowed to use.
func StorageRoot() string {
	if root := strings.TrimSpace(os.Getenv("CARAVAN_UPLOAD_ROOT")); root != "" {
		return root
	}
	return "uploads"
}

// LegacyRoot is an optional second directory for files kept outside StorageRoot.
func LegacyRoot() string {
	return strings.TrimSpace(os.Getenv("CARAVAN_UPLOAD_LEGACY"))
}

func cleanSubdir(subDir string) (string, error) {
	subDir = strings.Trim(filepath.ToSlash(strings.TrimSpace(subDir)), "/")
	if _, ok := allowedSubdirs[subDir]; !ok {
		return "", ErrUploadRejected
	}
	return subDir, nil
}

func withinRoot(root, candidate string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", ErrUploadRejected
	}
	absCandidate, err := filepath.Abs(candidate)
	if err != nil {
		return "", ErrUploadRejected
	}
	rel, err := filepath.Rel(absRoot, absCandidate)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrUploadRejected
	}
	return absCandidate, nil
}

func writeFile(path string, r io.Reader) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return 0, err
	}
	tmp := path + ".partial"
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, filePerm)
	if err != nil {
		return 0, err
	}
	n, copyErr := io.Copy(dst, r)
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		if copyErr != nil {
			return 0, copyErr
		}
		return 0, closeErr
	}
	if err := os.Chmod(tmp, filePerm); err != nil {
		_ = os.Remove(tmp)
		return 0, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return 0, err
	}
	return n, nil
}

func readCapped(r io.Reader, max int64) ([]byte, error) {
	buf, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, ErrUploadRejected
	}
	if int64(len(buf)) > max || len(buf) == 0 {
		return nil, ErrUploadRejected
	}
	return buf, nil
}

func sniffImage(b []byte) bool {
	if len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF {
		return true
	}
	if len(b) >= 8 && bytes.Equal(b[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return true
	}
	if len(b) >= 6 && (bytes.HasPrefix(b, []byte("GIF87a")) || bytes.HasPrefix(b, []byte("GIF89a"))) {
		return true
	}
	if len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")) {
		return true
	}
	return false
}

func dangerous(b []byte) bool {
	if bytes.HasPrefix(b, []byte("%PDF")) || bytes.HasPrefix(b, []byte("PK\x03\x04")) || bytes.HasPrefix(b, []byte("PK\x05\x06")) {
		return true
	}
	if bytes.HasPrefix(b, []byte{0x7f, 'E', 'L', 'F'}) || bytes.HasPrefix(b, []byte("MZ")) || bytes.HasPrefix(b, []byte("#!")) {
		return true
	}
	head := bytes.ToLower(b)
	if len(head) > 256 {
		head = head[:256]
	}
	return bytes.Contains(head, []byte("<svg")) || bytes.Contains(head, []byte("<html")) || bytes.Contains(head, []byte("<script"))
}

func imageTooLarge(w, h int) bool {
	if w <= 0 || h <= 0 || w > MaxImageEdge || h > MaxImageEdge {
		return true
	}
	return w*h > MaxImagePixels
}

func noteFiles(c *gin.Context, n int) error {
	if c == nil {
		return nil
	}
	current, _ := c.Get("uploadFileCount")
	count, _ := current.(int)
	count += n
	if count > MaxFilesPerRequest {
		return ErrUploadRejected
	}
	c.Set("uploadFileCount", count)
	return nil
}

type quotaUse struct {
	day   string
	bytes int64
}

var quotaState struct {
	mu    sync.Mutex
	usage map[string]quotaUse
}

func quotaDay() string {
	return time.Now().UTC().Format("2006-01-02")
}

func chargeQuota(c *gin.Context, n int64) error {
	if n <= 0 {
		return ErrUploadRejected
	}
	account, ip := "", "local"
	if c != nil && c.Request != nil {
		if id, ok := c.Get("userID"); ok && id != nil && fmt.Sprint(id) != "0" {
			account = "user:" + fmt.Sprint(id)
		} else {
			account = ""
		}
		host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		if err != nil {
			host = c.Request.RemoteAddr
		}
		if host != "" {
			ip = host
		}
	}
	day := quotaDay()
	quotaState.mu.Lock()
	defer quotaState.mu.Unlock()
	if quotaState.usage == nil {
		quotaState.usage = map[string]quotaUse{}
	}
	if !addQuota("host", hostQuota, n, day) {
		return ErrUploadRejected
	}
	if account != "" {
		if !addQuota(account, accountQuota, n, day) {
			return ErrUploadRejected
		}
	}
	limit := anonQuota
	if account != "" {
		limit = accountQuota
	}
	if !addQuota("ip:"+ip, limit, n, day) {
		return ErrUploadRejected
	}
	return nil
}

func addQuota(key string, limit, n int64, day string) bool {
	entry := quotaState.usage[key]
	if entry.day != day {
		entry = quotaUse{day: day}
	}
	if entry.bytes+n > limit {
		return false
	}
	entry.bytes += n
	quotaState.usage[key] = entry
	return true
}

// ResetUploadQuota clears daily counters. Tests use it.
func ResetUploadQuota() {
	quotaState.mu.Lock()
	quotaState.usage = nil
	quotaState.mu.Unlock()
}

func sniffVideo(b []byte) string {
	if len(b) >= 12 && string(b[4:8]) == "ftyp" {
		return ".mp4"
	}
	if len(b) >= 4 && b[0] == 0x1A && b[1] == 0x45 && b[2] == 0xDF && b[3] == 0xA3 {
		return ".webm"
	}
	if len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "AVI " {
		return ".avi"
	}
	return ""
}

func newStoredName(ext string) string {
	return uuid.NewString() + ext
}

// ResolveStored maps a public /uploads URL onto a regular file inside a storage root.
// Symbolic links and paths that leave the root are rejected.
func ResolveStored(urlPath string) (string, string, error) {
	rel := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(urlPath)), "/")
	rel = strings.TrimPrefix(rel, "uploads/")
	if rel == "" || strings.Contains(rel, "\x00") {
		return "", "", ErrUploadRejected
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || strings.HasPrefix(clean, "..") {
		return "", "", ErrUploadRejected
	}
	ext := strings.ToLower(filepath.Ext(clean))
	contentType, ok := storedTypes[ext]
	if !ok {
		return "", "", ErrUploadRejected
	}
	for _, root := range []string{StorageRoot(), LegacyRoot()} {
		if root == "" {
			continue
		}
		candidate, err := withinRoot(root, filepath.Join(root, clean))
		if err != nil {
			continue
		}
		info, err := os.Lstat(candidate)
		if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		resolved, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			continue
		}
		absRoot, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		resolvedRoot, err := filepath.EvalSymlinks(absRoot)
		if err != nil {
			resolvedRoot = absRoot
		}
		if !strings.HasPrefix(resolved, resolvedRoot+string(filepath.Separator)) {
			continue
		}
		return resolved, contentType, nil
	}
	return "", "", os.ErrNotExist
}

var storedTypes = map[string]string{
	".webp": "image/webp",
	".m3u8": "application/vnd.apple.mpegurl",
	".ts":   "video/mp2t",
	".mp4":  "video/mp4",
	".webm": "video/webm",
	".avi":  "video/x-msvideo",
}

func publicURL(subDir, name string) string {
	return "/uploads/" + subDir + "/" + name
}

func decodeImage(b []byte) (image.Image, error) {
	if dangerous(b) || !sniffImage(b) {
		return nil, ErrUploadRejected
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || imageTooLarge(cfg.Width, cfg.Height) {
		return nil, ErrUploadRejected
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, ErrUploadRejected
	}
	bounds := img.Bounds()
	if imageTooLarge(bounds.Dx(), bounds.Dy()) {
		return nil, ErrUploadRejected
	}
	return img, nil
}
