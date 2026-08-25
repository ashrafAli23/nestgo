// Package app runs a NestGo application without dependency injection.
//
// It is the plain-Go alternative to the di package: controllers and
// lifecycle-aware services are constructed by you and handed to Register;
// everything else — routing, global guards/interceptors/filters, health
// probes, versioning, graceful shutdown — behaves exactly as with di.NewApp,
// because both packages delegate to the same internal bootstrap code.
//
//	a := app.New(cfg, ginadapter.New)
//	a.Use(middleware.Recovery(), middleware.Logger())
//	// register in dependency order: db → services → controllers (destroy runs in reverse)
//	a.Register(db, svc, users.NewController(svc))
//	if err := a.Run(); err != nil {
//	    log.Fatal(err)
//	}
//
// Importing this package never links go.uber.org/fx into your binary.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
	"github.com/ashrafAli23/nestgo/internal/bootstrap"
)

// ServerProvider creates the adapter server from the config. Adapter
// constructors (ginadapter.New, fiberadapter.New) satisfy it directly.
type ServerProvider func(cfg *core.Config) core.Server

// ErrAlreadyStarted is returned by Start when the app was already started.
var ErrAlreadyStarted = errors.New("app: already started")

// component is a registered value's lifecycle view.
type component struct {
	init        core.OnModuleInit
	destroy     core.OnModuleDestroy
	initialized bool // set under mu once init succeeded
}

// App is a NestGo application assembled without dependency injection.
// An App is configured from a single goroutine (Use and Register before Start)
// and is single-use: after Start returns an error, discard it and build a new one.
// Stop may run concurrently with Start; Start then completes without listening.
type App struct {
	cfg      *core.Config
	provider ServerProvider

	uses       []core.MiddlewareFunc
	ctrls      []core.Controller
	components []component
	regErrs    []error

	mu         sync.Mutex
	server     core.Server
	started    bool
	stopped    bool
	stopSignal func()
	stopOnce   sync.Once

	finished   chan struct{} // closed once the app stops listening (signal, Stop, or fatal error)
	finishOnce sync.Once
	result     error // fatal listen error, if any; read after finished is closed
}

// New creates an App. A nil cfg means core.DefaultConfig().
func New(cfg *core.Config, provider ServerProvider) *App {
	if cfg == nil {
		cfg = core.DefaultConfig()
	}
	return &App{cfg: cfg, provider: provider, finished: make(chan struct{})}
}

// Use registers middleware on the server root before any route is
// registered, so it wraps every route (outermost) — the same position as
// server.Use in an fx.Invoke on the di path.
func (a *App) Use(mw ...core.MiddlewareFunc) *App {
	a.uses = append(a.uses, mw...)
	return a
}

// Register accepts any values and classifies each by the interfaces it
// implements:
//
//   - core.Controller      → its routes are registered (registration order)
//   - core.OnModuleInit    → called before the server listens (registration order)
//   - core.OnModuleDestroy → called after the server drains (REVERSE registration order)
//
// A value may match several. A value matching none is an error reported by
// Start/Run — never silently ignored. Stop destroys only components whose
// OnModuleInit succeeded, or that have no OnModuleInit.
func (a *App) Register(values ...any) *App {
	for _, v := range values {
		matched := false
		if c, ok := v.(core.Controller); ok {
			a.ctrls = append(a.ctrls, c)
			matched = true
		}
		inits, destroys := bootstrap.LifecycleOf(v)
		if len(inits) > 0 || len(destroys) > 0 {
			matched = true
			c := component{}
			if len(inits) > 0 {
				c.init = inits[0]
			}
			if len(destroys) > 0 {
				c.destroy = destroys[0]
			}
			a.components = append(a.components, c)
		}
		if !matched {
			a.regErrs = append(a.regErrs, fmt.Errorf(
				"app: Register: value of type %T implements none of core.Controller, core.OnModuleInit, core.OnModuleDestroy", v))
		}
	}
	return a
}

// Server returns the adapter server (created on first use) for raw access,
// e.g. Underlying() or native routes.
func (a *App) Server() core.Server {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.server == nil && a.provider != nil {
		a.server = a.provider(a.cfg)
	}
	return a.server
}

