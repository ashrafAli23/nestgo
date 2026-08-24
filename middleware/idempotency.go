package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"sync"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

// IdempotencyConfig holds idempotency middleware configuration.
type IdempotencyConfig struct {
	// Header is the header name clients must send with a unique key.
	// Default: "Idempotency-Key".
	Header string
	// TTL is how long cached responses are kept. Default: 24 hours.
	TTL time.Duration
	// Methods is the list of HTTP methods to enforce idempotency on.
	// Default: POST, PUT, PATCH.
	Methods []string
	// Required when true returns 400 if the idempotency header is missing
	// on applicable methods. Default: false (passes through without caching).
	Required bool
	// KeyScopeFunc optionally returns an extra scope string that is hashed
	// into the cache key alongside the method, path, and client-supplied
	// idempotency key. Use it to scope cached responses per authenticated
	// principal/tenant so one user's key can never replay another user's
	// response:
	//
	//	KeyScopeFunc: func(c core.Context) string {
	//	    userID, _ := c.Get("user_id").(string)
	//	    return userID
	//	}
	//
	// Default: nil (keys are scoped by method + path only). Strongly
	// recommended on multi-tenant APIs.
	KeyScopeFunc func(c core.Context) string
	// MaxEntries caps the number of entries the default in-memory store
	// retains, bounding memory against attacker-controlled or high-volume
	// keys (each entry holds a full response body). When full, expired
	// entries are evicted first, then the oldest-expiring entries.
	// Default: 10000. Ignored when a custom Store is provided.
	MaxEntries int
	// Store is the backing store for idempotency records.
	// Default: in-memory (suitable for single-instance deployments only —
	// each replica has its own cache, so a retry landing on a different
	// replica re-executes the handler). For multi-replica deployments,
	// implement IdempotencyStore with Redis (SET NX + TTL maps directly
	// onto SetProcessing/Set, and Redis provides native expiry/eviction).
	Store IdempotencyStore
	// Stop is an optional channel to stop the background cleanup goroutine.
	Stop <-chan struct{}
}

// IdempotencyStore is the interface for pluggable idempotency storage.
// Implement this with Redis for multi-instance deployments.
type IdempotencyStore interface {
	// Get retrieves a cached response. Returns nil if not found or expired.
	Get(key string) *IdempotencyEntry
	// Set stores a response. The store must respect TTL.
	Set(key string, entry *IdempotencyEntry, ttl time.Duration)
	// SetProcessing marks a key as in-flight (to handle concurrent duplicates).
	// Returns false if the key is already being processed.
	SetProcessing(key string, ttl time.Duration) bool
	// Remove deletes a key (called on handler failure so retries work).
	Remove(key string)
}

// IdempotencyEntry holds a cached response.
type IdempotencyEntry struct {
	Status int
	Body   []byte
	// ContentType is the original response's Content-Type, re-applied on
	// replay. Captured when the adapter implements core.ResponseHeaderReader.
	ContentType string
}

// DefaultIdempotencyConfig returns sensible defaults.
func DefaultIdempotencyConfig() IdempotencyConfig {
	return IdempotencyConfig{
		Header:     "Idempotency-Key",
		TTL:        24 * time.Hour,
		Methods:    []string{http.MethodPost, http.MethodPut, http.MethodPatch},
		MaxEntries: defaultIdempotencyMaxEntries,
	}
}

// defaultIdempotencyMaxEntries bounds the default in-memory store — each
// entry retains a full response body, so this cap is what keeps memory
// bounded against unique-key floods.
const defaultIdempotencyMaxEntries = 10_000

// ─── In-Memory Store ────────────────────────────────────────────────────────

type memIdempotencyEntry struct {
	entry     *IdempotencyEntry
	expiresAt time.Time
	pending   bool // true = handler is running, response not yet cached
}

const idempotencyShards = 32

// memIdempotencyShard is one shard of the in-memory store. Sharding (same
// scheme as the rate limiter) avoids funneling all mutating traffic — and
// the cleanup sweep — through a single global mutex.
type memIdempotencyShard struct {
	mu    sync.Mutex
	items map[string]*memIdempotencyEntry
}

type memIdempotencyStore struct {
	shards      [idempotencyShards]*memIdempotencyShard
	perShardCap int
}

// idempotencyShardIndex selects a shard using inline FNV-1a (zero allocations).
func idempotencyShardIndex(key string) uint32 {
	var h uint32 = 2166136261 // FNV offset basis
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619 // FNV prime
	}
	return h % idempotencyShards
}

func (s *memIdempotencyStore) shard(key string) *memIdempotencyShard {
	return s.shards[idempotencyShardIndex(key)]
}

