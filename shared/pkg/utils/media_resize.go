package utils

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/deepteams/webp"
	"golang.org/x/image/draw"
)

// MediaVariant describes an on-demand resized WebP derivative.
type MediaVariant struct {
	MaxWidth int // 0 = original width capped by encoder
	Quality  float32
	Label    string // e.g. "thumb", "card", "full"
}

// Presets for 2G / data-saver clients. Thumbnails target <15 KB typical.
var (
	VariantThumb = MediaVariant{MaxWidth: 120, Quality: 40, Label: "thumb"}
	VariantCard  = MediaVariant{MaxWidth: 320, Quality: 55, Label: "card"}
	VariantFull  = MediaVariant{MaxWidth: 960, Quality: 75, Label: "full"}
)

var variantMu sync.Mutex

// ResolveVariant picks a preset from query-like inputs.
// networkClass: "2g"|"3g"|"4g"|"wifi"; dataSaver forces thumb/card.
func ResolveVariant(widthParam string, qualityParam string, dataSaver bool, networkClass string) MediaVariant {
	v := VariantCard
	switch strings.ToLower(networkClass) {
	case "2g":
		v = VariantThumb
	case "3g":
		v = VariantCard
	case "4g", "wifi":
		v = VariantFull
	}
	if dataSaver {
		v = VariantThumb
	}
	if w, err := strconv.Atoi(widthParam); err == nil && w > 0 {
		if w < 80 {
			w = 80
		}
		if w > 1600 {
			w = 1600
		}
		v.MaxWidth = w
		v.Label = fmt.Sprintf("w%d", w)
	}
	if q, err := strconv.ParseFloat(qualityParam, 32); err == nil && q > 0 {
		if q < 20 {
			q = 20
		}
		if q > 90 {
			q = 90
		}
		v.Quality = float32(q)
	}
	return v
}

// EnsureWebPVariant returns a filesystem path to a cached resized WebP.
// sourceRel is relative to uploads root (e.g. "uploads/products/x.webp" or "/uploads/...").
// uploadsRoot is the absolute directory that contains the uploads tree.
func EnsureWebPVariant(uploadsRoot, sourceRel string, variant MediaVariant) (absPath string, contentType string, err error) {
	sourceRel = strings.TrimPrefix(filepath.ToSlash(sourceRel), "/")
	if strings.Contains(sourceRel, "..") || strings.Contains(sourceRel, "\x00") {
		return "", "", fmt.Errorf("rejected path")
	}
	srcAbs := filepath.Join(uploadsRoot, strings.TrimPrefix(sourceRel, "uploads/"))
	// Allow both uploadsRoot=/home/.../uploads with sourceRel=products/x.webp
	// and uploadsRoot=/home/.../backend with sourceRel=uploads/products/x.webp
	if _, statErr := os.Stat(srcAbs); statErr != nil {
		alt := filepath.Join(uploadsRoot, sourceRel)
		if _, err2 := os.Stat(alt); err2 == nil {
			srcAbs = alt
		} else {
			return "", "", fmt.Errorf("source not found: %s", sourceRel)
		}
	}

	cacheDir := filepath.Join(filepath.Dir(srcAbs), ".variants")
	base := strings.TrimSuffix(filepath.Base(srcAbs), filepath.Ext(srcAbs))
	outName := fmt.Sprintf("%s_%s_q%d.webp", base, variant.Label, int(variant.Quality))
	outAbs := filepath.Join(cacheDir, outName)

	if st, e := os.Stat(outAbs); e == nil && st.Size() > 0 {
		return outAbs, "image/webp", nil
	}

	variantMu.Lock()
	defer variantMu.Unlock()
	// Double-check after lock.
	if st, e := os.Stat(outAbs); e == nil && st.Size() > 0 {
		return outAbs, "image/webp", nil
	}

	info, err := os.Lstat(srcAbs)
	if err != nil || info.Mode()&os.ModeSymlink != 0 {
		return "", "", fmt.Errorf("rejected path")
	}
	f, err := os.Open(srcAbs)
	if err != nil {
		return "", "", err
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return "", "", fmt.Errorf("decode: %w", err)
	}

	resized := resizeToMaxWidth(img, variant.MaxWidth)
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", "", err
	}
	tmp := outAbs + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return "", "", err
	}
	opts := webp.DefaultOptions()
	opts.Quality = variant.Quality
	if err := webp.Encode(out, resized, opts); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return "", "", fmt.Errorf("webp encode: %w", err)
	}
	out.Close()
	if err := os.Rename(tmp, outAbs); err != nil {
		_ = os.Remove(tmp)
		return "", "", err
	}
	return outAbs, "image/webp", nil
}

func resizeToMaxWidth(src image.Image, maxW int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if maxW <= 0 || w <= maxW {
		return src
	}
	nh := h * maxW / w
	if nh < 1 {
		nh = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, maxW, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}
