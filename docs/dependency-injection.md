---
title: Dependency Injection
description: Dependency injection in Go with NestGo's uber fx powered DI container — modules, constructor injection, controllers, and lifecycle hooks in Golang.
nav_order: 10
---

# Dependency Injection in Go with NestGo

NestGo ships a dependency injection (DI) container for Go built on the [uber fx framework](https://github.com/uber-go/fx). You declare constructors, group them into modules, and the Go DI container wires the object graph, registers your controllers, and manages the application lifecycle for you.

If you have used NestJS, the mental model maps directly: `@Module()` becomes `fx.Module`, `@Injectable()` becomes a plain constructor passed to `fx.Provide`, and `@Controller()` becomes a constructor wrapped in `di.AsController`.

## How does the NestGo DI container work?

The `di` package uses [go.uber.org/fx](https://github.com/uber-go/fx) under the hood but exposes a small API:

| Function | Purpose |
|----------|---------|
| `di.NewApp` | Builds the `*fx.App` from a config, a server adapter, and your modules |
| `di.AsController` | Tags a constructor so its result is auto-registered as a controller |
| `di.AsInitHook` | Tags a constructor whose result runs `OnModuleInit` at startup |
| `di.AsDestroyHook` | Tags a constructor whose result runs `OnModuleDestroy` at shutdown |
| `di.ConfigModule` | Provides a `*core.Config` to the container |
| `di.CoreModule` | Bundles controller registration, health endpoints, and server lifecycle |

Everything else is standard fx: `fx.Provide` registers constructors, `fx.Module` groups them, `fx.Invoke` forces execution at startup.

## Bootstrapping with NewApp

`di.NewApp` creates the application from three ingredients — a config, a `ServerProvider`, and any number of `fx.Option` modules:

```go
func NewApp(config *core.Config, provider ServerProvider, opts ...fx.Option) *fx.App
```

A minimal `main.go`:

```go
func main() {
    config := core.DefaultConfig()
    config.Addr = ":3000"
    config.GlobalPrefix = "/api"

    app := di.NewApp(config, ginadapter.New,
        users.Module,
        products.Module,
    )
    app.Run()
}
```

`app.Run()` starts the fx lifecycle: constructors run, controllers are registered, the HTTP server starts, and the process blocks until a shutdown signal arrives (see the [Production Guide](production-guide.html) for the full shutdown flow).

### What NewApp does

1. Provides `*core.Config` to the container (via `ConfigModule`; `nil` falls back to `core.DefaultConfig()`)
2. Creates the `core.Server` using your adapter's `ServerProvider`
3. Creates a `core.Router` — applying `GlobalPrefix`, `GlobalMiddlewares`, `ValidateFunc`, and the global guards, pipes, interceptors, and filters from the config
4. Appends your modules, then `CoreModule`, which registers health endpoints, controllers, lifecycle hooks, and the server itself

### ServerProvider: adapter-agnostic by design

`ServerProvider` is what keeps the DI package free of any HTTP engine dependency:

```go
type ServerProvider func(config *core.Config) core.Server
```

You pass the adapter's `New` function, and the `di` package never imports Gin or Fiber. Swapping engines is a one-line change:

```go
di.NewApp(config, ginadapter.New, ...)   // Gin
di.NewApp(config, fiberadapter.New, ...) // Fiber
```

## Modules: fx.Module and fx.Provide in Go

A module is an `fx.Option` that groups related providers — the Go equivalent of a NestJS `@Module()`:

```go
package users

var Module = fx.Module("users",
    fx.Provide(di.AsController(NewUserController)),
    fx.Provide(NewUserService),
    fx.Provide(NewUserRepository),
)
```

Each constructor listed in `fx.Provide` is lazy: it runs only when something in the graph needs its result, and each result is a singleton shared across the app.

## Registering controllers with AsController

`di.AsController` annotates a controller constructor so the container collects it into a group and auto-registers its routes:

```go
fx.Provide(di.AsController(user.NewController))
```

At startup, `CoreModule` gathers every tagged controller and calls its `RegisterRoutes(router)` method. It also auto-detects two optional interfaces:

- `core.PrefixedController` — a `Prefix() string` method prefixes all of the controller's routes (e.g. `/users`)
- `core.VersionedController` — a `Version() string` method applies the configured API versioning strategy (URI prefix like `/v1`, or a version guard for header/media-type strategies)

## Constructor injection: service and repository example

Constructor injection in Go is just function parameters. Declare what you need; the container resolves it by type:

```go
// Repository — depends on the database pool.
type UserRepository struct {
    db *pgxpool.Pool
}

func NewUserRepository(db *pgxpool.Pool) *UserRepository {
    return &UserRepository{db: db}
}

// Service — depends on the repository.
type UserService struct {
    repo *UserRepository
}

func NewUserService(repo *UserRepository) *UserService {
    return &UserService{repo: repo}
}

// Controller — depends on the service.
type UserController struct {
    svc *UserService
}

func NewUserController(svc *UserService) *UserController {
    return &UserController{svc: svc}
}

func (c *UserController) Prefix() string { return "/users" }

func (c *UserController) RegisterRoutes(r core.Router) {
    r.GET("/:id", core.Handle2(core.RCtx(), core.PInt64("id"), c.svc.GetByID))
}

var Module = fx.Module("users",
    fx.Provide(di.AsController(NewUserController)),
    fx.Provide(NewUserService),
    fx.Provide(NewUserRepository),
)
```

No registration order matters inside a module — fx builds the graph from the constructor signatures. Injectable types available out of the box include `*core.Config`, `core.Server`, and `core.Router`.

## Lifecycle hooks: OnModuleInit and OnModuleDestroy

Services that need startup or teardown logic implement the `core` lifecycle interfaces:

```go
type OnModuleInit interface {
    OnModuleInit(ctx context.Context) error
}

type OnModuleDestroy interface {
    OnModuleDestroy(ctx context.Context) error
}
```

Tag the constructors with `di.AsInitHook` / `di.AsDestroyHook` so the container collects and runs them:

```go
type DBService struct{ pool *pgxpool.Pool }

func (s *DBService) OnModuleInit(ctx context.Context) error {
    // Connect to the database, warm caches, etc.
    return nil
}

func (s *DBService) OnModuleDestroy(ctx context.Context) error {
    s.pool.Close()
    return nil
}

// Register:
fx.Provide(di.AsInitHook(NewDBService))
fx.Provide(di.AsDestroyHook(NewDBService))
```

Behavior at runtime:

- **Startup** — all `OnModuleInit` hooks run in order, and they all complete **before the server starts listening**. If any returns an error, startup fails.
- **Shutdown** — the server drains in-flight requests first, then `config.OnShutdown` hooks run, and only then do the `OnModuleDestroy` hooks run — so a hook can safely close a DB pool without cutting off requests still being served. Errors are logged but do not stop the remaining hooks.

For process-level cleanup that is not tied to a service (flushing queues, closing pools created in `main`), you can also use `config.OnShutdown` — covered in the [Production Guide](production-guide.html).

## What is inside CoreModule?

`di.CoreModule` is appended automatically by `NewApp`. It bundles four `fx.Invoke` calls:

```go
var CoreModule = fx.Module("nestgo",
    fx.Invoke(RegisterHealthEndpoints), // GET /health and /ready (if enabled in config)
    fx.Invoke(registerControllers),     // wires all AsController-tagged controllers
    fx.Invoke(RegisterLifecycleHooks),  // runs OnModuleInit / OnModuleDestroy hooks
    fx.Invoke(StartServer),             // fx lifecycle: start/stop + SIGINT/SIGTERM handling
)
```

The order of the last two invokes is deliberate: fx runs `OnStart` hooks in append order and `OnStop` hooks in reverse, so `OnModuleInit` completes before the server listens, and on shutdown the server drains in-flight requests before `OnModuleDestroy` closes dependencies. Two failure modes are also fail-fast: an invalid route configuration makes controller registration fail startup with a clear error, and a server that cannot start (port already in use, bad certificate) logs the error and shuts the app down with exit code 1 instead of idling without a listener.

You never add `CoreModule` yourself when using `NewApp` — it is always the last option.

## ConfigModule

`di.ConfigModule(config)` provides a `*core.Config` to the container, so any constructor can inject it:

```go
func NewUserService(cfg *core.Config, repo *UserRepository) *UserService {
    // cfg.Debug, cfg.AppName, ...
    return &UserService{repo: repo}
}
```

If the config passed in is `nil`, `core.DefaultConfig()` is used. `NewApp` calls `ConfigModule` for you; you only need it directly when assembling an `fx.App` by hand.

## Module ordering: why your modules come before CoreModule

`NewApp` appends options in this order: base providers, **your modules**, then `CoreModule`. This ordering matters for middleware.

Route handlers are added by controller registration inside `CoreModule`. Both adapters compose each route's middleware chain at registration time, so middleware registered *after* a route will not wrap that route's handler. Because your modules run first, any middleware you register there (for example via `fx.Invoke(func(server core.Server) { server.Use(...) })`) is in place before the routes exist, and correctly wraps every route:

```go
app := di.NewApp(config, fiberadapter.New,
    // Runs BEFORE RegisterControllers — middleware wraps all routes:
    fx.Invoke(func(server core.Server) {
        server.Use(middleware.Recovery())
        server.Use(middleware.Logger())
    }),
    users.Module,
)
```

The same guarantee applies to `config.GlobalMiddlewares`, which `NewApp` applies while building the router — before any controller routes are registered.

## Next steps

- [Production Guide](production-guide.html) — graceful shutdown, health probes, TLS, and the full config reference
- [Guards](guards.html) — auth and RBAC checks that run before handlers
- [Middleware](middleware.html) — the built-in middleware stack and how to order it

Source: [github.com/ashrafAli23/nestgo](https://github.com/ashrafAli23/nestgo)
