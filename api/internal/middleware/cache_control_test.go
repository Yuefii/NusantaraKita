package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCacheControlMiddleware(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		statusCode int
		wantHeader string
	}{
		{
			name:       "GET /v2/provinsi 200",
			method:     http.MethodGet,
			path:       "/v2/provinsi",
			statusCode: http.StatusOK,
			wantHeader: defaultCacheControlHeader,
		},
		{
			name:       "HEAD /v2/kab-kota 200",
			method:     http.MethodHead,
			path:       "/v2/kab-kota",
			statusCode: http.StatusOK,
			wantHeader: defaultCacheControlHeader,
		},
		{
			name:       "GET /v2/provinsi/999 404 not cached",
			method:     http.MethodGet,
			path:       "/v2/provinsi/999",
			statusCode: http.StatusNotFound,
			wantHeader: "",
		},
		{
			name:       "GET /v2/search 400 not cached",
			method:     http.MethodGet,
			path:       "/v2/search",
			statusCode: http.StatusBadRequest,
			wantHeader: "",
		},
		{
			name:       "GET /health not cached",
			method:     http.MethodGet,
			path:       "/health",
			statusCode: http.StatusOK,
			wantHeader: "",
		},
		{
			name:       "POST /v2/provinsi not cached",
			method:     http.MethodPost,
			path:       "/v2/provinsi",
			statusCode: http.StatusMethodNotAllowed,
			wantHeader: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			handler := CacheControl(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.statusCode)
			}))

			req := httptest.NewRequest(tc.method, tc.path, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if got := rec.Header().Get("Cache-Control"); got != tc.wantHeader {
				t.Fatalf("expected Cache-Control %q, got %q", tc.wantHeader, got)
			}
		})
	}
}
