// Package middleware — HTTP response compression for low-bandwidth clients.
//
// Negotiates Brotli (preferred) then Gzip from Accept-Encoding. Skips already-
// compressed payloads (images, video, zip) and tiny responses.
package middleware

import (
	"bufio"
	"compress/gzip"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/andybalholm/brotli"
	"github.com/gin-gonic/gin"
)

const (
	minCompressBytes = 256
	gzipLevel        = gzip.DefaultCompression
	brotliLevel      = 4 // good CPU/ratio trade-off for API JSON on EDGE
)

var (
	gzipPool = sync.Pool{
		New: func() any {
			w, _ := gzip.NewWriterLevel(io.Discard, gzipLevel)
			return w
		},
	}
)

// Compression returns Gin middleware that compresses JSON/text responses.
// Clients should send: Accept-Encoding: br, gzip
func Compression() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodHead {
			c.Next()
			return
		}
		if strings.Contains(strings.ToLower(c.GetHeader("Connection")), "upgrade") {
			c.Next()
			return
		}
		encoding := negotiateEncoding(c.GetHeader("Accept-Encoding"))
		if encoding == "" {
			c.Next()
			return
		}

		w := &compressWriter{
			ResponseWriter: c.Writer,
			encoding:       encoding,
		}
		c.Writer = w
		defer w.Close()

		c.Next()
	}
}

func negotiateEncoding(header string) string {
	header = strings.ToLower(header)
	// Prefer Brotli for JSON over 2G (typically 15–25% smaller than Gzip).
	if strings.Contains(header, "br") {
		return "br"
	}
	if strings.Contains(header, "gzip") {
		return "gzip"
	}
	return ""
}

type compressWriter struct {
	gin.ResponseWriter
	encoding string
	writer   io.WriteCloser
	started  bool
	skipped  bool
}

func (w *compressWriter) WriteHeader(code int) {
	w.maybeInit(code)
	w.ResponseWriter.WriteHeader(code)
}

func (w *compressWriter) Write(data []byte) (int, error) {
	w.maybeInit(http.StatusOK)
	if w.skipped || w.writer == nil {
		return w.ResponseWriter.Write(data)
	}
	return w.writer.Write(data)
}

func (w *compressWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func (w *compressWriter) maybeInit(status int) {
	if w.started {
		return
	}
	w.started = true

	ct := w.Header().Get("Content-Type")
	ce := w.Header().Get("Content-Encoding")
	if ce != "" || status < 200 || status == http.StatusNoContent || status == http.StatusNotModified {
		w.skipped = true
		return
	}
	if !compressibleContentType(ct) {
		w.skipped = true
		return
	}

	w.Header().Del("Content-Length")
	w.Header().Set("Content-Encoding", w.encoding)
	w.Header().Set("Vary", "Accept-Encoding")

	switch w.encoding {
	case "br":
		bw := brotli.NewWriterLevel(w.ResponseWriter, brotliLevel)
		w.writer = bw
	case "gzip":
		gw := gzipPool.Get().(*gzip.Writer)
		gw.Reset(w.ResponseWriter)
		w.writer = &pooledGzip{Writer: gw}
	default:
		w.skipped = true
	}
}

func (w *compressWriter) Close() {
	if w.writer != nil {
		_ = w.writer.Close()
	}
}

func (w *compressWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}

func (w *compressWriter) Flush() {
	if f, ok := w.writer.(http.Flusher); ok {
		f.Flush()
	}
	w.ResponseWriter.Flush()
}

type pooledGzip struct {
	*gzip.Writer
}

func (p *pooledGzip) Close() error {
	err := p.Writer.Close()
	gzipPool.Put(p.Writer)
	return err
}

func compressibleContentType(ct string) bool {
	if ct == "" {
		return true // Gin JSON often sets type later; still compress
	}
	ct = strings.ToLower(ct)
	switch {
	case strings.Contains(ct, "json"),
		strings.Contains(ct, "text/"),
		strings.Contains(ct, "javascript"),
		strings.Contains(ct, "xml"),
		strings.Contains(ct, "svg"):
		return true
	case strings.Contains(ct, "image/"),
		strings.Contains(ct, "video/"),
		strings.Contains(ct, "audio/"),
		strings.Contains(ct, "zip"),
		strings.Contains(ct, "gzip"),
		strings.Contains(ct, "octet-stream"):
		return false
	default:
		return false
	}
}
