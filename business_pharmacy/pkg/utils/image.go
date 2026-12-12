package utils

import (
	"bytes"
	"fmt"
	"image"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/deepteams/webp"
	"github.com/gin-gonic/gin"
	"golang.org/x/image/draw"
)

const UploadDir = "uploads"

// UploadAndConvertImage re-encodes one image to WebP under a generated name.
// The client filename, Content-Type, and extension are ignored.
func UploadAndConvertImage(file *multipart.FileHeader, subDir string) (string, error) {
	return SaveImage(nil, file, subDir)
}

// SaveImage is UploadAndConvertImage with the request used for quota and file count.
func SaveImage(c *gin.Context, file *multipart.FileHeader, subDir string) (string, error) {
	if file == nil {
		return "", ErrUploadRejected
	}
	subDir, err := cleanSubdir(subDir)
	if err != nil {
		return "", err
	}
	if err := noteFiles(c, 1); err != nil {
		return "", err
	}
	src, err := file.Open()
	if err != nil {
		return "", ErrUploadRejected
	}
	defer src.Close()
	payload, err := readCapped(src, MaxImageBytes)
	if err != nil {
		return "", ErrUploadRejected
	}
	if err := chargeQuota(c, int64(len(payload))); err != nil {
		return "", err
	}
	img, err := decodeImage(payload)
	if err != nil {
		return "", err
	}

	maxW, maxH := maxDimensionForSubdir(subDir)
	img = fitImageWithin(img, maxW, maxH)

	opts := webp.DefaultOptions()
	opts.Quality = 80
	var encoded bytes.Buffer
	if err := webp.Encode(&encoded, img, opts); err != nil {
		return "", fmt.Errorf("encode image")
	}
	name := newStoredName(".webp")
	path, err := withinRoot(StorageRoot(), filepath.Join(StorageRoot(), filepath.FromSlash(subDir), name))
	if err != nil {
		return "", err
	}
	if _, err := writeFile(path, bytes.NewReader(encoded.Bytes())); err != nil {
		return "", fmt.Errorf("store image")
	}
	return publicURL(subDir, name), nil
}

// UploadAndConvertMultipleImages converts up to MaxFilesPerRequest images.
func UploadAndConvertMultipleImages(files []*multipart.FileHeader, subDir string) ([]string, error) {
	return SaveImages(nil, files, subDir)
}

// SaveImages stores several images for one request.
func SaveImages(c *gin.Context, files []*multipart.FileHeader, subDir string) ([]string, error) {
	if len(files) > MaxFilesPerRequest {
		return nil, ErrUploadRejected
	}
	urls := make([]string, 0, len(files))
	for _, file := range files {
		url, err := SaveImage(c, file, subDir)
		if err != nil {
			return nil, err
		}
		urls = append(urls, url)
	}
	return urls, nil
}

// DeleteImage removes one stored object. Paths outside the storage roots are ignored.
func DeleteImage(urlPath string) error {
	filePath, _, err := ResolveStored(urlPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("refusing to delete that path")
	}
	if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete image")
	}
	return nil
}

