package compression

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/klauspost/compress/zstd"
)

func TestNegotiateEncoding(t *testing.T) {
	for _, tc := range []struct{ accept, want string }{
		{"gzip", "gzip"}, {"gzip;q=0", ""}, {"xgzip", ""},
		{"br, gzip", "gzip"}, {"zstd;q=0.1, gzip;q=0.9", "gzip"},
		{"gzip, zstd", "zstd"}, {"gzip;q=0, *;q=1", "zstd"},
		{"gzip;q=invalid", ""}, {"gzip;q=2", ""}, {"GZIP;Q=0.5", "gzip"},
	} {
		t.Run(tc.accept, func(t *testing.T) {
			if got := negotiateEncoding([]string{tc.accept}, true); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func decodeBody(t *testing.T, encoding string, data []byte) string {
	t.Helper()
	switch encoding {
	case "gzip":
		reader, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		body, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	case "zstd":
		reader, err := zstd.NewReader(nil)
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		body, err := reader.DecodeAll(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	default:
		return string(data)
	}
}

func TestMiddlewareRoundTripStringAndBytes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, algorithm := range []string{"gzip", "zstd"} {
		for _, writeString := range []bool{false, true} {
			router := gin.New()
			router.Use(Middleware())
			router.GET("/", func(c *gin.Context) {
				c.Header("Content-Length", "11")
				c.Header("ETag", "\"original\"")
				if writeString {
					_, _ = c.Writer.WriteString("hello ")
					c.Writer.Flush()
					_, _ = c.Writer.WriteString("world")
				} else {
					_, _ = c.Writer.Write([]byte("hello world"))
				}
			})
			for i := 0; i < 2; i++ {
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.Header.Set("Accept-Encoding", algorithm)
				recorder := httptest.NewRecorder()
				router.ServeHTTP(recorder, req)
				if recorder.Header().Get("Content-Encoding") != algorithm {
					t.Fatalf("missing %s encoding", algorithm)
				}
				if got := decodeBody(t, algorithm, recorder.Body.Bytes()); got != "hello world" {
					t.Fatalf("decoded %q", got)
				}
				if recorder.Header().Get("Content-Length") != "" {
					t.Fatal("stale uncompressed content length")
				}
				if recorder.Header().Get("ETag") != "W/\"original\"" {
					t.Fatal("strong etag was not weakened")
				}
				if !strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/plain") {
					t.Fatal("content type sniffed from compressed bytes")
				}
			}
		}
	}
}

func TestMiddlewareSkipsIneligibleResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, contentType, cacheControl, encoding string
		status                                    int
	}{
		{name: "image", contentType: "image/png", status: 200},
		{name: "stream", contentType: "text/event-stream", status: 200},
		{name: "not-modified", status: 304},
		{name: "no-content", status: 204},
		{name: "partial", status: 206},
		{name: "no-transform", cacheControl: "public, no-transform", status: 200},
		{name: "already-encoded", encoding: "br", status: 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.Use(Middleware())
			router.GET("/", func(c *gin.Context) {
				c.Header("Content-Type", tc.contentType)
				c.Header("Cache-Control", tc.cacheControl)
				c.Header("Content-Encoding", tc.encoding)
				c.Status(tc.status)
				c.Writer.WriteHeaderNow()
				if tc.status != 204 && tc.status != 304 {
					_, _ = c.Writer.WriteString("original")
				}
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Accept-Encoding", "gzip")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)
			if got := recorder.Header().Get("Content-Encoding"); got != tc.encoding {
				t.Fatalf("unexpected encoding %q", got)
			}
		})
	}
}

func TestMiddlewarePreservesVaryAndUsesResponseType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Header("Vary", "Origin"); c.Next() }, Middleware())
	router.GET("/", func(c *gin.Context) { c.Header("Vary", "Origin"); c.String(200, "hello") })
	for _, accept := range []string{"gzip", "gzip;q=0", ""} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Encoding", accept)
		req.Header.Set("Content-Type", "image/png")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		vary := strings.Join(recorder.Header().Values("Vary"), ",")
		if !strings.Contains(vary, "Origin") || !strings.Contains(vary, "Accept-Encoding") {
			t.Fatalf("Vary lost: %s", vary)
		}
		want := ""
		if accept == "gzip" {
			want = "gzip"
		}
		if recorder.Header().Get("Content-Encoding") != want {
			t.Fatal("request Content-Type affected response compression")
		}
	}
}
