// Package bootstrap is the single implementation of "Config + Server +
// controllers → running application". Both public front-ends — the fx-based
// di package and the plain-Go app package — delegate to it, so behavior is
// identical whichever one an application uses.
//
// This package MUST NOT import go.uber.org/fx: the app package's promise is
// that fx is never linked into a binary that does not import di.
package bootstrap

import (
	"context"

	core "github.com/ashrafAli23/nestgo/core"
)

// LifecycleOf splits values by the lifecycle interfaces they implement,
// preserving order. A value implementing both appears in both slices;
// values implementing neither are ignored.
func LifecycleOf(values ...any) (inits []core.OnModuleInit, destroys []core.OnModuleDestroy) {
	for _, v := range values {
		if h, ok := v.(core.OnModuleInit); ok {
			inits = append(inits, h)
		}
		if h, ok := v.(core.OnModuleDestroy); ok {
			destroys = append(destroys, h)
		}
	}
	return inits, destroys
}

// RunInit runs hooks in order. The first error aborts the sequence and is
// returned; later hooks do not run.
func RunInit(ctx context.Context, hooks []core.OnModuleInit) error {
	for _, h := range hooks {
		if err := h.OnModuleInit(ctx); err != nil {
			core.Log().Error("OnModuleInit failed", core.F("error", err))
			return err
		}
	}
	if len(hooks) > 0 {
		core.Log().Info("lifecycle hooks executed", core.F("OnModuleInit", len(hooks)))
	}
	return nil
}

// RunDestroy runs every hook in order. Errors are logged and never abort
// the sequence: shutdown must always finish.
func RunDestroy(ctx context.Context, hooks []core.OnModuleDestroy) {
	for _, h := range hooks {
		if err := h.OnModuleDestroy(ctx); err != nil {
			core.Log().Error("OnModuleDestroy error", core.F("error", err))
		}
	}
	if len(hooks) > 0 {
		core.Log().Info("lifecycle hooks executed", core.F("OnModuleDestroy", len(hooks)))
	}
}
