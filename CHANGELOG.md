# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.5.0] - 2026-08-25

### Added

- `app` package — run a NestGo application without dependency injection: `app.New(cfg, adapter.New).Use(...).Register(controllers, services...).Run()`; full feature parity with `di.NewApp` (routing globals, health probes, versioning, lifecycle hooks, graceful shutdown); guaranteed fx-free (enforced by test)
- `di.Module`, `di.Controller`, `di.Service`, `di.Supply`, `di.Invoke`, `di.Option` — fx becomes an implementation detail; `di.Service` provides one instance and auto-registers `OnModuleInit`/`OnModuleDestroy`
- Controllers implementing `OnModuleInit`/`OnModuleDestroy` now get their hooks on the DI path too
- Dependabot, issue/PR templates, `SECURITY.md`, `CODE_OF_CONDUCT.md`
- `conformance` package — a reusable behavioral test suite any adapter runs from its own tests via `conformance.Run(t, factory)`: 22 named checks, each a subtest against a real server on a free port, covering routing, request/response semantics, the middleware chain contract, error mapping and panic safety, clone/use-after-release safety, streaming and SSE, body limits, and graceful shutdown; `Options.Skip` records genuine platform gaps by check name. Imports only `core` + stdlib; nothing in `core/`, `di/`, or `middleware/` changed
- `.github/workflows/ci.yml` — build, vet, race tests, and `govulncheck` on every push to `main` and pull request

### Changed

- `di` now delegates to the shared `internal/bootstrap` package (no behavior change; exported API unchanged)
- Conformance suite silences framework logs during runs
- di: controllers registered with both `AsController` and `AsInitHook`/`AsDestroyHook` now run their hooks on the controller instance too — drop the extra annotations (they would run twice)
- di: service lifecycle hooks (`di.Service`, `AsInitHook`/`AsDestroyHook`) now run before controller hooks on start and after them on stop

### Fixed

- `go.sum`: added the two missing module-graph sums (`testify/go.mod`, `go.yaml.in/yaml/v3/go.mod`) so a plain `go build` outside the workspace no longer fails with "missing go.sum entry"

---

## [1.4.0] - 2026-08-24

### Security

- Bumped the `go` directive from `1.25.0` to `1.25.14`, pulling in Go standard-library security fixes (including `crypto/x509`, `encoding/asn1`, `encoding/pem`, `net/url`, and `os` advisories GO-2025-4007…GO-2026-5972). `govulncheck ./...` now reports zero reachable vulnerabilities.

### Changed

- Upgraded dependencies to latest stable: `go.uber.org/zap` v1.28.0, `go.uber.org/multierr` v1.11.0, `golang.org/x/sys` v0.47.0 (`go.uber.org/fx` v1.24.0 was already latest).
- Internal: simplified `IsWebSocketRequest` header check (no behavior change).

### Added

- `Config.ReadHeaderTimeout`, `Config.IdleTimeout`, `Config.MaxHeaderBytes` — server hardening fields (defaults 10s / 60s / 1 MB), mapped by the adapters onto the underlying HTTP server
- `core.MediaTypeAcceptsVersion(accept, version)` — exact-token media-type version matching helper
- `core.ResponseResetter`, `core.ResponseHeaderReader`, `core.SameSiteCookieSetter` — optional adapter capability interfaces used by the ETag, Idempotency, and CSRF middleware when the adapter implements them
- `RateLimitConfig.MaxKeys` (default 100,000) — bounds rate-limiter memory under unique-key floods
- `RecoveryConfig.ExposeError` (default false) — opt-in inclusion of panic messages in 500 responses for development
- `IdempotencyConfig.KeyScopeFunc` — scope idempotency keys by principal/tenant; `IdempotencyConfig.MaxEntries` (default 10,000) bounds the in-memory store; `IdempotencyEntry.ContentType` preserves the replayed Content-Type
- `CSRFConfig.SameSite` (default "Lax") — SameSite attribute for the CSRF cookie

### Fixed

