package di

import (
	"context"

	core "github.com/ashrafAli23/nestgo/core"
	"github.com/ashrafAli23/nestgo/internal/bootstrap"
	"go.uber.org/fx"
)

// LifecycleRegistration collects all lifecycle-aware services.
type LifecycleRegistration struct {
	fx.In
	InitHooks    []core.OnModuleInit    `group:"lifecycle_init"`
	DestroyHooks []core.OnModuleDestroy `group:"lifecycle_destroy"`
}

// AsInitHook tags a constructor so its result is collected for OnModuleInit.
func AsInitHook(f interface{}) interface{} {
	return fx.Annotate(
		f,
		fx.As(new(core.OnModuleInit)),
		fx.ResultTags(`group:"lifecycle_init"`),
	)
}

// AsDestroyHook tags a constructor so its result is collected for OnModuleDestroy.
func AsDestroyHook(f interface{}) interface{} {
	return fx.Annotate(
		f,
		fx.As(new(core.OnModuleDestroy)),
		fx.ResultTags(`group:"lifecycle_destroy"`),
	)
}

// RegisterLifecycleHooks wires all collected hooks into fx lifecycle.
func RegisterLifecycleHooks(lc fx.Lifecycle, reg LifecycleRegistration) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			return bootstrap.RunInit(ctx, reg.InitHooks)
		},
		OnStop: func(ctx context.Context) error {
			bootstrap.RunDestroy(ctx, reg.DestroyHooks)
			return nil
		},
	})
}

// registerControllerLifecycle hooks controllers that implement OnModuleInit
// and/or OnModuleDestroy, so the DI path matches the app package.
func registerControllerLifecycle(lc fx.Lifecycle, reg ControllerRegistration) {
	values := make([]any, len(reg.Controllers))
	for i, c := range reg.Controllers {
		values[i] = c
	}
	inits, destroys := bootstrap.LifecycleOf(values...)
	if len(inits) == 0 && len(destroys) == 0 {
		return
	}
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			return bootstrap.RunInit(ctx, inits)
		},
		OnStop: func(ctx context.Context) error {
			bootstrap.RunDestroy(ctx, destroys)
			return nil
		},
	})
}
