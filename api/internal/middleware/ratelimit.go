package middleware

import (
	"container/list"
	"encoding/json"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultRateLimitEnabled       = true
	DefaultRateLimitRPS           = 20.0
	DefaultRateLimitBurst         = 40
	DefaultRateLimitTrustProxy    = false
	DefaultRateLimitMaxTrackedIPs = 10000
	DefaultRateLimitIdleTTL       = 10 * time.Minute
)

// RateLimitConfig menyimpan konfigurasi token bucket rate limiter per IP.
type RateLimitConfig struct {
	Enabled       bool
	RPS           float64
	Burst         int
	TrustProxy    bool
	MaxTrackedIPs int
	IdleTTL       time.Duration
}

// DefaultRateLimitConfig mengembalikan konfigurasi default rate limiter.
func DefaultRateLimitConfig() RateLimitConfig {
	return RateLimitConfig{
		Enabled:       DefaultRateLimitEnabled,
		RPS:           DefaultRateLimitRPS,
		Burst:         DefaultRateLimitBurst,
		TrustProxy:    DefaultRateLimitTrustProxy,
		MaxTrackedIPs: DefaultRateLimitMaxTrackedIPs,
		IdleTTL:       DefaultRateLimitIdleTTL,
	}
}

// LoadRateLimitConfigFromEnv membaca konfigurasi rate limiter dari environment variable
// dengan fallback aman ke nilai default bila kosong atau tidak valid.
func LoadRateLimitConfigFromEnv() RateLimitConfig {
	cfg := DefaultRateLimitConfig()
	cfg.Enabled = parseBoolEnv("RATE_LIMIT_ENABLED", cfg.Enabled)
	cfg.RPS = parsePositiveFloatEnv("RATE_LIMIT_RPS", cfg.RPS)
	cfg.Burst = parsePositiveIntEnv("RATE_LIMIT_BURST", cfg.Burst)
	cfg.TrustProxy = parseBoolEnv("RATE_LIMIT_TRUST_PROXY", cfg.TrustProxy)
	return cfg
}

func parseBoolEnv(key string, defaultVal bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return defaultVal
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return defaultVal
	}
	return v
}

func parsePositiveFloatEnv(key string, defaultVal float64) float64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return defaultVal
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return defaultVal
	}
	return v
}

func parsePositiveIntEnv(key string, defaultVal int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return defaultVal
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return defaultVal
	}
	return v
}

type clientState struct {
	ip         string
	tokens     float64
	lastRefill time.Time
	lastSeen   time.Time
}

type rateLimitErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type rateLimitErrorResponse struct {
	Error rateLimitErrorBody `json:"error"`
}

// RateLimiter menyediakan middleware token bucket per IP dengan state IP berbatas.
type RateLimiter struct {
	cfg     RateLimitConfig
	mu      sync.Mutex
	clients map[string]*list.Element
	order   *list.List // front = paling baru aktif, back = paling lama idle
	now     func() time.Time
}

// NewRateLimiter membuat RateLimiter baru dan menormalkan parameter yang tidak valid ke default.
func NewRateLimiter(cfg RateLimitConfig) *RateLimiter {
	if math.IsNaN(cfg.RPS) || math.IsInf(cfg.RPS, 0) || cfg.RPS <= 0 {
		cfg.RPS = DefaultRateLimitRPS
	}
	if cfg.Burst <= 0 {
		cfg.Burst = DefaultRateLimitBurst
	}
	if cfg.MaxTrackedIPs <= 0 {
		cfg.MaxTrackedIPs = DefaultRateLimitMaxTrackedIPs
	}
	if cfg.IdleTTL <= 0 {
		cfg.IdleTTL = DefaultRateLimitIdleTTL
	}

	return &RateLimiter{
		cfg:     cfg,
		clients: make(map[string]*list.Element),
		order:   list.New(),
		now:     time.Now,
	}
}