func newMemIdempotencyStore(ttl time.Duration, maxEntries int, stop <-chan struct{}) *memIdempotencyStore {
	if maxEntries <= 0 {
		maxEntries = defaultIdempotencyMaxEntries
	}
	perShardCap := maxEntries / idempotencyShards
	if perShardCap < 1 {
		perShardCap = 1
	}
	s := &memIdempotencyStore{perShardCap: perShardCap}
	for i := range s.shards {
		s.shards[i] = &memIdempotencyShard{items: make(map[string]*memIdempotencyEntry)}
	}
	if stop == nil {
		stop = make(chan struct{})
	}
	// Sweep on a short fixed interval (bounded by ttl/2) so expired bodies
	// are reclaimed promptly even with the default 24h TTL.
	sweep := ttl / 2
	if sweep > time.Minute {
		sweep = time.Minute
	}
	if sweep <= 0 {
		sweep = time.Minute
	}
	go func() {
		ticker := time.NewTicker(sweep)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				now := time.Now()
				for _, shard := range s.shards {
					shard.mu.Lock()
					for k, v := range shard.items {
						if now.After(v.expiresAt) {
							delete(shard.items, k)
						}
					}
					shard.mu.Unlock()
				}
			case <-stop:
				return
			}
		}
	}()
	return s
}

// evictLocked makes room in a full shard: expired entries first, then the
// oldest-expiring entry. Must be called with shard.mu held.
func (sh *memIdempotencyShard) evictLocked(now time.Time) {
	var (
		oldestKey string
		oldest    time.Time
		evicted   bool
	)
	for k, v := range sh.items {
		if now.After(v.expiresAt) {
			delete(sh.items, k)
			evicted = true
		} else if oldestKey == "" || v.expiresAt.Before(oldest) {
			oldestKey = k
			oldest = v.expiresAt
		}
	}
	if !evicted && oldestKey != "" {
		delete(sh.items, oldestKey)
	}
}

func (s *memIdempotencyStore) Get(key string) *IdempotencyEntry {
	sh := s.shard(key)
	sh.mu.Lock()
	defer sh.mu.Unlock()
	e, ok := sh.items[key]
	if !ok || time.Now().After(e.expiresAt) || e.pending {
		return nil
	}
	return e.entry
}

func (s *memIdempotencyStore) Set(key string, entry *IdempotencyEntry, ttl time.Duration) {
	sh := s.shard(key)
	now := time.Now()
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if _, exists := sh.items[key]; !exists && len(sh.items) >= s.perShardCap {
		sh.evictLocked(now)
	}
	sh.items[key] = &memIdempotencyEntry{
		entry:     entry,
		expiresAt: now.Add(ttl),
		pending:   false,
	}
}

func (s *memIdempotencyStore) SetProcessing(key string, ttl time.Duration) bool {
	sh := s.shard(key)
	now := time.Now()
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if e, ok := sh.items[key]; ok && !now.After(e.expiresAt) {
		return false // already exists (processing or completed)
	}
	if _, exists := sh.items[key]; !exists && len(sh.items) >= s.perShardCap {
		sh.evictLocked(now)
	}
	sh.items[key] = &memIdempotencyEntry{
		expiresAt: now.Add(ttl),
		pending:   true,
	}
	return true
}

func (s *memIdempotencyStore) Remove(key string) {
	sh := s.shard(key)
	sh.mu.Lock()
	defer sh.mu.Unlock()
	delete(sh.items, key)
}

// ─── Middleware ──────────────────────────────────────────────────────────────

// idempotencyCacheKey builds the store key. The client-supplied header value
// is never used alone: it is hashed together with the request method, path,
// and the optional KeyScopeFunc scope so the same key sent to a different
// endpoint (or, with KeyScopeFunc, by a different user) can never collide
// and replay an unrelated cached response.
func idempotencyCacheKey(method, path, scope, clientKey string) string {
	h := sha256.New()
	h.Write([]byte(method))
	h.Write([]byte{0})
	h.Write([]byte(path))
	h.Write([]byte{0})
	h.Write([]byte(scope))
	h.Write([]byte{0})
	h.Write([]byte(clientKey))
	var sum [sha256.Size]byte
	return hex.EncodeToString(h.Sum(sum[:0]))
}

