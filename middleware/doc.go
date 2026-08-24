// Package middleware provides production-ready HTTP middleware for NestGo,
// the NestJS-style web framework for Go.
//
// Full documentation: https://ashrafali23.github.io/nestgo/middleware.html
//
// Every middleware follows the same pattern:
//   - Config struct with sensible defaults
//   - DefaultXxxConfig() returns the defaults
//   - Xxx(config ...XxxConfig) returns a [core.MiddlewareFunc]
//   - Pass zero args for defaults, or one config to customize
//
// # Available Middleware
//
//   - [Recovery] — panic recovery (register first)
//   - [Logger] — request logging (method, path, status, duration, IP)
//   - [CORS] — Cross-Origin Resource Sharing
//   - [Helmet] — OWASP security headers
//   - [RateLimit] — per-key rate limiting with sharded storage
//   - [RequestID] — unique request ID per request
//   - [Tracing] — W3C traceparent propagation (trace_id / span_id)
//   - [Timeout] — request execution deadline
//   - [CSRF] — Cross-Site Request Forgery protection
//   - [Compress] / [GzipJSON] — gzip response compression
//   - [ETag] — SHA-256 ETags + If-None-Match → 304 Not Modified
//   - [Idempotency] — replay-safe mutations keyed by Idempotency-Key
//   - [BodyLimit] — per-route request body size limit
//   - [Upload] — file upload validation (size, MIME sniffing, extension)
//
// # Usage
//
// Apply globally:
//
//	server.Use(middleware.Recovery())
//	server.Use(middleware.Helmet())
//	server.Use(middleware.CORS())
//	server.Use(middleware.RateLimit())
//
// Apply per-group:
//
//	api := r.Group("/api", middleware.RateLimit(middleware.RateLimitConfig{
//	    Max:    200,
//	    Window: time.Minute,
//	}))
//
// Apply per-route:
//
//	r.POST("/upload", handler, middleware.Timeout(middleware.TimeoutConfig{
//	    Timeout: 60 * time.Second,
//	}))
//
// All middleware depends only on [github.com/ashrafAli23/nestgo/core] — no
// adapter-specific imports.
package middleware
