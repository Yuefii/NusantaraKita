package cache

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestBoundedCacheSetGetAndLRUEviction(t *testing.T) {
	c := NewBoundedCache[string](2, time.Hour)

	c.Set("a", "1")
	c.Set("b", "2")
	if c.Len() != 2 {
		t.Fatalf("expected len 2, got %d", c.Len())
	}

	// Akses "a" agar menjadi paling baru digunakan (MRU), sehingga "b" menjadi LRU.
	if val, ok := c.Get("a"); !ok || val != "1" {
		t.Fatalf("expected key a=1, got %q (ok=%v)", val, ok)
	}

	// Menambah "c" harus menghapus "b" (LRU).
	c.Set("c", "3")
	if c.Len() != 2 {
		t.Fatalf("expected len 2 after eviction, got %d", c.Len())
	}
	if _, ok := c.Get("b"); ok {
		t.Fatal("expected key b to be evicted")
	}
	if val, ok := c.Get("a"); !ok || val != "1" {
		t.Fatalf("expected key a=1 to remain, got %q (ok=%v)", val, ok)
	}
	if val, ok := c.Get("c"); !ok || val != "3" {
		t.Fatalf("expected key c=3, got %q (ok=%v)", val, ok)
	}
}

func TestBoundedCacheOverwriteUpdatesValueAndOrder(t *testing.T) {
	c := NewBoundedCache[string](2, time.Hour)
	c.Set("a", "1")
	c.Set("b", "2")
	// Perbarui "a" agar pindah ke MRU, sehingga "b" yang akan dieviksi berikutnya.
	c.Set("a", "1-updated")
	c.Set("c", "3")

	if _, ok := c.Get("b"); ok {
		t.Fatal("expected key b to be evicted after updating a")
	}
	if val, ok := c.Get("a"); !ok || val != "1-updated" {
		t.Fatalf("expected updated value 1-updated, got %q (ok=%v)", val, ok)
	}
}

func TestBoundedCacheTTLExpiration(t *testing.T) {
	current := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := NewBoundedCache[string](2, 5*time.Minute)
	c.now = func() time.Time { return current }

	c.Set("a", "1")
	if val, ok := c.Get("a"); !ok || val != "1" {
		t.Fatalf("expected hit before expiry, got %q (ok=%v)", val, ok)
	}

	// Majukan waktu tepat melewati TTL -> Get harus miss dan menghapus entri.
	current = current.Add(5 * time.Minute)
	if _, ok := c.Get("a"); ok {
		t.Fatal("expected miss after TTL expiration")
	}
	if c.Len() != 0 {
		t.Fatalf("expected expired entry to be removed, got len %d", c.Len())
	}
}

func TestBoundedCachePurgesExpiredBeforeLRUEviction(t *testing.T) {
	current := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := NewBoundedCache[string](2, 10*time.Minute)
	c.now = func() time.Time { return current }

	c.Set("expired", "old")
	current = current.Add(6 * time.Minute)
	c.Set("fresh", "new")

	// Akses "expired" sebelum habis masa pakainya? Tidak — majukan 5 menit lagi agar "expired" lewat 10m
	// sedangkan "fresh" baru berumur 5m.
	current = current.Add(5 * time.Minute)

	// Saat menyisipkan key ke-3 pada kapasitas penuh, "expired" harus dibuang, "fresh" tetap bertahan.
	c.Set("third", "3")
	if val, ok := c.Get("fresh"); !ok || val != "new" {
		t.Fatalf("expected fresh entry to remain, got %q (ok=%v)", val, ok)
	}
	if val, ok := c.Get("third"); !ok || val != "3" {
		t.Fatalf("expected third entry, got %q (ok=%v)", val, ok)
	}
	if _, ok := c.Get("expired"); ok {
		t.Fatal("expected expired entry to be purged")
	}
}

func TestParseMaxEntries(t *testing.T) {
	const envKey = "TEST_BOUNDED_CACHE_MAX_ENTRIES"

	t.Setenv(envKey, "")
	if got := ParseMaxEntries(envKey, 5000); got != 5000 {
		t.Fatalf("empty env: got %d, want 5000", got)
	}

	for _, invalid := range []string{"0", "-10", "abc"} {
		t.Setenv(envKey, invalid)
		if got := ParseMaxEntries(envKey, 5000); got != 5000 {
			t.Fatalf("invalid %q: got %d, want 5000", invalid, got)
		}
	}

	t.Setenv(envKey, " 250 ")
	if got := ParseMaxEntries(envKey, 5000); got != 250 {
		t.Fatalf("valid env: got %d, want 250", got)
	}
}

func TestBoundedCacheConcurrentAccess(t *testing.T) {
	c := NewBoundedCache[int](32, time.Minute)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				key := fmt.Sprintf("k-%d-%d", id, i%50)
				c.Set(key, i)
				c.Get(key)
			}
		}(g)
	}
	wg.Wait()

	if c.Len() > 32 {
		t.Fatalf("cache exceeded maxEntries 32: len=%d", c.Len())
	}
}
