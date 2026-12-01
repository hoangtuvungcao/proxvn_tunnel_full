package compression

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/klauspost/compress/zstd"
)

// Compression levels
const (
	DefaultCompressionLevel = 6
	BestSpeed               = 1
	BestCompression         = 9
)

// gzipWriterPool để tái sử dụng gzip writers
var gzipWriterPool = sync.Pool{
	New: func() interface{} {
		w, _ := gzip.NewWriterLevel(io.Discard, DefaultCompressionLevel)
		return w
	},
}

// CompressedWriter wrapper cho response writer
type CompressedWriter struct {
	gin.ResponseWriter
	writer      io.WriteCloser
	compress    bool
	algorithm   string
	config      CompressionConfig
	initialized bool
	pooledGzip  *gzip.Writer
}

func (w *CompressedWriter) Write(data []byte) (int, error) {
	w.initialize(data)
	if w.compress {
		return w.writer.Write(data)
	}
	return w.ResponseWriter.Write(data)
}

func (w *CompressedWriter) initialize(data []byte) {
	if w.initialized {
		return
	}
	w.initialized = true
	header := w.Header()
	addVary(header, "Accept-Encoding")
	if w.algorithm == "" {
		return
	}
	status := w.Status()
	if status < 200 || status == http.StatusNoContent || status == http.StatusNotModified || status == http.StatusPartialContent || header.Get("Content-Encoding") != "" || hasNoTransform(header.Values("Cache-Control")) {
		return
	}
	contentType := header.Get("Content-Type")
	if contentType == "" {
		if len(data) == 0 {
			return
		}
		contentType = http.DetectContentType(data)
		header.Set("Content-Type", contentType)
	}
	if shouldSkipCompression(contentType) || matchesSkipType(contentType, w.config.SkipTypes) {
		return
	}
	switch w.algorithm {
	case "gzip":
		level := w.config.GzipLevel
		if level == 0 || level == DefaultCompressionLevel {
			w.pooledGzip = gzipWriterPool.Get().(*gzip.Writer)
			w.pooledGzip.Reset(w.ResponseWriter)
			w.writer = w.pooledGzip
		} else {
			writer, err := gzip.NewWriterLevel(w.ResponseWriter, level)
			if err != nil {
				return
			}
			w.writer = writer
		}
	case "zstd":
		writer, err := zstd.NewWriter(w.ResponseWriter, zstd.WithEncoderLevel(zstd.EncoderLevelFromZstd(w.config.ZstdLevel)), zstd.WithEncoderConcurrency(1))
		if err != nil {
			return
		}
		w.writer = writer
	default:
		return
	}
	w.compress = true
	header.Del("Content-Length")
	header.Set("Content-Encoding", w.algorithm)
	header.Set("X-Compressed", "true")
	if etag := header.Get("ETag"); strings.HasPrefix(etag, "\"") {
		header.Set("ETag", "W/"+etag)
	}
}

func (w *CompressedWriter) WriteString(data string) (int, error) {
	return w.Write([]byte(data))
}

func (w *CompressedWriter) WriteHeaderNow() {
	w.initialize(nil)
	w.ResponseWriter.WriteHeaderNow()
}

func (w *CompressedWriter) Flush() {
	w.initialize(nil)
	if flusher, ok := w.writer.(interface{ Flush() error }); ok && w.compress {
		_ = flusher.Flush()
	}
	w.ResponseWriter.Flush()
}

func (w *CompressedWriter) close() {
	if w.writer != nil {
		_ = w.writer.Close()
		w.writer = nil
	}
	if w.pooledGzip != nil {
		w.pooledGzip.Reset(io.Discard)
		gzipWriterPool.Put(w.pooledGzip)
		w.pooledGzip = nil
	}
}

