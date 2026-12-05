package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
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

func TestLocalCacheBoundedEviction(t *testing.T) {
	svc := NewDaerahServiceWithCacheSize(nil, 2)
	svc.upstashURL = ""

	var fetches atomic.Int32
	makeFetcher := func(val string) func() (any, error) {
		return func() (any, error) {
			fetches.Add(1)
			return json.RawMessage(val), nil
		}
	}

	if _, err := svc.withCache(context.Background(), "k1", makeFetcher(`"v1"`)); err != nil {
		t.Fatalf("k1 fetch failed: %v", err)
	}
	if _, err := svc.withCache(context.Background(), "k2", makeFetcher(`"v2"`)); err != nil {
		t.Fatalf("k2 fetch failed: %v", err)
	}

	// Hit k1 agar menjadi MRU dan k2 menjadi LRU.
	if _, err := svc.withCache(context.Background(), "k1", makeFetcher(`"v1-new"`)); err != nil {
		t.Fatalf("k1 hit failed: %v", err)
	}
	if fetches.Load() != 2 {
		t.Fatalf("expected 2 fetches so far, got %d", fetches.Load())
	}

	// Tambah k3 pada kapasitas 2 -> k2 harus tereviksi.
	if _, err := svc.withCache(context.Background(), "k3", makeFetcher(`"v3"`)); err != nil {
		t.Fatalf("k3 fetch failed: %v", err)
	}
	if svc.localCache.Len() != 2 {
		t.Fatalf("expected localCache len 2, got %d", svc.localCache.Len())
	}

	// k1 dan k3 harus tetap hit (fetches tetap 3).
	if _, err := svc.withCache(context.Background(), "k1", makeFetcher(`"v1-refetch"`)); err != nil {
		t.Fatalf("k1 second hit failed: %v", err)
	}
	if _, err := svc.withCache(context.Background(), "k3", makeFetcher(`"v3-refetch"`)); err != nil {
		t.Fatalf("k3 hit failed: %v", err)
	}
	if fetches.Load() != 3 {
		t.Fatalf("expected k1 and k3 to remain cached (3 fetches), got %d", fetches.Load())
	}

	// k2 harus sudah tereviksi sehingga memicu fetcher lagi.
	if _, err := svc.withCache(context.Background(), "k2", makeFetcher(`"v2-refetch"`)); err != nil {
		t.Fatalf("k2 refetch failed: %v", err)
	}
	if fetches.Load() != 4 {
		t.Fatalf("expected k2 to be evicted and refetched (4 fetches), got %d", fetches.Load())
	}
}

func TestSetInUpstashBoundedConcurrencyAndTimeout(t *testing.T) {
	t.Run("bounds concurrent Upstash writes and drops excess", func(t *testing.T) {
		var inFlight atomic.Int32
		var maxSeen atomic.Int32
		var totalRequests atomic.Int32
		release := make(chan struct{})

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cur := inFlight.Add(1)
			totalRequests.Add(1)
			for {
				prev := maxSeen.Load()
				if cur <= prev || maxSeen.CompareAndSwap(prev, cur) {
					break
				}
			}
			<-release
			inFlight.Add(-1)
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		svc := NewDaerahService(nil)
		svc.upstashURL = server.URL
		svc.upstashToken = "test-token"
		svc.httpClient = server.Client()
		svc.upstashSem = make(chan struct{}, 2)

		for i := 0; i < 10; i++ {
			svc.setInUpstash("key", "value")
		}

		deadline := time.Now().Add(500 * time.Millisecond)
		for totalRequests.Load() < 2 && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}

		// Give any unexpected extra goroutines a moment to hit the server.
		time.Sleep(30 * time.Millisecond)
		close(release)

		// Wait for in-flight requests to finish and release semaphore slots.
		deadline = time.Now().Add(500 * time.Millisecond)
		for len(svc.upstashSem) > 0 && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}

		if got := maxSeen.Load(); got > 2 {
			t.Fatalf("expected max 2 concurrent writes, got %d", got)
		}
		if got := totalRequests.Load(); got != 2 {
			t.Fatalf("expected exactly 2 writes accepted while saturated, got %d", got)
		}
		if len(svc.upstashSem) != 0 {
			t.Fatalf("expected semaphore to drain, got %d", len(svc.upstashSem))
		}
	})

	t.Run("enforces explicit write timeout and releases semaphore", func(t *testing.T) {
		releaseServer := make(chan struct{})
		started := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-releaseServer
		}))
		defer server.Close()
		defer close(releaseServer)

		svc := NewDaerahService(nil)
		svc.upstashURL = server.URL
		svc.upstashToken = "test-token"
		svc.httpClient = &http.Client{} // rely on request context timeout, not client.Timeout
		svc.upstashSem = make(chan struct{}, 1)
		svc.upstashWriteTimeout = 30 * time.Millisecond

		svc.setInUpstash("timeout_key", "value")

		select {
		case <-started:
		case <-time.After(1 * time.Second):
			t.Fatal("timed out waiting for Upstash write to reach server")
		}

		// Even though the server is still blocked on releaseServer, upstashWriteTimeout (30ms)
		// must abort the HTTP call and release the semaphore slot promptly.
		deadline := time.Now().Add(300 * time.Millisecond)
		for len(svc.upstashSem) > 0 && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if len(svc.upstashSem) != 0 {
			t.Fatalf("expected semaphore slot to be released after timeout, got %d", len(svc.upstashSem))
		}
	})
}

