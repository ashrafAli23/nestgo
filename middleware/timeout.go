package middleware

import (
	"context"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

// TimeoutConfig holds request timeout configuration.
type TimeoutConfig struct {
	// Timeout is the maximum duration for a handler to complete.
	// Default: 30 seconds.
	Timeout time.Duration
	// Message is the error message when timeout is exceeded. Default: "request timeout".
	Message string
	// StatusCode is the HTTP status when timeout is exceeded. Default: 504.
	StatusCode int
	// SkipFunc optionally skips timeout for certain requests (e.g. WebSocket, SSE).
	// Return true to skip.
	SkipFunc func(c core.Context) bool
}

// DefaultTimeoutConfig returns sensible timeout defaults.
func DefaultTimeoutConfig() TimeoutConfig {
	return TimeoutConfig{
		Timeout:    30 * time.Second,
		Message:    "request timeout",
		StatusCode: 504,
	}
}

// Timeout returns a middleware that propagates a request deadline.
//
// It sets a deadline on the request context so that all downstream,
// context-aware I/O (database queries, HTTP clients, gRPC calls) is
// cancelled when the timeout elapses; if the deadline fired and nothing
// was written yet, a 504 error is returned.
//
// IMPORTANT — this is deadline PROPAGATION, not forced cancellation:
// a handler that ignores its context (a CPU-bound loop, a blocking call
// into non-context-aware code, waiting on a mutex/channel) cannot be
// interrupted by this middleware. Such a handler runs to completion and
// holds its goroutine for the full duration; configure the server's
// WriteTimeout as the hard backstop. Only handlers whose blocking work
// honors c.RequestCtx() are actually bounded by this middleware.
//
// If the handler completes and a response has already been written, the
// middleware never rewrites it to a 504 — the original response stands.
//
// Usage:
//
//	// Global: 30 second timeout for all routes
//	server.Use(middleware.Timeout())
//
//	// Custom: 5 second timeout
//	server.Use(middleware.Timeout(middleware.TimeoutConfig{
//	    Timeout: 5 * time.Second,
//	}))
//
//	// Per-route: 60 second timeout for uploads
//	r.POST("/upload", handler, middleware.Timeout(middleware.TimeoutConfig{
//	    Timeout: 60 * time.Second,
//	}))
//
//	// Skip WebSocket and SSE routes
//	server.Use(middleware.Timeout(middleware.TimeoutConfig{
//	    SkipFunc: func(c core.Context) bool {
//	        return c.IsWebSocket() || c.GetHeader("Accept") == "text/event-stream"
//	    },
//	}))
func Timeout(config ...TimeoutConfig) core.MiddlewareFunc {
	cfg := DefaultTimeoutConfig()
	if len(config) > 0 {
		cfg = config[0]
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.Message == "" {
		cfg.Message = "request timeout"
	}
	if cfg.StatusCode == 0 {
		cfg.StatusCode = 504
	}

	// Pre-create the error to avoid allocation per timeout.
	timeoutErr := core.NewHTTPError(cfg.StatusCode, cfg.Message)

	return func(next core.HandlerFunc) core.HandlerFunc {
		return func(c core.Context) error {
			if cfg.SkipFunc != nil && cfg.SkipFunc(c) {
				return next(c)
			}

			// Set a deadline on the request context. All downstream I/O
			// (DB queries, HTTP clients, gRPC calls) that respect
			// context.Context will cancel automatically when the
			// deadline fires — no goroutine or Clone needed.
			ctx, cancel := context.WithTimeout(c.RequestCtx(), cfg.Timeout)
			defer cancel()
			c.SetRequestCtx(ctx)

			err := next(c)

			// Substitute the 504 only when the deadline fired AND no
			// response has been written yet. Never write a 504 on top of
			// an already-committed response (that would be a superfluous
			// WriteHeader plus a corrupted body), and never mask the
			// handler's real error/response for a request that merely
			// finished slightly late.
			if ctx.Err() == context.DeadlineExceeded && c.ResponseStatus() == 0 {
				return timeoutErr
			}
			return err
		}
	}
}
