package utils

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
)

// VideoConversionResult holds the converted HLS stream info.
type VideoConversionResult struct {
	MasterPlaylistURL string `json:"master_playlist_url"` // e.g. /uploads/videos/abc/master.m3u8
	PosterURL         string `json:"poster_url"`          // e.g. /uploads/videos/abc/poster.webp
	DurationSeconds   int    `json:"duration_seconds"`
	FallbackURL       string `json:"fallback_url,omitempty"`
}

// GetFFmpegPath returns the executable path for ffmpeg from environment or PATH.
func GetFFmpegPath() string {
	if p := os.Getenv("FFMPEG_PATH"); p != "" {
		return p
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	return "ffmpeg"
}

// IsFFmpegAvailable checks if ffmpeg is executable on the system.
func IsFFmpegAvailable() bool {
	cmd := exec.Command(GetFFmpegPath(), "-version")
	return cmd.Run() == nil
}

// UploadAndConvertVideo stores one video under a generated directory.
// The client filename, Content-Type, and extension are ignored.
func UploadAndConvertVideo(file *multipart.FileHeader, subDir string) (*VideoConversionResult, error) {
	return SaveVideo(nil, file, subDir)
}

// SaveVideo is UploadAndConvertVideo with the request used for quota and file count.
func SaveVideo(c *gin.Context, file *multipart.FileHeader, subDir string) (*VideoConversionResult, error) {
	if file == nil {
		return nil, ErrUploadRejected
	}
	subDir, err := cleanSubdir(subDir)
	if err != nil {
		return nil, err
	}
	if err := noteFiles(c, 1); err != nil {
		return nil, err
	}
	src, err := file.Open()
	if err != nil {
		return nil, ErrUploadRejected
	}
	defer src.Close()

	header := make([]byte, 16)
	n, err := io.ReadFull(src, header)
	if err != nil && err != io.ErrUnexpectedEOF {
		return nil, ErrUploadRejected
	}
	header = header[:n]
	if dangerous(header) {
		return nil, ErrUploadRejected
	}
	ext := sniffVideo(header)
	if ext == "" {
		return nil, ErrUploadRejected
	}
	rest, err := readCapped(src, MaxVideoBytes-int64(len(header)))
	if err != nil {
		return nil, ErrUploadRejected
	}
	payload := append(header, rest...)
	if err := chargeQuota(c, int64(len(payload))); err != nil {
		return nil, err
	}

	videoID := newStoredName("")
	targetDir, err := withinRoot(StorageRoot(), filepath.Join(StorageRoot(), filepath.FromSlash(subDir), videoID))
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(targetDir, dirPerm); err != nil {
		return nil, fmt.Errorf("store video")
	}
	rawFilePath := filepath.Join(targetDir, "original"+ext)
	if _, err := writeFile(rawFilePath, bytes.NewReader(payload)); err != nil {
		_ = os.RemoveAll(targetDir)
		return nil, fmt.Errorf("store video")
	}

	result := &VideoConversionResult{
		MasterPlaylistURL: publicURL(subDir, videoID+"/master.m3u8"),
		PosterURL:         publicURL(subDir, videoID+"/poster.webp"),
		FallbackURL:       publicURL(subDir, videoID+"/original"+ext),
	}
	if !IsFFmpegAvailable() {
		log.Printf("[VideoConverter] ffmpeg is not available; stored the inspected original")
		_ = hardenTree(targetDir)
		return result, nil
	}
	if err := generateHLSWithFFmpeg(rawFilePath, targetDir); err != nil || !fileExists(filepath.Join(targetDir, "master.m3u8")) {
		_ = os.RemoveAll(targetDir)
		return nil, ErrUploadRejected
	}
	_ = extractPosterWebP(rawFilePath, filepath.Join(targetDir, "poster.webp"))
	_ = os.Remove(rawFilePath)
	result.FallbackURL = ""
	if err := hardenTree(targetDir); err != nil {
		_ = os.RemoveAll(targetDir)
		return nil, ErrUploadRejected
	}
	return result, nil
}

func ffmpegCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, GetFFmpegPath(), args...)
	cmd.Stdin = nil
	return cmd
}

func transcodeTooLarge(dir string) bool {
	var total int64
	_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total > 180<<20
}

func hardenTree(dir string) error {
	if transcodeTooLarge(dir) {
		return ErrUploadRejected
	}
	return filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return ErrUploadRejected
		}
		if info.IsDir() {
			return os.Chmod(path, dirPerm)
		}
		return os.Chmod(path, filePerm)
	})
}