func TestWithCacheL1BeforeL2AndSingleflight(t *testing.T) {
	t.Run("localCache hit skips Upstash L2 lookup", func(t *testing.T) {
		var upstashCalls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			upstashCalls.Add(1)
			if r.Method == http.MethodGet {
				_ = json.NewEncoder(w).Encode(map[string]string{"result": ""})
				return
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		svc := NewDaerahService(nil)
		svc.upstashURL = server.URL
		svc.upstashToken = "test-token"
		svc.httpClient = server.Client()

		const want = `{"data":["JAWA TIMUR"]}`
		var fetches atomic.Int32
		fetcher := func() (any, error) {
			fetches.Add(1)
			return json.RawMessage(want), nil
		}

		// First call: L1 miss -> L2 miss -> fetcher -> populates L1 (and async L2).
		res1, err := svc.withCache(context.Background(), "prov_jatim", fetcher)
		if err != nil {
			t.Fatalf("first call failed: %v", err)
		}
		if string(res1.(json.RawMessage)) != want {
			t.Fatalf("got %s, want %s", res1, want)
		}

		// Wait briefly for async L2 SET to complete, then record call count.
		time.Sleep(30 * time.Millisecond)
		callsAfterFirst := upstashCalls.Load()

		// Second call: must hit L1 without calling Upstash L2 or fetcher.
		res2, err := svc.withCache(context.Background(), "prov_jatim", fetcher)
		if err != nil {
			t.Fatalf("second call failed: %v", err)
		}
		if string(res2.(json.RawMessage)) != want {
			t.Fatalf("got %s, want %s", res2, want)
		}
		if fetches.Load() != 1 {
			t.Fatalf("expected 1 fetch, got %d", fetches.Load())
		}
		if upstashCalls.Load() != callsAfterFirst {
			t.Fatalf("expected L1 hit not to call Upstash (before=%d, after=%d)", callsAfterFirst, upstashCalls.Load())
		}
	})

	t.Run("concurrent misses on same key deduplicate fetcher via singleflight", func(t *testing.T) {
		svc := NewDaerahService(nil)
		svc.upstashURL = ""

		const workers = 12
		const want = `{"data":["SUMATERA BARAT"]}`
		var fetches atomic.Int32
		fetcherStarted := make(chan struct{})
		releaseFetcher := make(chan struct{})

		fetcher := func() (any, error) {
			if fetches.Add(1) == 1 {
				close(fetcherStarted)
			}
			<-releaseFetcher
			return json.RawMessage(want), nil
		}

		var wg sync.WaitGroup
		errs := make(chan error, workers)
		results := make(chan string, workers)

		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res, err := svc.withCache(context.Background(), "prov_sumbar", fetcher)
				if err != nil {
					errs <- err
					return
				}
				results <- string(res.(json.RawMessage))
			}()
		}

		<-fetcherStarted
		time.Sleep(25 * time.Millisecond)
		close(releaseFetcher)
		wg.Wait()
		close(errs)
		close(results)

		for err := range errs {
			t.Fatalf("unexpected error: %v", err)
		}
		for res := range results {
			if res != want {
				t.Fatalf("got %s, want %s", res, want)
			}
		}
		if got := fetches.Load(); got != 1 {
			t.Fatalf("expected fetcher to run once under singleflight, got %d", got)
		}
	})
}
