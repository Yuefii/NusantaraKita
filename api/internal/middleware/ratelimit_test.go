package middleware

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
)

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
}

func TestRateLimiterBurstAndRefill(t *testing.T) {
	current := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cfg := DefaultRateLimitConfig()
	cfg.RPS = 2
	cfg.Burst = 3

	rl := NewRateLimiter(cfg)
	rl.now = func() time.Time { return current }
	handler := rl.Middleware(okHandler())

	// 3 request pertama dalam burst harus diizinkan.
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
		req.RemoteAddr = "203.0.113.10:12345"
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, w.Code)
		}
	}

	// Request ke-4 seketika harus ditolak dengan 429 dan body JSON standar.
	req := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
	req.RemoteAddr = "203.0.113.10:12345"
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}
	retryAfter, err := strconv.Atoi(w.Header().Get("Retry-After"))
	if err != nil || retryAfter < 1 {
		t.Errorf("expected Retry-After >= 1, got %q", w.Header().Get("Retry-After"))
	}

	var errResp rateLimitErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if errResp.Error.Code != "RATE_LIMIT_EXCEEDED" {
		t.Errorf("expected error code RATE_LIMIT_EXCEEDED, got %q", errResp.Error.Code)
	}
	if errResp.Error.Message != "Terlalu banyak permintaan, silakan coba lagi nanti" {
		t.Errorf("unexpected error message: %q", errResp.Error.Message)
	}

	// Majukan waktu 500ms pada RPS=2 -> 1 token terisi kembali.
	current = current.Add(500 * time.Millisecond)
	wRefill := httptest.NewRecorder()
	handler.ServeHTTP(wRefill, req)
	if wRefill.Code != http.StatusOK {
		t.Fatalf("expected 200 after token refill, got %d", wRefill.Code)
	}
}

func TestRateLimiterIsolatesPerIP(t *testing.T) {
	cfg := DefaultRateLimitConfig()
	cfg.RPS = 1
	cfg.Burst = 1

	rl := NewRateLimiter(cfg)
	rl.now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	handler := rl.Middleware(okHandler())

	// Habiskan kuota IP A.
	reqA := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
	reqA.RemoteAddr = "198.51.100.1:1000"
	wA1 := httptest.NewRecorder()
	handler.ServeHTTP(wA1, reqA)
	if wA1.Code != http.StatusOK {
		t.Fatalf("expected IP A first request 200, got %d", wA1.Code)
	}

	wA2 := httptest.NewRecorder()
	handler.ServeHTTP(wA2, reqA)
	if wA2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected IP A second request 429, got %d", wA2.Code)
	}

	// IP B tetap diizinkan.
	reqB := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
	reqB.RemoteAddr = "198.51.100.2:2000"
	wB := httptest.NewRecorder()
	handler.ServeHTTP(wB, reqB)
	if wB.Code != http.StatusOK {
		t.Fatalf("expected IP B to have separate bucket (200), got %d", wB.Code)
	}
}

func TestRateLimiterSkipsHealthAndOptionsAndDisabled(t *testing.T) {
	t.Run("skips /health and OPTIONS", func(t *testing.T) {
		cfg := DefaultRateLimitConfig()
		cfg.RPS = 1
		cfg.Burst = 1
		rl := NewRateLimiter(cfg)
		rl.now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
		handler := rl.Middleware(okHandler())

		for i := 0; i < 5; i++ {
			reqHealth := httptest.NewRequest(http.MethodGet, "/health", nil)
			reqHealth.RemoteAddr = "192.0.2.5:1111"
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, reqHealth)
			if w.Code != http.StatusOK {
				t.Fatalf("/health iteration %d: expected 200, got %d", i, w.Code)
			}

			reqOpt := httptest.NewRequest(http.MethodOptions, "/v2/desa-kel", nil)
			reqOpt.RemoteAddr = "192.0.2.5:1111"
			wOpt := httptest.NewRecorder()
			handler.ServeHTTP(wOpt, reqOpt)
			if wOpt.Code != http.StatusOK {
				t.Fatalf("OPTIONS iteration %d: expected 200, got %d", i, wOpt.Code)
			}
		}
	})

	t.Run("disabled bypasses limiting", func(t *testing.T) {
		cfg := DefaultRateLimitConfig()
		cfg.Enabled = false
		cfg.Burst = 1
		handler := NewRateLimiter(cfg).Middleware(okHandler())

		for i := 0; i < 5; i++ {
			req := httptest.NewRequest(http.MethodGet, "/v2/desa-kel", nil)
			req.RemoteAddr = "192.0.2.9:1111"
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("disabled iteration %d: expected 200, got %d", i, w.Code)
			}
		}
	})
}

