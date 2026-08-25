package di

import (
	"context"
	"os"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
	"github.com/ashrafAli23/nestgo/internal/bootstrap"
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
	return bootstrap.RegisterControllers(router, config, reg.Controllers)
}

// ─── Server Lifecycle ───────────────────────────────────────────────────────

// StartServer hooks the server into fx lifecycle (start on OnStart, stop on OnStop).
// It also listens for OS signals (SIGINT, SIGTERM) so that graceful shutdown
// runs automatically when the process is killed (e.g. Kubernetes SIGTERM).
func StartServer(lc fx.Lifecycle, server core.Server, config *core.Config, shutdowner fx.Shutdowner) {
	var stopSignals func()
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			if err := bootstrap.ValidateTLS(config); err != nil {
				return err
			}
			// A fatal listen error (port in use, bad cert) must stop the app
			// instead of leaving it idling with no listener.
			bootstrap.Listen(server, config, func(error) {
				_ = shutdowner.Shutdown(fx.ExitCode(1))
			})
			stopSignals = bootstrap.WatchSignals(func(os.Signal) {
				_ = shutdowner.Shutdown()
			})
			return nil
		},
		OnStop: func(ctx context.Context) error {
			if stopSignals != nil {
				stopSignals()
			}
			return bootstrap.Stop(ctx, server, config)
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
// fx runs OnStart hooks in append order and OnStop hooks in reverse, so the
// order in which these fx.Invoke calls append their hooks controls both
// directions at once. RegisterLifecycleHooks (di.Service hooks) is invoked
// BEFORE registerControllerLifecycle (controller hooks), so service hooks
// start first and stop last: on start, services initialize before
// controllers; on stop, controllers are destroyed before the services they
// may depend on. Both are invoked before StartServer, so all OnModuleInit
// hooks — service and controller — complete before the server starts
// listening, and on shutdown both sets of OnModuleDestroy hooks run only
// after the server has drained in-flight requests.
var CoreModule = fx.Module("nestgo",
	fx.Invoke(RegisterHealthEndpoints),
	fx.Invoke(registerControllers),
	fx.Invoke(RegisterLifecycleHooks),
	fx.Invoke(registerControllerLifecycle),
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
			return bootstrap.BuildRouter(server, cfg)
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