// Start validates the configuration, registers health probes before the
// router globals (so /health and /ready are never wrapped by global
// guards/timeouts/interceptors — matching di), wires routes, runs
// OnModuleInit hooks, and starts listening in the background. It returns the
// first error; on error the server is not listening. A second call returns
// ErrAlreadyStarted.
func (a *App) Start(ctx context.Context) error {
	a.mu.Lock()
	if a.started {
		a.mu.Unlock()
		return ErrAlreadyStarted
	}
	a.started = true
	a.mu.Unlock()

	if a.provider == nil {
		return errors.New("app: nil ServerProvider")
	}
	if len(a.regErrs) > 0 {
		return errors.Join(a.regErrs...)
	}
	if err := bootstrap.ValidateTLS(a.cfg); err != nil {
		return err
	}

	server := a.Server()
	if len(a.uses) > 0 {
		server.Use(a.uses...)
	}
	bootstrap.RegisterHealth(server, a.cfg)
	router := bootstrap.BuildRouter(server, a.cfg)
	if err := bootstrap.RegisterControllers(router, a.cfg, a.ctrls); err != nil {
		return err
	}

	for i := range a.components {
		c := &a.components[i]
		if c.init == nil {
			continue
		}
		if err := c.init.OnModuleInit(ctx); err != nil {
			core.Log().Error("OnModuleInit failed", core.F("error", err))
			return err
		}
		a.mu.Lock()
		c.initialized = true
		a.mu.Unlock()
	}

	stop := bootstrap.WatchSignals(func(os.Signal) { a.finish(nil) })
	a.mu.Lock()
	if a.stopped {
		// Stop ran concurrently with Start: release the signal registration
		// and never listen.
		a.mu.Unlock()
		stop()
		return nil
	}
	a.stopSignal = stop
	// Listen only spawns a goroutine, so calling it while still holding a.mu
	// is safe and closes the window where a concurrent Stop that has already
	// snapshotted a.stopped could otherwise race between the store above and
	// listening starting.
	bootstrap.Listen(server, a.cfg, func(err error) { a.finish(err) })
	a.mu.Unlock()
	return nil
}

func (a *App) finish(err error) {
	a.finishOnce.Do(func() {
		a.result = err
		close(a.finished)
	})
}

// Wait blocks until the app stops listening. It returns nil after a signal
// or Stop, or the fatal listen error (port in use, bad certificate).
func (a *App) Wait() error {
	<-a.finished
	return a.result
}

// Stop drains in-flight requests, runs Config.OnShutdown hooks, then
// OnModuleDestroy hooks in reverse registration order. It is a no-op before
// Start and on repeated calls.
//
// If Stop returns before Start finished initializing, components initialized
// afterwards are only destroyed by a later Stop (Run calls Stop again for
// you).
func (a *App) Stop(ctx context.Context) error {
	a.mu.Lock()
	started := a.started
	server := a.server
	stopSignal := a.stopSignal
	if started {
		a.stopped = true
	}
	a.mu.Unlock()
	if !started {
		return nil
	}
	if server == nil {
		// Stop raced ahead of server creation: Start will observe `stopped`
		// and finish without listening; release Wait/Run now.
		a.finish(nil)
		return nil
	}
	var err error
	a.stopOnce.Do(func() {
		a.finish(nil)
		if stopSignal != nil {
			stopSignal()
		}
		err = bootstrap.Stop(ctx, server, a.cfg)
		var destroys []core.OnModuleDestroy
		a.mu.Lock()
		for i := len(a.components) - 1; i >= 0; i-- {
			c := a.components[i]
			if c.destroy != nil && (c.init == nil || c.initialized) {
				destroys = append(destroys, c.destroy)
			}
		}
		a.mu.Unlock()
		bootstrap.RunDestroy(ctx, destroys)
	})
	return err
}

// Run starts the app, blocks until SIGINT/SIGTERM or a fatal server error,
// then stops it gracefully. It returns the Start error, else the fatal
// listen error, else the Stop error. It never calls os.Exit.
//
// Stop has no wall-clock bound beyond its context — a destroy hook that
// ignores ctx blocks Run.
func (a *App) Run() error {
	if err := a.Start(context.Background()); err != nil {
		return err
	}
	fatal := a.Wait()
	ctx, cancel := context.WithTimeout(context.Background(), bootstrap.ShutdownTimeout(a.cfg)+5*time.Second)
	defer cancel()
	stopErr := a.Stop(ctx)
	if fatal != nil {
		return fatal
	}
	return stopErr
}
