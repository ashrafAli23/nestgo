package di

import (
	core "github.com/ashrafAli23/nestgo/core"
	"github.com/ashrafAli23/nestgo/internal/bootstrap"
	"go.uber.org/fx"
)

// RegisterHealthEndpoints registers /health and /ready based on config.
// Invoked automatically by CoreModule.
func RegisterHealthEndpoints(server core.Server, config *core.Config) {
	bootstrap.RegisterHealth(server, config)
}

// HealthModule registers health endpoints. Included in CoreModule.
var HealthModule = fx.Invoke(RegisterHealthEndpoints)
