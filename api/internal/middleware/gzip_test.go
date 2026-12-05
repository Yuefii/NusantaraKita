package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGzipMiddleware_CompressesWhenAccepted(t *testing.T) {
	payload := strings.Repeat(`{"kode":"11","nama":"Aceh"}`, 20)
	handler := Gzip(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "999999")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(payload))
	}))

	req := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("expected Content-Encoding gzip, got %q", got)
	}
	if got := rec.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("expected Vary to contain Accept-Encoding, got %q", got)
	}
	if got := rec.Header().Get("Content-Length"); got != "" {
		t.Fatalf("expected Content-Length to be removed, got %q", got)
	}

	gzReader, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("failed to create gzip reader: %v", err)
	}
	defer gzReader.Close()

	decompressed, err := io.ReadAll(gzReader)
	if err != nil {
		t.Fatalf("failed to decompress body: %v", err)
	}
	if string(decompressed) != payload {
		t.Fatalf("decompressed payload mismatch")
	}
}

func TestGzipMiddleware_SkipsWhenNotAcceptedOrHead(t *testing.T) {
	payload := `{"status":"ok"}`
	handler := Gzip(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte(payload))
		}
	}))

	tests := []struct {
		name           string
		method         string
		acceptEncoding string
		wantBody       string
	}{
		{
			name:           "no accept-encoding",
			method:         http.MethodGet,
			acceptEncoding: "",
			wantBody:       payload,
		},
		{
			name:           "gzip q=0",
			method:         http.MethodGet,
			acceptEncoding: "gzip;q=0",
			wantBody:       payload,
		},
		{
			name:           "HEAD request",
			method:         http.MethodHead,
			acceptEncoding: "gzip",
			wantBody:       "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/v2/provinsi", nil)
			if tc.acceptEncoding != "" {
				req.Header.Set("Accept-Encoding", tc.acceptEncoding)
			}
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if got := rec.Header().Get("Content-Encoding"); got != "" {
				t.Fatalf("expected empty Content-Encoding, got %q", got)
			}
			if got := rec.Body.String(); got != tc.wantBody {
				t.Fatalf("expected body %q, got %q", tc.wantBody, got)
			}
		})
	}
}

func TestGzipMiddleware_SkipsNoContent(t *testing.T) {
	handler := Gzip(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected status 204, got %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("expected empty Content-Encoding for 204, got %q", got)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("expected empty body for 204, got %d bytes", rec.Body.Len())
	}
}