- di: server startup errors (port in use, bad certificate) now shut the app down with exit code 1 instead of leaving a zombie process with no listener; graceful shutdown no longer logs a spurious server error
- di: lifecycle order corrected — `OnModuleInit` completes before the server listens; on shutdown the server drains in-flight requests before `OnShutdown` hooks and `OnModuleDestroy` run
- di: header/media-type versioning now mounts one dispatch route per method+path that routes to the matching version (previously duplicate registration made Gin panic at startup and left Fiber 404ing every version after the first); misconfigurations (duplicate route within a version, `ANY` mixed with specific methods, `Static`/`StaticFile` on versioned controllers, collision with a non-versioned route) fail startup with clear errors
- di: half-configured TLS (only one of `TLSCertFile`/`TLSKeyFile`) fails startup instead of silently serving plaintext HTTP
- middleware: `Recovery()` no longer exposes panic messages to clients by default — generic 500, details logged server-side only (see `ExposeError`)
- middleware: `BodyLimit()` enforces the limit on the actual body, closing the chunked-encoding / lying-Content-Length bypass
- middleware: `Idempotency()` — cache keys are hashed with method+path (plus optional `KeyScopeFunc`) so a reused key cannot replay another endpoint's response; non-2xx responses are no longer cached; a handler panic releases the in-flight marker; replays preserve Content-Type; the in-memory store is bounded and sharded
- middleware: `CSRF()` cookie is now set with a SameSite attribute (default Lax)
- middleware: rate limiter keeps the adapter-derived `ClientIP()` key (never raw `X-Forwarded-For`), bounds memory via `MaxKeys`, and no longer stalls in-flight requests behind a full-shard cleanup scan
- core: error handlers and `HTTPErrorFilter` unwrap wrapped errors with `errors.As`; non-`HTTPError` errors return a generic "Internal Server Error" and log the real error server-side
- core: media-type versioning matches versions as exact tokens — `v1` no longer matches `v10`, `v12`, or `v1.2`
- core: SSE streams terminate when the request context is canceled (client disconnect, shutdown) and hand each event to the adapter as one write for real-time delivery; `SSEEvent.Format` sanitizes newlines (multi-line data becomes multiple `data:` lines; no field injection)
- core: `QueryDTO[T]()` binds from query parameters via the `query` tag instead of calling the body binder
- core: `Handle1`–`Handle4` return 204 No Content for typed-nil results instead of `200` with a `null` body
- core: `HTTPErrorFilter` with a nil `Formatter` falls back to `DefaultErrorHandler` instead of panicking
- core: data race between `SetLogger` and `Log` fixed (atomic pointer)
- middleware: `Timeout()` substitutes a 504 only when nothing has been committed; it never rewrites an already-written response (docs now state the deadline-propagation contract)
- middleware: `ETag()` no longer sets headers/status after the response is committed — 304 via `ResponseResetter` where the adapter supports it, ETag-header-only otherwise
- di: `ShutdownTimeout` values above 15s are no longer silently truncated by fx's default stop budget
- di: `/ready` is registered whenever `ReadinessCheck` is set, independently of `HealthCheck`
- di: signal-listener goroutine no longer leaks when the app is stopped programmatically
- di: `Config.RequestTimeout` is now actually applied — `NewApp` registers the global `Timeout` middleware when the field is set (previously declared but never wired)
- middleware: `GzipJSON()` pools gzip writers per compression level instead of allocating one per response

---

## [1.3.0] - 2026-04-09

### Added

#### Core (`core/`)

- `ResponseBody() []byte` on `Context` — read the written response body after handler execution; enables interceptors to log, transform, or cache response content
- `Get(key) interface{}` — simplified single-return context storage lookup (was `(interface{}, bool)`); returns `nil` when key is absent
- `ANY(path, handler, mw...)` on `Router` — registers a handler for all HTTP methods; implemented via Gin's `Any()` and Fiber's `All()`
- `StartTLS(addr, certFile, keyFile)` on `Server` — start HTTPS server; DI container auto-selects TLS vs plain based on `Config.TLSCertFile`/`TLSKeyFile`
- `FieldError` — structured per-field error (`field`, `message`, `tag`, `value`)
- `NewValidationError(errors ...FieldError)` — construct 422 with structured field errors
- `ProblemDetail` — RFC 7807 `application/problem+json` response type
- `ProblemDetailErrorHandler` — drop-in `ErrorHandler` that outputs RFC 7807 format
- `RouteOptions.Pipes` — global and per-route pipes now slot between Guards and Interceptors, matching NestJS execution order

