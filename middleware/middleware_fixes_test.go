package middleware

import (
	"fmt"
	"testing"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

// ─── BodyLimit: post-read enforcement ───────────────────────────────────────

func TestBodyLimitEnforcesActualBodyWithoutContentLength(t *testing.T) {
	mw := BodyLimit(BodyLimitConfig{MaxBytes: 10})
	handlerRan := false
	h := mw(func(c core.Context) error {
		handlerRan = true
		return c.String(200, "ok")
	})

	// Chunked-style request: no Content-Length header, oversized body.
	c := newMockContext("POST", "/data")
	c.body = make([]byte, 100)

	err := h(c)
	if err == nil {
		t.Fatal("expected 413 error for oversized chunked body, got nil")
	}
	httpErr, ok := err.(*core.HTTPError)
	if !ok || httpErr.Code != 413 {
		t.Fatalf("expected *core.HTTPError with code 413, got %#v", err)
	}
	if handlerRan {
		t.Fatal("handler must not run when the body exceeds the limit")
	}
}

func TestBodyLimitAllowsBodyWithinLimit(t *testing.T) {
	mw := BodyLimit(BodyLimitConfig{MaxBytes: 100})
	h := mw(func(c core.Context) error { return c.String(200, "ok") })

	c := newMockContext("POST", "/data")
	c.body = make([]byte, 50)

	if err := h(c); err != nil {
		t.Fatalf("expected request within limit to pass, got %v", err)
	}
	if c.ResponseStatus() != 200 {
		t.Fatalf("expected 200, got %d", c.ResponseStatus())
	}
}

func TestBodyLimitRejectsLyingContentLength(t *testing.T) {
	// Content-Length claims a small body but the actual body is oversized.
	mw := BodyLimit(BodyLimitConfig{MaxBytes: 10})
	h := mw(func(c core.Context) error { return c.String(200, "ok") })

	c := newMockContext("POST", "/data")
	c.headers["Content-Length"] = "5"
	c.body = make([]byte, 100)

	err := h(c)
	httpErr, ok := err.(*core.HTTPError)
	if !ok || httpErr.Code != 413 {
		t.Fatalf("expected 413 for lying Content-Length, got %#v", err)
	}
}

// ─── RateLimit: key bounding ────────────────────────────────────────────────

func TestRateLimitShardEvictLocked(t *testing.T) {
	now := time.Now()
	shard := &rateLimitShard{store: map[string]*rateLimitEntry{
		"expired1": {count: 1, expiresAt: now.Add(-time.Minute)},
		"expired2": {count: 1, expiresAt: now.Add(-time.Second)},
		"live":     {count: 1, expiresAt: now.Add(time.Minute)},
	}}
	shard.evictLocked(now)
	if _, ok := shard.store["expired1"]; ok {
		t.Error("expired1 should have been evicted")
	}
	if _, ok := shard.store["expired2"]; ok {
		t.Error("expired2 should have been evicted")
	}
	if _, ok := shard.store["live"]; !ok {
		t.Error("live entry must survive when expired entries exist")
	}

	// With no expired entries, the oldest-expiring entry is evicted.
	shard = &rateLimitShard{store: map[string]*rateLimitEntry{
		"soon":  {count: 1, expiresAt: now.Add(time.Second)},
		"later": {count: 1, expiresAt: now.Add(time.Hour)},
	}}
	shard.evictLocked(now)
	if _, ok := shard.store["soon"]; ok {
		t.Error("oldest-expiring entry should have been evicted")
	}
	if _, ok := shard.store["later"]; !ok {
		t.Error("newest entry must survive oldest-first eviction")
	}
}

func TestRateLimitMaxKeysBoundsStore(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)

	// MaxKeys=32 → 1 key per shard: a flood of unique keys must evict
	// old keys instead of growing without bound.
	mw := RateLimit(RateLimitConfig{
		Max:     1,
		Window:  time.Hour,
		MaxKeys: 32,
		Stop:    stop,
	})
	h := mw(func(c core.Context) error { return c.String(200, "ok") })

	// Exhaust key "victim": second request is rate limited.
	victim := newMockContext("GET", "/")
	victim.clientIP = "10.0.0.1"
	if err := h(victim); err != nil {
		t.Fatalf("first request should pass, got %v", err)
	}
	if err := h(victim); err == nil {
		t.Fatal("second request should be rate limited")
	}

	// Flood with unique keys — bounded store must evict "victim".
	for i := 0; i < 1000; i++ {
		c := newMockContext("GET", "/")
		c.clientIP = fmt.Sprintf("192.0.2.%d.%d", i/250, i%250)
		_ = h(c)
	}

	// The victim's counter was evicted by the bounded store, so it is
	// allowed again — proving old entries were dropped rather than the
	// map growing unboundedly.
	victim2 := newMockContext("GET", "/")
	victim2.clientIP = "10.0.0.1"
	if err := h(victim2); err != nil {
		t.Fatalf("evicted key should be allowed again (store bounded), got %v", err)
	}
}

// ─── Idempotency: key scoping ───────────────────────────────────────────────