// Middleware trả về Gin middleware cho compression
func Middleware(config ...CompressionConfig) gin.HandlerFunc {
	var cfg CompressionConfig
	if len(config) > 0 {
		cfg = config[0]
	} else {
		cfg = DefaultConfig()
	}

	return func(c *gin.Context) {
		// Skip nếu không enable
		if !cfg.Enable || c.Writer.Written() {
			c.Next()
			return
		}

		addVary(c.Writer.Header(), "Accept-Encoding")
		algorithm := negotiateEncoding(c.Request.Header.Values("Accept-Encoding"), cfg.EnableZstd)
		if c.Request.Method == http.MethodHead || c.Request.Header.Get("Range") != "" {
			algorithm = ""
		}

		originalWriter := c.Writer
		writer := &CompressedWriter{ResponseWriter: originalWriter, algorithm: algorithm, config: cfg}
		c.Writer = writer
		defer func() {
			writer.close()
			if !writer.initialized {
				addVary(originalWriter.Header(), "Accept-Encoding")
			}
			c.Writer = originalWriter
		}()
		c.Next()
	}
}

func negotiateEncoding(values []string, enableZstd bool) string {
	qualities := make(map[string]float64)
	for _, value := range values {
		for _, encoding := range strings.Split(value, ",") {
			parts := strings.Split(encoding, ";")
			name := strings.ToLower(strings.TrimSpace(parts[0]))
			q := 1.0
			for _, parameter := range parts[1:] {
				pair := strings.SplitN(strings.TrimSpace(parameter), "=", 2)
				if strings.EqualFold(strings.TrimSpace(pair[0]), "q") {
					q = 0
					if len(pair) == 2 {
						if parsed, err := strconv.ParseFloat(strings.TrimSpace(pair[1]), 64); err == nil && parsed >= 0 && parsed <= 1 {
							q = parsed
						}
					}
				}
			}
			if previous, exists := qualities[name]; !exists || q > previous {
				qualities[name] = q
			}
		}
	}
	quality := func(name string) float64 {
		if q, exists := qualities[name]; exists {
			return q
		}
		return qualities["*"]
	}
	gzipQ := quality("gzip")
	if zstdQ := quality("zstd"); enableZstd && zstdQ > 0 && zstdQ >= gzipQ {
		return "zstd"
	}
	if gzipQ > 0 {
		return "gzip"
	}
	return ""
}

func addVary(header http.Header, name string) {
	for _, value := range header.Values("Vary") {
		for _, existing := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(existing), name) || strings.TrimSpace(existing) == "*" {
				return
			}
		}
	}
	header.Add("Vary", name)
}

func hasNoTransform(values []string) bool {
	for _, value := range values {
		for _, directive := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(directive), "no-transform") {
				return true
			}
		}
	}
	return false
}

// CompressionConfig cấu hình compression
type CompressionConfig struct {
	Enable       bool
	GzipLevel    int
	ZstdLevel    int
	EnableBrotli bool // Reserved; unsupported encodings are never selected.
	EnableZstd   bool
	SkipTypes    []string
}

// DefaultConfig trả về cấu hình mặc định
func DefaultConfig() CompressionConfig {
	return CompressionConfig{
		Enable:       true,
		GzipLevel:    DefaultCompressionLevel,
		ZstdLevel:    3,
		EnableBrotli: false,
		EnableZstd:   true,
		SkipTypes: []string{
			"image/jpeg",
			"image/png",
			"image/gif",
			"image/webp",
			"video/",
			"audio/",
			"application/zip",
			"application/gzip",
			"application/x-gzip",
			"text/event-stream",
		},
	}
}

// shouldSkipCompression kiểm tra xem có nên skip compression không
func shouldSkipCompression(contentType string) bool {
	return matchesSkipType(contentType, DefaultConfig().SkipTypes)
}

func matchesSkipType(contentType string, skipTypes []string) bool {
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	for _, skip := range skipTypes {
		if skip != "" && strings.HasPrefix(contentType, strings.ToLower(skip)) {
			return true
		}
	}
	return false
}

// CompressResponse helper để compress response
func CompressResponse(data []byte, level int) ([]byte, error) {
	var buf bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buf, level)
	if err != nil {
		return nil, err
	}

	if _, err := writer.Write(data); err != nil {
		_ = writer.Close()
		return nil, err
	}

	if err := writer.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