#### Config (`core/Config`)

- `TLSCertFile` / `TLSKeyFile` — enable HTTPS; both must be set to activate TLS
- `ShutdownTimeout` — drain in-flight requests before forceful stop (default: 10s)
- `HealthCheck bool` — auto-registers `GET /health` returning `{"status":"ok"}`
- `ReadinessCheck func() error` — auto-registers `GET /ready`; 503 on error, 200 on nil
- `GlobalMiddlewares []MiddlewareFunc` — applied first (outermost) on all routes
- `GlobalPipes []MiddlewareFunc` — applied between Guards and Interceptors on all routes
- `ValidateFunc func(v interface{}) error` — equivalent to NestJS `useGlobalPipes(ValidationPipe)`; called by `Body[T]()` and `QueryDTO[T]()` automatically

#### DI (`di/`)

- **Graceful OS signal handling** — `StartServer` now spawns a goroutine that listens for `SIGINT`/`SIGTERM` and triggers `fx.Shutdown`, ensuring `OnShutdown` hooks and in-flight request draining run on Kubernetes/container termination
- `RegisterHealthEndpoints` — wired into `CoreModule`; auto-registers health/readiness routes when enabled in config

#### Middleware (`middleware/`)

- `Tracing()` — W3C `traceparent` header propagation; extracts/generates `trace_id` and `span_id`, stores in context, sets `X-Trace-ID` response header. Works standalone or alongside the OTel SDK
- `ETag()` — generates SHA-256 ETags from response bodies; handles `If-None-Match` → 304 Not Modified. Configurable weak/strong. Zero allocations for non-matching requests
- `Idempotency()` — caches responses by `Idempotency-Key` header; replays cached response on retry. Pluggable `IdempotencyStore` interface for Redis in multi-replica deployments. Detects concurrent duplicates with 409 Conflict
- `BodyLimit()` — per-route request body size limit; overrides global `Config.BodyLimit`. Checks `Content-Length` header fast-path before body read
- `Upload()` — validates file uploads: max size, allowed MIME types (via content sniffing, not spoofable header), allowed extensions. Stores `*UploadedFile` in context. Includes `SaveFile()` helper

### Changed

#### Core (`core/`)

- `DefaultErrorHandler` now includes an `errors` field in the response body when `HTTPError.Errors` is non-empty — no breaking change to existing responses
- `RouteOptions` gains `Pipes []MiddlewareFunc` field; `ApplyRouteOptions` slots them between Guards and Interceptors

#### Config (`core/Config`)

- `GlobalMiddlewares` added before `GlobalGuards` in DI router setup, establishing the correct outermost position in the execution chain

#### Middleware (`middleware/`)

- `CORS()` — new `ExposeHeaders []string` field; sets `Access-Control-Expose-Headers` when non-empty (e.g. `X-Total-Count` for pagination)
- `Logger()` — auto-includes `request_id` and `trace_id` fields from context when present (correlates logs with `RequestID()` and `Tracing()` middleware)
- `Recovery()` — default `LogFunc` now uses `core.Log()` instead of `fmt.Printf`

#### DI / Adapters

- All `fmt.Printf` / `fmt.Println` calls in framework internals replaced with `core.Log()` — the pluggable logger is now used throughout, including server start/stop messages and lifecycle hook notifications
- **Fiber adapter:** `Debug` config flag now controls `EnablePrintRoutes` and `DisableStartupMessage` in `fiber.Config`

---

## [1.2.0] - 2026-04-06

### Added

#### Core (`core/`)

- `ResponseStatus() int` on `Context` interface — read the HTTP response status code after handler execution, enabling logging middleware and metrics interceptors to observe response outcomes
- `ParamInt64(c, key)` — extract path parameters as `int64` for database primary keys
- `PInt64(key)` extractor — use with Handle functions: `core.Handle1(core.PInt64("id"), ctrl.GetByID)`
- `RCtx()` extractor — extract `context.Context` from request for passing to DB queries, gRPC clients, and HTTP calls with automatic cancellation propagation
- `SetValidateFunc(fn)` — register a global validation function that `Body[T]()` and `QueryDTO[T]()` call automatically after binding, bridging `nestgo-validator` or any validation library without implementing `Validatable` on every DTO