// Middleware membatasi jumlah request per IP kecuali untuk /health dan method OPTIONS.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !rl.cfg.Enabled || r.Method == http.MethodOptions || r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}

		ip := extractClientIP(r, rl.cfg.TrustProxy)
		allowed, retryAfter := rl.allow(ip, rl.now())
		if !allowed {
			slog.Warn("Rate limit exceeded", "ip", ip, "method", r.Method, "path", r.URL.Path, "retry_after", retryAfter)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			w.WriteHeader(http.StatusTooManyRequests)
			if err := json.NewEncoder(w).Encode(rateLimitErrorResponse{
				Error: rateLimitErrorBody{
					Code:    "RATE_LIMIT_EXCEEDED",
					Message: "Terlalu banyak permintaan, silakan coba lagi nanti",
				},
			}); err != nil {
				slog.Error("failed to encode rate limit response", "error", err)
			}
			return
		}

		next.ServeHTTP(w, r)
	})
}

// trackedIPCount mengembalikan jumlah IP yang sedang terlacak (untuk keperluan observabilitas/testing).
func (rl *RateLimiter) trackedIPCount() int {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	return rl.order.Len()
}

func (rl *RateLimiter) allow(ip string, now time.Time) (bool, int) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	var state *clientState
	if elem, ok := rl.clients[ip]; ok {
		state = elem.Value.(*clientState)
		if now.Sub(state.lastSeen) >= rl.cfg.IdleTTL {
			state.tokens = float64(rl.cfg.Burst)
			state.lastRefill = now
		} else {
			elapsed := now.Sub(state.lastRefill).Seconds()
			if elapsed > 0 {
				state.tokens = math.Min(float64(rl.cfg.Burst), state.tokens+elapsed*rl.cfg.RPS)
				state.lastRefill = now
			}
		}
		state.lastSeen = now
		rl.order.MoveToFront(elem)
	} else {
		rl.evictIdleLocked(now)
		for rl.order.Len() >= rl.cfg.MaxTrackedIPs {
			back := rl.order.Back()
			if back == nil {
				break
			}
			rl.removeElementLocked(back)
		}

		state = &clientState{
			ip:         ip,
			tokens:     float64(rl.cfg.Burst),
			lastRefill: now,
			lastSeen:   now,
		}
		elem := rl.order.PushFront(state)
		rl.clients[ip] = elem
	}

	if state.tokens >= 1.0 {
		state.tokens -= 1.0
		return true, 0
	}

	needed := 1.0 - state.tokens
	retryAfter := int(math.Ceil(needed / rl.cfg.RPS))
	if retryAfter < 1 {
		retryAfter = 1
	}
	return false, retryAfter
}

func (rl *RateLimiter) evictIdleLocked(now time.Time) {
	for elem := rl.order.Back(); elem != nil; {
		state := elem.Value.(*clientState)
		if now.Sub(state.lastSeen) < rl.cfg.IdleTTL {
			break
		}
		prev := elem.Prev()
		rl.removeElementLocked(elem)
		elem = prev
	}
}

func (rl *RateLimiter) removeElementLocked(elem *list.Element) {
	state := elem.Value.(*clientState)
	delete(rl.clients, state.ip)
	rl.order.Remove(elem)
}

func extractClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if ip := normalizeIP(r.Header.Get("CF-Connecting-IP")); ip != "" {
			return ip
		}
		if ip := normalizeIP(r.Header.Get("X-Real-IP")); ip != "" {
			return ip
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first, _, _ := strings.Cut(xff, ",")
			if ip := normalizeIP(first); ip != "" {
				return ip
			}
		}
	}

	raw := strings.TrimSpace(r.RemoteAddr)
	if raw == "" {
		return "unknown"
	}
	if host, _, err := net.SplitHostPort(raw); err == nil && host != "" {
		if ip := net.ParseIP(host); ip != nil {
			return ip.String()
		}
		return host
	}
	if ip := net.ParseIP(raw); ip != nil {
		return ip.String()
	}
	return raw
}

func normalizeIP(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if ip := net.ParseIP(s); ip != nil {
		return ip.String()
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		if ip := net.ParseIP(host); ip != nil {
			return ip.String()
		}
	}
	return ""
}