func TestRateLimiterTrustProxyExtraction(t *testing.T) {
	t.Run("TrustProxy=false ignores proxy headers", func(t *testing.T) {
		cfg := DefaultRateLimitConfig()
		cfg.TrustProxy = false
		cfg.Burst = 1
		rl := NewRateLimiter(cfg)
		rl.now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
		handler := rl.Middleware(okHandler())

		req1 := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
		req1.RemoteAddr = "10.0.0.1:1234"
		req1.Header.Set("X-Forwarded-For", "198.51.100.1")
		w1 := httptest.NewRecorder()
		handler.ServeHTTP(w1, req1)
		if w1.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w1.Code)
		}

		// Header spoofed berbeda tapi RemoteAddr sama -> harus tetap kena limit 10.0.0.1.
		req2 := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
		req2.RemoteAddr = "10.0.0.1:5678"
		req2.Header.Set("CF-Connecting-IP", "198.51.100.2")
		req2.Header.Set("X-Real-IP", "198.51.100.3")
		req2.Header.Set("X-Forwarded-For", "198.51.100.4")
		w2 := httptest.NewRecorder()
		handler.ServeHTTP(w2, req2)
		if w2.Code != http.StatusTooManyRequests {
			t.Fatalf("expected 429 when proxy headers ignored, got %d", w2.Code)
		}
	})

	t.Run("TrustProxy=true prioritizes CF-Connecting-IP, X-Real-IP, then X-Forwarded-For", func(t *testing.T) {
		reqCF := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
		reqCF.RemoteAddr = "10.0.0.1:1234"
		reqCF.Header.Set("CF-Connecting-IP", "203.0.113.5")
		reqCF.Header.Set("X-Real-IP", "198.51.100.5")
		reqCF.Header.Set("X-Forwarded-For", "192.0.2.5, 10.0.0.1")
		if got := extractClientIP(reqCF, true); got != "203.0.113.5" {
			t.Errorf("expected CF-Connecting-IP 203.0.113.5, got %q", got)
		}

		reqReal := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
		reqReal.RemoteAddr = "10.0.0.1:1234"
		reqReal.Header.Set("X-Real-IP", "198.51.100.5")
		reqReal.Header.Set("X-Forwarded-For", "192.0.2.5, 10.0.0.1")
		if got := extractClientIP(reqReal, true); got != "198.51.100.5" {
			t.Errorf("expected X-Real-IP 198.51.100.5, got %q", got)
		}

		reqXFF := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
		reqXFF.RemoteAddr = "10.0.0.1:1234"
		reqXFF.Header.Set("X-Forwarded-For", "192.0.2.5, 10.0.0.1")
		if got := extractClientIP(reqXFF, true); got != "192.0.2.5" {
			t.Errorf("expected first XFF IP 192.0.2.5, got %q", got)
		}

		// Header tidak valid harus fallback ke RemoteAddr.
		reqInvalid := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
		reqInvalid.RemoteAddr = "10.0.0.2:1234"
		reqInvalid.Header.Set("X-Forwarded-For", "not-an-ip")
		if got := extractClientIP(reqInvalid, true); got != "10.0.0.2" {
			t.Errorf("expected fallback to RemoteAddr 10.0.0.2, got %q", got)
		}
	})
}

func TestRateLimiterBoundedTrackedIPsAndIdleEviction(t *testing.T) {
	current := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cfg := DefaultRateLimitConfig()
	cfg.MaxTrackedIPs = 3
	cfg.IdleTTL = 5 * time.Minute
	cfg.Burst = 1

	rl := NewRateLimiter(cfg)
	rl.now = func() time.Time { return current }

	// Masukkan 3 IP berbeda -> kapasitas penuh.
	for i := 1; i <= 3; i++ {
		rl.allow(fmt.Sprintf("192.0.2.%d", i), current)
	}
	if rl.trackedIPCount() != 3 {
		t.Fatalf("expected 3 tracked IPs, got %d", rl.trackedIPCount())
	}

	// Masukkan IP ke-4 tanpa idle expiry -> harus tetap bounded di 3 (eviksi LRU IP 1).
	rl.allow("192.0.2.4", current)
	if rl.trackedIPCount() != 3 {
		t.Fatalf("expected tracked IPs bounded at 3, got %d", rl.trackedIPCount())
	}

	// Majukan waktu melewati IdleTTL lalu masukkan 1 IP baru -> semua entri idle dibersihkan.
	current = current.Add(6 * time.Minute)
	rl.allow("192.0.2.5", current)
	if rl.trackedIPCount() != 1 {
		t.Fatalf("expected idle IPs purged leaving 1, got %d", rl.trackedIPCount())
	}
}

func TestLoadRateLimitConfigFromEnv(t *testing.T) {
	t.Run("defaults when empty or invalid", func(t *testing.T) {
		t.Setenv("RATE_LIMIT_ENABLED", "maybe")
		t.Setenv("RATE_LIMIT_RPS", "-5")
		t.Setenv("RATE_LIMIT_BURST", "0")
		t.Setenv("RATE_LIMIT_TRUST_PROXY", "invalid")

		cfg := LoadRateLimitConfigFromEnv()
		if !cfg.Enabled || cfg.RPS != DefaultRateLimitRPS || cfg.Burst != DefaultRateLimitBurst || cfg.TrustProxy {
			t.Fatalf("unexpected fallback config: %+v", cfg)
		}
	})

	t.Run("parses valid values", func(t *testing.T) {
		t.Setenv("RATE_LIMIT_ENABLED", "false")
		t.Setenv("RATE_LIMIT_RPS", "12.5")
		t.Setenv("RATE_LIMIT_BURST", "25")
		t.Setenv("RATE_LIMIT_TRUST_PROXY", "true")

		cfg := LoadRateLimitConfigFromEnv()
		if cfg.Enabled || cfg.RPS != 12.5 || cfg.Burst != 25 || !cfg.TrustProxy {
			t.Fatalf("unexpected parsed config: %+v", cfg)
		}
	})
}

func TestRateLimiterConcurrentAccess(t *testing.T) {
	cfg := DefaultRateLimitConfig()
	cfg.MaxTrackedIPs = 20
	cfg.RPS = 100
	cfg.Burst = 50
	handler := NewRateLimiter(cfg).Middleware(okHandler())

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				req := httptest.NewRequest(http.MethodGet, "/v2/provinsi", nil)
				req.RemoteAddr = fmt.Sprintf("198.51.100.%d:1234", (id*50+i)%30+1)
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, req)
				if w.Code != http.StatusOK && w.Code != http.StatusTooManyRequests {
					t.Errorf("unexpected status %d", w.Code)
				}
			}
		}(g)
	}
	wg.Wait()
}