// generateHLSWithFFmpeg runs FFmpeg to create multi-bitrate HLS streams.
func generateHLSWithFFmpeg(inputFile, outDir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	base := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-i", inputFile}
	args := func(extra ...string) []string {
		out := make([]string, 0, len(base)+len(extra))
		out = append(out, base...)
		return append(out, extra...)
	}

	// 1. Generate 360p stream (Low bandwidth / 2G-3G: ~400k)
	cmd360 := ffmpegCommand(ctx, args(
		"-vf", "scale=w=640:h=360:force_original_aspect_ratio=decrease",
		"-c:a", "aac", "-ar", "44100", "-b:a", "64k",
		"-c:v", "h264", "-profile:v", "main", "-crf", "22",
		"-g", "48", "-keyint_min", "48", "-sc_threshold", "0",
		"-b:v", "400k", "-maxrate", "500k", "-bufsize", "800k",
		"-hls_time", "6", "-hls_playlist_type", "vod",
		"-hls_segment_filename", filepath.Join(outDir, "stream_360p_%03d.ts"),
		filepath.Join(outDir, "stream_360p.m3u8"),
	)...)
	_ = cmd360.Run()
	if transcodeTooLarge(outDir) {
		return ErrUploadRejected
	}

	// 2. Generate 480p stream (Medium bandwidth / 3G-4G: ~800k)
	cmd480 := ffmpegCommand(ctx, args(
		"-vf", "scale=w=854:h=480:force_original_aspect_ratio=decrease",
		"-c:a", "aac", "-ar", "44100", "-b:a", "96k",
		"-c:v", "h264", "-profile:v", "main", "-crf", "21",
		"-g", "48", "-keyint_min", "48", "-sc_threshold", "0",
		"-b:v", "800k", "-maxrate", "1000k", "-bufsize", "1600k",
		"-hls_time", "6", "-hls_playlist_type", "vod",
		"-hls_segment_filename", filepath.Join(outDir, "stream_480p_%03d.ts"),
		filepath.Join(outDir, "stream_480p.m3u8"),
	)...)
	_ = cmd480.Run()
	if transcodeTooLarge(outDir) {
		return ErrUploadRejected
	}

	// 3. Generate 720p stream (High bandwidth / 4G-WiFi: ~1800k)
	cmd720 := ffmpegCommand(ctx, args(
		"-vf", "scale=w=1280:h=720:force_original_aspect_ratio=decrease",
		"-c:a", "aac", "-ar", "44100", "-b:a", "128k",
		"-c:v", "h264", "-profile:v", "high", "-crf", "20",
		"-g", "48", "-keyint_min", "48", "-sc_threshold", "0",
		"-b:v", "1800k", "-maxrate", "2200k", "-bufsize", "3600k",
		"-hls_time", "6", "-hls_playlist_type", "vod",
		"-hls_segment_filename", filepath.Join(outDir, "stream_720p_%03d.ts"),
		filepath.Join(outDir, "stream_720p.m3u8"),
	)...)
	_ = cmd720.Run()
	if transcodeTooLarge(outDir) {
		return ErrUploadRejected
	}

	// 4. Build Master Playlist master.m3u8 combining available variants
	var masterContent bytes.Buffer
	masterContent.WriteString("#EXTM3U\n")
	masterContent.WriteString("#EXT-X-VERSION:3\n")

	if fileExists(filepath.Join(outDir, "stream_360p.m3u8")) {
		masterContent.WriteString("#EXT-X-STREAM-INF:BANDWIDTH=464000,RESOLUTION=640x360,NAME=\"360p\"\n")
		masterContent.WriteString("stream_360p.m3u8\n")
	}
	if fileExists(filepath.Join(outDir, "stream_480p.m3u8")) {
		masterContent.WriteString("#EXT-X-STREAM-INF:BANDWIDTH=896000,RESOLUTION=854x480,NAME=\"480p\"\n")
		masterContent.WriteString("stream_480p.m3u8\n")
	}
	if fileExists(filepath.Join(outDir, "stream_720p.m3u8")) {
		masterContent.WriteString("#EXT-X-STREAM-INF:BANDWIDTH=1928000,RESOLUTION=1280x720,NAME=\"720p\"\n")
		masterContent.WriteString("stream_720p.m3u8\n")
	}

	masterPath := filepath.Join(outDir, "master.m3u8")
	return os.WriteFile(masterPath, masterContent.Bytes(), filePerm)
}

// extractPosterWebP takes a video snapshot at 1s and writes it to a WebP file.
func extractPosterWebP(inputFile, posterPath string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := ffmpegCommand(ctx, "-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-ss", "00:00:01", "-i", inputFile,
		"-vframes", "1", "-c:v", "libwebp", "-quality", "75", posterPath)
	return cmd.Run()
}

// LooksLikeVideo reports whether the bytes are a supported video container.
// The filename and Content-Type are not consulted.
func LooksLikeVideo(file *multipart.FileHeader) bool {
	if file == nil {
		return false
	}
	src, err := file.Open()
	if err != nil {
		return false
	}
	defer src.Close()
	buf := make([]byte, 16)
	n, err := io.ReadFull(src, buf)
	if err != nil && err != io.ErrUnexpectedEOF {
		return false
	}
	return sniffVideo(buf[:n]) != ""
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && st.Size() > 0
}
