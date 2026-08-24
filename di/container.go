package di

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
	"github.com/ashrafAli23/nestgo/middleware"
	"go.uber.org/fx"
)

// ─── Controller Auto-Registration ───────────────────────────────────────────

// ControllerRegistration collects all controllers tagged with AsController().
type ControllerRegistration struct {
	fx.In
	Controllers []core.Controller `group:"controllers"`
}

// AsController annotates a controller constructor for auto-registration.
//
//	fx.Provide(di.AsController(user.NewController))
func AsController(f interface{}) interface{} {
	return fx.Annotate(
		f,
		fx.As(new(core.Controller)),
		fx.ResultTags(`group:"controllers"`),
	)
}

// RegisterControllers wires all collected controllers to the server router.
// It auto-detects PrefixedController and VersionedController interfaces.
func RegisterControllers(router core.Router, config *core.Config, reg ControllerRegistration) {
	if err := registerControllers(router, config, reg); err != nil {
		core.Log().Error("controller registration failed", core.F("error", err))
	}
}

// registerControllers is the error-returning implementation used by CoreModule
// so that invalid route configurations fail fx startup with a clear error.
func registerControllers(router core.Router, config *core.Config, reg ControllerRegistration) error {
	// For header/media-type versioning, routes of versioned controllers are
	// collected and mounted as a single dispatch route per method+path.
	// Registering each version directly with a guard is broken: gin panics on
	// the duplicate path at startup, and fiber stops at the first version's
	// guard (404) so later versions are unreachable.
	var collector *versionCollector
	if config.Versioning != nil &&
		(config.Versioning.Strategy == core.HeaderVersioning || config.Versioning.Strategy == core.MediaTypeVersioning) {
		collector = newVersionCollector(*config.Versioning)
	}

	for _, ctrl := range reg.Controllers {
		r := router

		// Apply version prefix/dispatch if controller implements VersionedController
		if vc, ok := ctrl.(core.VersionedController); ok && config.Versioning != nil {
			switch config.Versioning.Strategy {
			case core.URIVersioning:
				r = r.Group(fmt.Sprintf("/v%s", vc.Version()))
			case core.HeaderVersioning, core.MediaTypeVersioning:
				r = collector.forVersion(vc.Version())
			}
		}

		// Apply controller prefix if controller implements PrefixedController
		if pc, ok := ctrl.(core.PrefixedController); ok {
			r = r.Group(pc.Prefix())
		}

		ctrl.RegisterRoutes(r)
	}

	if collector != nil {
		if err := collector.mount(router); err != nil {
			return err
		}
	}

	core.Log().Info("controllers registered", core.F("count", len(reg.Controllers)))
	return nil
}

// ─── Server Lifecycle ───────────────────────────────────────────────────────

// StartServer hooks the server into fx lifecycle (start on OnStart, stop on OnStop).
// It also listens for OS signals (SIGINT, SIGTERM) so that graceful shutdown
// runs automatically when the process is killed (e.g. Kubernetes SIGTERM).
func StartServer(lc fx.Lifecycle, server core.Server, config *core.Config, shutdowner fx.Shutdowner) {
	// Closed in OnStop so the signal-listener goroutine exits (and its
	// signal.Notify registration is released) when the app is stopped
	// programmatically — app.Stop, fxtest lifecycles, start rollback.
	stopped := make(chan struct{})
	var stopOnce sync.Once

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			// Refuse half-configured TLS: silently falling back to plain
			// HTTP would ship cleartext while the operator believes TLS
			// is enabled.
			if (config.TLSCertFile != "") != (config.TLSKeyFile != "") {
				return fmt.Errorf(
					"nestgo: incomplete TLS configuration: both TLSCertFile and TLSKeyFile must be set (TLSCertFile=%q, TLSKeyFile=%q)",
					config.TLSCertFile, config.TLSKeyFile,
				)
			}

			// Start the HTTP(S) server in the background.
			go func() {
				var err error
				if config.TLSCertFile != "" && config.TLSKeyFile != "" {
					err = server.StartTLS(config.Addr, config.TLSCertFile, config.TLSKeyFile)
				} else {
					err = server.Start(config.Addr)
				}
				// http.ErrServerClosed (or nil, e.g. fiber) is the normal
				// result of a graceful Shutdown — not an error. Any other
				// error (port in use, bad cert, ...) means the app is not
				// serving, so shut fx down instead of idling as a zombie.
				if err != nil && !errors.Is(err, http.ErrServerClosed) {
					core.Log().Error("server error, shutting down", core.F("error", err))
					_ = shutdowner.Shutdown(fx.ExitCode(1))
				}
			}()

			// Listen for OS termination signals and trigger fx shutdown
			// so that OnStop hooks (including OnShutdown) run cleanly.
			go func() {
				sigCh := make(chan os.Signal, 1)
				signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
				defer signal.Stop(sigCh)
				select {
				case sig := <-sigCh:
					core.Log().Info("received signal, shutting down", core.F("signal", sig.String()))
					_ = shutdowner.Shutdown()
				case <-stopped:
					// App stopped programmatically — stop listening.
				}
			}()

			return nil
		},
		OnStop: func(ctx context.Context) error {
			stopOnce.Do(func() { close(stopped) })

			timeout := config.ShutdownTimeout
			if timeout <= 0 {
				timeout = 10 * time.Second
			}
			shutdownCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()

			// Drain in-flight requests FIRST, then run user shutdown hooks:
			// OnShutdown is documented for closing DB pools and flushing
			// queues, which must not happen while requests are still being
			// served.
			err := server.Shutdown(shutdownCtx)
			for _, hook := range config.OnShutdown {
				if hookErr := hook(shutdownCtx); hookErr != nil {
					core.Log().Error("OnShutdown hook error", core.F("error", hookErr))
				}
			}
			return err
		},
	})
}