// Idempotency returns a middleware that caches responses by idempotency key.
// Clients send a unique key via the Idempotency-Key header. If the same key
// is seen again within the TTL, the cached response is returned immediately
// without running the handler again.
//
// This is critical for payment APIs, financial systems, and any mutation
// endpoint where retries must be safe.
//
// Cache keys are scoped by method + path + Idempotency-Key (hashed), so a
// key reused against a different endpoint never replays the wrong response.
// On multi-tenant APIs, additionally set KeyScopeFunc to include the
// authenticated principal, so one user's key cannot replay another user's
// cached response.
//
// Only successful (2xx) responses are cached; errors and non-2xx statuses
// release the key so client retries re-execute the handler.
//
// The default in-memory store is bounded (MaxEntries) and only suitable for
// single-instance deployments. For multi-replica deployments, plug in a
// Redis-backed IdempotencyStore.
//
// Usage:
//
//	// Global: default config (in-memory store, 24h TTL)
//	server.Use(middleware.Idempotency())
//
//	// Per-route with required key, scoped per user
//	r.POST("/payments", handler, middleware.Idempotency(middleware.IdempotencyConfig{
//	    Required: true,
//	    TTL:      1 * time.Hour,
//	    KeyScopeFunc: func(c core.Context) string {
//	        userID, _ := c.Get("user_id").(string)
//	        return userID
//	    },
//	}))
//
//	// Multi-replica: plug in a Redis store
//	server.Use(middleware.Idempotency(middleware.IdempotencyConfig{
//	    Store: myRedisIdempotencyStore,
//	}))
func Idempotency(config ...IdempotencyConfig) core.MiddlewareFunc {
	cfg := DefaultIdempotencyConfig()
	if len(config) > 0 {
		cfg = config[0]
	}
	if cfg.Header == "" {
		cfg.Header = "Idempotency-Key"
	}
	if cfg.TTL <= 0 {
		cfg.TTL = 24 * time.Hour
	}
	if len(cfg.Methods) == 0 {
		cfg.Methods = []string{http.MethodPost, http.MethodPut, http.MethodPatch}
	}
	if cfg.MaxEntries <= 0 {
		cfg.MaxEntries = defaultIdempotencyMaxEntries
	}
	if cfg.Store == nil {
		cfg.Store = newMemIdempotencyStore(cfg.TTL, cfg.MaxEntries, cfg.Stop)
	}

	// Pre-build method lookup set.
	methodSet := make(map[string]struct{}, len(cfg.Methods))
	for _, m := range cfg.Methods {
		methodSet[m] = struct{}{}
	}

	return func(next core.HandlerFunc) core.HandlerFunc {
		return func(c core.Context) error {
			// Only apply to configured methods.
			if _, ok := methodSet[c.Method()]; !ok {
				return next(c)
			}

			clientKey := c.GetHeader(cfg.Header)
			if clientKey == "" {
				if cfg.Required {
					return core.ErrBadRequest("missing " + cfg.Header + " header")
				}
				return next(c)
			}

			scope := ""
			if cfg.KeyScopeFunc != nil {
				scope = cfg.KeyScopeFunc(c)
			}
			key := idempotencyCacheKey(c.Method(), c.Path(), scope, clientKey)

			// Check for cached response.
			if entry := cfg.Store.Get(key); entry != nil {
				c.SetHeader("Idempotency-Replayed", "true")
				if entry.ContentType != "" {
					c.SetHeader("Content-Type", entry.ContentType)
				}
				return c.SendBytes(entry.Status, entry.Body)
			}

			// Mark as processing (handles concurrent duplicate requests).
			if !cfg.Store.SetProcessing(key, cfg.TTL) {
				// Another request with the same key is in-flight.
				return core.NewHTTPError(http.StatusConflict,
					"a request with this idempotency key is already being processed")
			}

			// If the handler panics, release the key before re-panicking:
			// otherwise the 'processing' marker would block every retry with
			// a 409 until the TTL expires — the opposite of what idempotency
			// is for.
			err := func() error {
				defer func() {
					if r := recover(); r != nil {
						cfg.Store.Remove(key)
						panic(r)
					}
				}()
				return next(c)
			}()
			if err != nil {
				// On failure, remove the key so retries work.
				cfg.Store.Remove(key)
				return err
			}

			// Only cache successful (2xx) responses — caching an error
			// response would replay the failure for the whole TTL.
			status := c.ResponseStatus()
			if status < 200 || status >= 300 {
				cfg.Store.Remove(key)
				return nil
			}

			// Capture Content-Type for faithful replay when the adapter
			// can read back response headers.
			contentType := ""
			if hr, ok := c.(core.ResponseHeaderReader); ok {
				contentType = hr.ResponseHeader("Content-Type")
			}

			cfg.Store.Set(key, &IdempotencyEntry{
				Status:      status,
				Body:        c.ResponseBody(),
				ContentType: contentType,
			}, cfg.TTL)

			return nil
		}
	}
}
