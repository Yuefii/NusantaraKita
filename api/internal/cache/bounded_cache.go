package cache

import (
	"container/list"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const DefaultMaxEntries = 5000

type entry[V any] struct {
	key       string
	value     V
	expiresAt time.Time
}

// BoundedCache adalah cache in-memory thread-safe dengan kapasitas maksimum (LRU) dan TTL.
type BoundedCache[V any] struct {
	mu         sync.Mutex
	maxEntries int
	ttl        time.Duration
	items      map[string]*list.Element
	order      *list.List // front = paling baru digunakan, back = paling lama
	now        func() time.Time
}

// NewBoundedCache membuat BoundedCache baru. Jika maxEntries <= 0, fallback ke DefaultMaxEntries.
// Jika ttl <= 0, entri tidak kedaluwarsa berdasarkan waktu dan hanya dieviksi oleh batas kapasitas.
func NewBoundedCache[V any](maxEntries int, ttl time.Duration) *BoundedCache[V] {
	if maxEntries <= 0 {
		maxEntries = DefaultMaxEntries
	}
	return &BoundedCache[V]{
		maxEntries: maxEntries,
		ttl:        ttl,
		items:      make(map[string]*list.Element),
		order:      list.New(),
		now:        time.Now,
	}
}

// ParseMaxEntries membaca kapasitas maksimum cache dari environment variable,
// atau mengembalikan defaultVal bila kosong/tidak valid/<= 0.
func ParseMaxEntries(envKey string, defaultVal int) int {
	raw := strings.TrimSpace(os.Getenv(envKey))
	if raw == "" {
		return defaultVal
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return defaultVal
	}
	return v
}

// Get mengambil nilai berdasarkan key. Entri yang kedaluwarsa dihapus secara lazy dan dianggap miss.
func (c *BoundedCache[V]) Get(key string) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, ok := c.items[key]
	if !ok {
		var zero V
		return zero, false
	}

	item := elem.Value.(*entry[V])
	if !item.expiresAt.IsZero() && !c.now().Before(item.expiresAt) {
		c.removeElementLocked(elem)
		var zero V
		return zero, false
	}

	c.order.MoveToFront(elem)
	return item.value, true
}

// Set menyimpan nilai untuk key dengan memperbarui posisi LRU dan TTL.
// Saat kapasitas penuh, entri kedaluwarsa dibersihkan terlebih dahulu sebelum eviksi LRU.
func (c *BoundedCache[V]) Set(key string, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	var expiresAt time.Time
	if c.ttl > 0 {
		expiresAt = now.Add(c.ttl)
	}

	if elem, ok := c.items[key]; ok {
		item := elem.Value.(*entry[V])
		item.value = value
		item.expiresAt = expiresAt
		c.order.MoveToFront(elem)
		return
	}

	if c.order.Len() >= c.maxEntries {
		c.evictExpiredLocked(now)
	}
	for c.order.Len() >= c.maxEntries {
		back := c.order.Back()
		if back == nil {
			break
		}
		c.removeElementLocked(back)
	}

	item := &entry[V]{
		key:       key,
		value:     value,
		expiresAt: expiresAt,
	}
	elem := c.order.PushFront(item)
	c.items[key] = elem
}

// Len mengembalikan jumlah entri yang saat ini tersimpan di cache.
func (c *BoundedCache[V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}

func (c *BoundedCache[V]) evictExpiredLocked(now time.Time) {
	if c.ttl <= 0 {
		return
	}
	for elem := c.order.Back(); elem != nil; {
		prev := elem.Prev()
		item := elem.Value.(*entry[V])
		if !item.expiresAt.IsZero() && !now.Before(item.expiresAt) {
			c.removeElementLocked(elem)
		}
		elem = prev
	}
}

func (c *BoundedCache[V]) removeElementLocked(elem *list.Element) {
	item := elem.Value.(*entry[V])
	delete(c.items, item.key)
	c.order.Remove(elem)
}
