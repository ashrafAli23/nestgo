package bootstrap

import (
	core "github.com/ashrafAli23/nestgo/core"
	"github.com/ashrafAli23/nestgo/middleware"
)

// BuildRouter returns the router routes must be registered on, after applying
// the config's global behavior in NestJS order: GlobalPrefix group →
// GlobalMiddlewares (outermost) → RequestTimeout → ValidateFunc → global
// Guards, Pipes, Interceptors, and Filters.
func BuildRouter(server core.Server, cfg *core.Config) core.Router {
	var router core.Router = server
	if cfg.GlobalPrefix != "" {
		router = server.Group(cfg.GlobalPrefix)
	}
	// Global middleware first (outermost).
	if len(cfg.GlobalMiddlewares) > 0 {
		router.Use(cfg.GlobalMiddlewares...)
	}
	// Global request timeout. Long-lived routes (SSE, streaming) should
	// leave RequestTimeout at 0 and register middleware.Timeout with a
	// SkipFunc instead.
	if cfg.RequestTimeout > 0 {
		router.Use(middleware.Timeout(middleware.TimeoutConfig{
			Timeout: cfg.RequestTimeout,
		}))
	}
	if cfg.ValidateFunc != nil {
		core.SetValidateFunc(cfg.ValidateFunc)
	}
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
}

// RegisterHealth registers GET /health (when cfg.HealthCheck) and GET /ready
// (whenever cfg.ReadinessCheck is set — a configured readiness probe must
// never silently 404) on the server root, outside any GlobalPrefix.
func RegisterHealth(server core.Server, cfg *core.Config) {
	if cfg.HealthCheck {
		server.GET("/health", func(c core.Context) error {
			return c.JSON(200, map[string]string{"status": "ok"})
		})
	}
	if cfg.ReadinessCheck != nil {
		check := cfg.ReadinessCheck
		server.GET("/ready", func(c core.Context) error {
			if err := check(); err != nil {
				return c.JSON(503, map[string]string{
					"status": "unavailable",
					"reason": err.Error(),
				})
			}
			return c.JSON(200, map[string]string{"status": "ready"})
		})
	}
}