// ─── Config Provider ────────────────────────────────────────────────────────

// ConfigModule provides a core.Config to the DI container.
func ConfigModule(config *core.Config) fx.Option {
	if config == nil {
		config = core.DefaultConfig()
	}
	return fx.Provide(func() *core.Config { return config })
}

// ─── Core Module ────────────────────────────────────────────────────────────

// CoreModule bundles controller registration + server lifecycle.
// Every app should include this.
//
// RegisterLifecycleHooks is invoked BEFORE StartServer on purpose: fx runs
// OnStart hooks in append order and OnStop hooks in reverse, so OnModuleInit
// completes before the server starts listening, and on shutdown the server
// drains in-flight requests before OnModuleDestroy closes dependencies.
var CoreModule = fx.Module("nestgo",
	fx.Invoke(RegisterHealthEndpoints),
	fx.Invoke(registerControllers),
	fx.Invoke(RegisterLifecycleHooks),
	fx.Invoke(StartServer),
)

// ─── App Builder ────────────────────────────────────────────────────────────

// NewApp creates an fx.App from a config, a ServerProvider, and any extra modules.
//
// The ServerProvider is what makes this adapter-agnostic. The user passes in a
// function that creates a core.Server from the adapter they installed:
//
//	// Gin user:
//	di.NewApp(config, ginadapter.New, user.Module)
//
//	// Fiber user:
//	di.NewApp(config, fiberadapter.New, user.Module)
//
// The DI package never imports either adapter.
type ServerProvider func(config *core.Config) core.Server

func NewApp(config *core.Config, provider ServerProvider, opts ...fx.Option) *fx.App {
	if config == nil {
		config = core.DefaultConfig()
	}

	baseOpts := []fx.Option{
		ConfigModule(config),
		fx.Provide(func(cfg *core.Config) core.Server {
			return provider(cfg)
		}),
		fx.Provide(func(server core.Server, cfg *core.Config) core.Router {
			var router core.Router = server
			if cfg.GlobalPrefix != "" {
				router = server.Group(cfg.GlobalPrefix)
			}
			// Apply global middleware first (outermost)
			if len(cfg.GlobalMiddlewares) > 0 {
				router.Use(cfg.GlobalMiddlewares...)
			}
			// Apply the global request timeout if configured. Long-lived
			// routes (SSE, streaming) should skip the global timeout and
			// register middleware.Timeout with a SkipFunc instead.
			if cfg.RequestTimeout > 0 {
				router.Use(middleware.Timeout(middleware.TimeoutConfig{
					Timeout: cfg.RequestTimeout,
				}))
			}
			// Register global ValidateFunc if set via config
			if cfg.ValidateFunc != nil {
				core.SetValidateFunc(cfg.ValidateFunc)
			}
			// Apply global guards, pipes, interceptors, and filters
			globalMws := core.ApplyRouteOptions(core.RouteOptions{
				Guards:       cfg.GlobalGuards,
				Pipes:        cfg.GlobalPipes,
				Interceptors: cfg.GlobalInterceptors,
				Filters:      cfg.GlobalFilters,
			})
			if len(globalMws) > 0 {
				router.Use(globalMws...)
			}
			return router
		}),
	}

	// User options (including middleware setup) must come before CoreModule
	// so that middleware is registered before RegisterControllers adds routes.
	// Fiber executes handlers in registration order, so middleware registered
	// after routes won't wrap those route handlers.
	allOpts := append(baseOpts, opts...)
	allOpts = append(allOpts, CoreModule)
	// Make sure fx's stop budget (default 15s) always exceeds the configured
	// drain window, so long ShutdownTimeouts are not silently truncated.
	if config.ShutdownTimeout > 0 {
		allOpts = append(allOpts, fx.StopTimeout(config.ShutdownTimeout+5*time.Second))
	}
	return fx.New(allOpts...)
}