// DownloadAndConvertImageFromURL downloads an image from a remote HTTP/HTTPS URL,
// verifies and decodes the image, fits it within standard bounds, converts it to WebP,
// and saves it under the specified subdirectory in storage.
// Returns the public URL path (e.g. "/uploads/products/main/xxxxx.webp").
func DownloadAndConvertImageFromURL(rawURL string, subDir string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", nil
	}

	// If already a local uploaded file URL, preserve it
	if strings.HasPrefix(rawURL, "/uploads/") || strings.HasPrefix(rawURL, "uploads/") {
		if !strings.HasPrefix(rawURL, "/") {
			rawURL = "/" + rawURL
		}
		return rawURL, nil
	}

	// Auto-prefix protocol-relative URLs
	if strings.HasPrefix(rawURL, "//") {
		rawURL = "https:" + rawURL
	}

	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", fmt.Errorf("invalid image URL (must begin with http:// or https://): %s", rawURL)
	}

	// SSRF protection: block loopback and local link addresses unless test env flag is enabled
	hostname := strings.ToLower(parsed.Hostname())
	allowLocal := os.Getenv("CARAVAN_TEST_ALLOW_LOCAL_FETCH") == "true"
	if !allowLocal && (hostname == "localhost" || hostname == "127.0.0.1" || hostname == "0.0.0.0" || hostname == "::1" || hostname == "169.254.169.254") {
		return "", fmt.Errorf("forbidden remote address: %s", hostname)
	}

	cleanSub, err := cleanSubdir(subDir)
	if err != nil {
		return "", err
	}

	client := &http.Client{
		Timeout: 20 * time.Second,
	}

	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("create image request: %w", err)
	}
	req.Header.Set("User-Agent", "Caravan-Media-Importer/1.0 (+https://caravan.tm)")
	req.Header.Set("Accept", "image/webp,image/avif,image/png,image/jpeg,image/*;q=0.9")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download image from url %s: %w", rawURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("download image returned HTTP %d for %s", resp.StatusCode, rawURL)
	}

	// Read up to MaxImageBytes (8MB)
	payload, err := io.ReadAll(io.LimitReader(resp.Body, MaxImageBytes+1))
	if err != nil {
		return "", fmt.Errorf("read image data: %w", err)
	}
	if len(payload) > MaxImageBytes {
		return "", fmt.Errorf("downloaded image exceeds maximum size (%d bytes)", MaxImageBytes)
	}

	img, err := decodeImage(payload)
	if err != nil {
		return "", fmt.Errorf("decode downloaded image from %s: %w", rawURL, err)
	}

	maxW, maxH := maxDimensionForSubdir(cleanSub)
	img = fitImageWithin(img, maxW, maxH)

	opts := webp.DefaultOptions()
	opts.Quality = 80
	var encoded bytes.Buffer
	if err := webp.Encode(&encoded, img, opts); err != nil {
		return "", fmt.Errorf("encode webp image: %w", err)
	}

	name := newStoredName(".webp")
	path, err := withinRoot(StorageRoot(), filepath.Join(StorageRoot(), filepath.FromSlash(cleanSub), name))
	if err != nil {
		return "", err
	}
	if _, err := writeFile(path, bytes.NewReader(encoded.Bytes())); err != nil {
		return "", fmt.Errorf("store webp image: %w", err)
	}

	return publicURL(cleanSub, name), nil
}

// DownloadAndConvertMultipleImagesFromURLs downloads a list of image URLs,
// converts each valid image to WebP, and returns the converted public URLs.
// Non-fatal failures on individual items are logged, returning the successful images.
func DownloadAndConvertMultipleImagesFromURLs(urls []string, subDir string) ([]string, []string) {
	var saved []string
	var errs []string
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		res, err := DownloadAndConvertImageFromURL(u, subDir)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", u, err))
			continue
		}
		if res != "" {
			saved = append(saved, res)
		}
	}
	return saved, errs
}

// UploadPublicPrefix reports whether a stored relative path may be fetched
// without an authorization check. Identity documents are not in this set.
func UploadPublicPrefix(rel string) bool {
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	prefixes := []string{
		"products/", "variants/", "ads/", "business/",
		"customers/avatars/", "employees/avatars/", "admins/avatars/",
		"drivers/avatars/", "drivers/vehicles/",
		"categories/", "types/", "business_categories/", "delivery_categories/",
		"brands/",
		"notifications/", "reviews/",
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(rel, prefix) {
			return true
		}
	}
	return false
}

// UploadPrivatePrefix reports stored paths that require an owner or an administrator.
func UploadPrivatePrefix(rel string) bool {
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	prefixes := []string{
		"kyc/", "drivers/documents/", "drivers/proof/", "drivers/fail/",
		"drivers/checklist/", "claims/", "feedback/",
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(rel, prefix) {
			return true
		}
	}
	return false
}

func maxDimensionForSubdir(subDir string) (int, int) {
	switch {
	case strings.HasSuffix(subDir, "/logos"):
		return 1024, 1024
	case strings.HasSuffix(subDir, "/avatars"):
		return 800, 800
	case strings.HasSuffix(subDir, "/icons"):
		return 512, 512
	default:
		return 2048, 2048
	}
}

func fitImageWithin(src image.Image, maxW, maxH int) image.Image {
	if maxW <= 0 && maxH <= 0 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src
	}
	if (maxW <= 0 || w <= maxW) && (maxH <= 0 || h <= maxH) {
		return src
	}

	scale := 1.0
	if maxW > 0 && float64(maxW)/float64(w) < scale {
		scale = float64(maxW) / float64(w)
	}
	if maxH > 0 && float64(maxH)/float64(h) < scale {
		scale = float64(maxH) / float64(h)
	}

	nw := int(float64(w) * scale)
	nh := int(float64(h) * scale)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}

	dst := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}
