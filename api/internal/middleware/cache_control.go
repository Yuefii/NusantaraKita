package middleware

import (
	"net/http"
	"strings"
)

const defaultCacheControlHeader = "public, max-age=86400"

type cacheControlResponseWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (w *cacheControlResponseWriter) WriteHeader(statusCode int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true

	if statusCode >= 200 && statusCode < 300 {
		if w.Header().Get("Cache-Control") == "" {
			w.Header().Set("Cache-Control", defaultCacheControlHeader)
		}
	}
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *cacheControlResponseWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *cacheControlResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// CacheControl sets Cache-Control: public, max-age=86400 on successful (2xx)
// read-only (GET/HEAD) responses for /v2/ API endpoints.
func CacheControl(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method != http.MethodGet && r.Method != http.MethodHead) || !strings.HasPrefix(r.URL.Path, "/v2/") {
			next.ServeHTTP(w, r)
			return
		}

		crw := &cacheControlResponseWriter{ResponseWriter: w}
		next.ServeHTTP(crw, r)
	})
}