#### Middleware (`middleware/`)

- `Logger()` — request logging middleware with method, path, status code, duration, and client IP. Supports `SkipFunc` for excluding routes (e.g. health checks) and `LogFunc` for custom structured output (slog, zap, zerolog)

### Changed

#### Middleware (`middleware/`)

- **Breaking fix:** `Timeout()` middleware rewritten to use `context.WithTimeout` instead of goroutine + `Clone()`. The previous implementation ran the handler on a cloned context whose response methods were no-ops (Fiber adapter), silently discarding responses. The new implementation sets a deadline on the request context — all downstream I/O (database queries, HTTP clients, gRPC calls) cancel automatically when the deadline fires. No goroutine races, no clone issues, works identically on both Gin and Fiber adapters.

### Fixed

- Timeout middleware no longer silently drops handler responses on the Fiber adapter

---

## [1.1.0] - 2026-04-05

### Added

#### Core (`core/`)

- `Server`, `Router`, `Context` interfaces — adapter-agnostic HTTP abstraction
- `HandlerFunc` and `MiddlewareFunc` types
- `Controller`, `PrefixedController`, `VersionedController` interfaces
- `Config` with global prefix, guards, interceptors, filters, versioning, shutdown hooks
- `Guard` interface + `GuardFunc` + `UseGuards()` — request authorization
- `Interceptor` interface + `InterceptorFunc` + `UseInterceptors()` — before/after handler logic
- `Pipe[T]` interface + `PipeFunc[T]` + `WithPipes()` — value transformation/validation
- `ExceptionFilter` interface + `UseFilters()` + `HTTPErrorFilter` — custom error handling
- `Extractor[T]` with `B`, `P`, `PInt`, `Q`, `QInt`, `QDto`, `H`, `Ctx` extractors
- `Handle1` through `Handle4` + `HandleC1` through `HandleC3` — type-safe handler builders
- `Body[T]`, `QueryDTO[T]`, `Param`, `ParamInt`, `Query`, `QueryInt`, `Header` — binding helpers
- `Validatable` interface — auto-validation on extraction
- `Required`, `MinLength`, `MaxLength`, `InRange` validation helpers
- `RouteOptions` + `ApplyRouteOptions()` — correct NestJS execution order
- `WithMeta()` / `Meta()` — route metadata
- `VersioningConfig` with URI, Header, MediaType strategies + `VersionGuard`
- `SSEEvent`, `SSEStream`, `NewSSEStream()`, `SSE()` — Server-Sent Events
- `IsWebSocketRequest()` — WebSocket detection helper
- `HTTPError` + constructors (`ErrBadRequest`, `ErrUnauthorized`, `ErrForbidden`, `ErrNotFound`, `ErrConflict`, `ErrUnprocessable`, `ErrInternalServer`)
- `DefaultErrorHandler` — JSON error responses
- `Logger` interface + `Field` + `F()` + `SetLogger()` + `Log()` + `LoggerFunc`
- `OnModuleInit` / `OnModuleDestroy` lifecycle interfaces
- `Context.Clone()` — goroutine-safe context copy

#### DI (`di/`)

- `NewApp()` — application builder (config + adapter + modules)
- `ServerProvider` type — adapter-agnostic server creation
- `AsController()` — auto-register controllers via DI
- `AsInitHook()` / `AsDestroyHook()` — lifecycle hook registration
- `CoreModule` — bundles controller registration + server lifecycle
- `ConfigModule()` — provides config to DI container
- Global prefix, guards, interceptors, filters applied via DI router provider
- Graceful shutdown with `OnShutdown` hooks

#### Middleware (`middleware/`)

- `Recovery()` — panic recovery with pooled stack trace buffers
- `CORS()` — Cross-Origin Resource Sharing with O(1) origin lookup
- `Helmet()` — OWASP security headers
- `RateLimit()` — per-key rate limiting with 32-shard map
- `RequestID()` — unique request ID with pooled generators
- `Timeout()` — request deadline with stoppable timers
- `CSRF()` — CSRF protection with double-submit cookie pattern
- `Compress()` / `GzipJSON()` — gzip response compression
