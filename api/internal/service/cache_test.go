package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestWithCacheFallbackToLocalCache(t *testing.T) {
	t.Run("Upstash error falls back to localCache populated by fetcher", func(t *testing.T) {
		var failRedis atomic.Bool
		failRedis.Store(true)

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if failRedis.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"result": ""})
		}))
		defer server.Close()

		svc := NewDaerahService(nil)
		svc.upstashURL = server.URL
		svc.upstashToken = "test-token"
		svc.httpClient = server.Client()

		const want = `{"data":["JAWA BARAT"]}`
		var fetches atomic.Int32
		fetcher := func() (any, error) {
			fetches.Add(1)
			return json.RawMessage(want), nil
		}

		// First call: Upstash returns 500, localCache misses -> calls fetcher and populates localCache.
		res1, err := svc.withCache(context.Background(), "prov_1", fetcher)
		if err != nil {
			t.Fatalf("first call failed: %v", err)
		}
		if string(res1.(json.RawMessage)) != want {
			t.Fatalf("got %s, want %s", res1, want)
		}
		if fetches.Load() != 1 {
			t.Fatalf("expected 1 fetch, got %d", fetches.Load())
		}

		// Second call: Upstash still fails with 500, should hit localCache without calling fetcher.
		res2, err := svc.withCache(context.Background(), "prov_1", fetcher)
		if err != nil {
			t.Fatalf("second call failed: %v", err)
		}
		if string(res2.(json.RawMessage)) != want {
			t.Fatalf("got %s, want %s", res2, want)
		}
		if fetches.Load() != 1 {
			t.Fatalf("expected fallback to localCache without refetch, got %d fetches", fetches.Load())
		}
	})

	t.Run("Upstash timeout falls back to localCache", func(t *testing.T) {
		var slowRedis atomic.Bool
		slowRedis.Store(true)

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if slowRedis.Load() {
				time.Sleep(150 * time.Millisecond)
			}
			json.NewEncoder(w).Encode(map[string]string{"result": `{"data":["BALI"]}`})
		}))
		defer server.Close()

		svc := NewDaerahService(nil)
		svc.upstashURL = server.URL
		svc.upstashToken = "test-token"
		svc.httpClient = &http.Client{Timeout: 30 * time.Millisecond}

		const want = `{"data":["BALI"]}`
		var fetches atomic.Int32
		fetcher := func() (any, error) {
			fetches.Add(1)
			return json.RawMessage(want), nil
		}

		// First call: Upstash times out -> fetcher runs and populates localCache.
		res1, err := svc.withCache(context.Background(), "prov_bali", fetcher)
		if err != nil {
			t.Fatalf("first call failed: %v", err)
		}
		if string(res1.(json.RawMessage)) != want || fetches.Load() != 1 {
			t.Fatalf("unexpected first result=%s fetches=%d", res1, fetches.Load())
		}

		// Second call: Upstash still times out -> localCache serves without calling fetcher.
		res2, err := svc.withCache(context.Background(), "prov_bali", fetcher)
		if err != nil {
			t.Fatalf("second call failed: %v", err)
		}
		if string(res2.(json.RawMessage)) != want || fetches.Load() != 1 {
			t.Fatalf("expected localCache hit on timeout, got result=%s fetches=%d", res2, fetches.Load())
		}
	})

	t.Run("Upstash hit populates localCache for subsequent Upstash failure", func(t *testing.T) {
		var failRedis atomic.Bool
		const want = `{"data":["ACEH"]}`

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if failRedis.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"result": want})
		}))
		defer server.Close()

		svc := NewDaerahService(nil)
		svc.upstashURL = server.URL
		svc.upstashToken = "test-token"
		svc.httpClient = server.Client()

		var fetches atomic.Int32
		fetcher := func() (any, error) {
			fetches.Add(1)
			return json.RawMessage(want), nil
		}

		// First call: Upstash hits and warms localCache.
		res1, err := svc.withCache(context.Background(), "prov_aceh", fetcher)
		if err != nil {
			t.Fatalf("first call failed: %v", err)
		}
		if string(res1.(json.RawMessage)) != want || fetches.Load() != 0 {
			t.Fatalf("unexpected first call result=%s fetches=%d", res1, fetches.Load())
		}

		// Now Upstash goes down; localCache should serve the cached value.
		failRedis.Store(true)
		res2, err := svc.withCache(context.Background(), "prov_aceh", fetcher)
		if err != nil {
			t.Fatalf("second call failed: %v", err)
		}
		if string(res2.(json.RawMessage)) != want || fetches.Load() != 0 {
			t.Fatalf("expected localCache fallback after Upstash outage, got result=%s fetches=%d", res2, fetches.Load())
		}
	})
}