func TestIdempotencyKeyScopedByPath(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)
	mw := Idempotency(IdempotencyConfig{TTL: time.Hour, Stop: stop})

	calls := 0
	h := mw(func(c core.Context) error {
		calls++
		return c.JSON(200, map[string]string{"path": c.Path()})
	})

	a := newMockContext("POST", "/payments")
	a.headers["Idempotency-Key"] = "abc123"
	if err := h(a); err != nil {
		t.Fatal(err)
	}

	// Same key, DIFFERENT path — must NOT replay /payments' response.
	b := newMockContext("POST", "/orders")
	b.headers["Idempotency-Key"] = "abc123"
	if err := h(b); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("same key on a different path must re-run the handler; calls=%d", calls)
	}
	if b.respHeaders["Idempotency-Replayed"] == "true" {
		t.Fatal("response for a different path must not be marked as replayed")
	}

	// Same key, same path — replayed without running the handler.
	a2 := newMockContext("POST", "/payments")
	a2.headers["Idempotency-Key"] = "abc123"
	if err := h(a2); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("same key+path within TTL must be replayed, not re-executed; calls=%d", calls)
	}
	if a2.respHeaders["Idempotency-Replayed"] != "true" {
		t.Fatal("replay must set Idempotency-Replayed header")
	}
	if string(a2.ResponseBody()) != string(a.ResponseBody()) {
		t.Fatal("replayed body must match the original response")
	}
	if a2.respHeaders["Content-Type"] != "application/json" {
		t.Fatalf("replay must restore Content-Type, got %q", a2.respHeaders["Content-Type"])
	}
}

func TestIdempotencyKeyScopedByUser(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)
	mw := Idempotency(IdempotencyConfig{
		TTL:  time.Hour,
		Stop: stop,
		KeyScopeFunc: func(c core.Context) string {
			user, _ := c.Get("user_id").(string)
			return user
		},
	})

	calls := 0
	h := mw(func(c core.Context) error {
		calls++
		user, _ := c.Get("user_id").(string)
		return c.JSON(200, map[string]string{"user": user})
	})

	u1 := newMockContext("POST", "/payments")
	u1.headers["Idempotency-Key"] = "shared-key"
	u1.Set("user_id", "alice")
	if err := h(u1); err != nil {
		t.Fatal(err)
	}

	// Different user, same method+path+key: must NOT receive alice's response.
	u2 := newMockContext("POST", "/payments")
	u2.headers["Idempotency-Key"] = "shared-key"
	u2.Set("user_id", "bob")
	if err := h(u2); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("different user must not hit the cache; calls=%d", calls)
	}
	if string(u2.ResponseBody()) == string(u1.ResponseBody()) && u2.respHeaders["Idempotency-Replayed"] == "true" {
		t.Fatal("bob must not be served alice's cached response")
	}
}

func TestIdempotencyPanicReleasesKey(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)
	mw := Idempotency(IdempotencyConfig{TTL: time.Hour, Stop: stop})

	calls := 0
	h := mw(func(c core.Context) error {
		calls++
		if calls == 1 {
			panic("boom")
		}
		return c.JSON(200, map[string]string{"ok": "true"})
	})

	c1 := newMockContext("POST", "/payments")
	c1.headers["Idempotency-Key"] = "k1"
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panic must propagate")
			}
		}()
		_ = h(c1)
	}()

	// Retry must NOT get a 409 'already being processed' — the panic
	// must have released the key.
	c2 := newMockContext("POST", "/payments")
	c2.headers["Idempotency-Key"] = "k1"
	if err := h(c2); err != nil {
		t.Fatalf("retry after panic must run the handler, got %v", err)
	}
	if calls != 2 {
		t.Fatalf("retry after panic must re-execute handler; calls=%d", calls)
	}
}

func TestIdempotencyDoesNotCacheNon2xx(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)
	mw := Idempotency(IdempotencyConfig{TTL: time.Hour, Stop: stop})

	calls := 0
	h := mw(func(c core.Context) error {
		calls++
		if calls == 1 {
			return c.JSON(503, map[string]string{"error": "temporarily unavailable"})
		}
		return c.JSON(200, map[string]string{"ok": "true"})
	})

	c1 := newMockContext("POST", "/payments")
	c1.headers["Idempotency-Key"] = "k2"
	if err := h(c1); err != nil {
		t.Fatal(err)
	}

	// A 503 must not be cached: the retry re-executes and succeeds.
	c2 := newMockContext("POST", "/payments")
	c2.headers["Idempotency-Key"] = "k2"
	if err := h(c2); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("non-2xx response must not be cached; calls=%d", calls)
	}
	if c2.ResponseStatus() != 200 {
		t.Fatalf("retry should have succeeded with 200, got %d", c2.ResponseStatus())
	}
}

func TestIdempotencyStoreBounded(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)
	store := newMemIdempotencyStore(time.Hour, 32, stop) // 1 entry per shard

	for i := 0; i < 1000; i++ {
		key := fmt.Sprintf("key-%d", i)
		store.Set(key, &IdempotencyEntry{Status: 200, Body: []byte("x")}, time.Hour)
	}

	total := 0
	for _, sh := range store.shards {
		sh.mu.Lock()
		total += len(sh.items)
		sh.mu.Unlock()
	}
	if total > 32 {
		t.Fatalf("store must be bounded to MaxEntries=32, holds %d entries", total)
	}
}
