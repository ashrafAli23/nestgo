package di

import (
	"context"
	"strings"
	"testing"

	core "github.com/ashrafAli23/nestgo/core"
	"go.uber.org/fx"
)

type lifecycleCtrl struct{ log *[]string }

func (c *lifecycleCtrl) RegisterRoutes(core.Router) { *c.log = append(*c.log, "routes") }
func (c *lifecycleCtrl) OnModuleInit(context.Context) error {
	*c.log = append(*c.log, "init")
	return nil
}
func (c *lifecycleCtrl) OnModuleDestroy(context.Context) error {
	*c.log = append(*c.log, "destroy")
	return nil
}

// A controller that implements the lifecycle interfaces is initialized before
// the server starts and destroyed after it drains — on the DI path too.
func TestControllerLifecycleHooksRunOnDIPath(t *testing.T) {
	var log []string
	srv := &fakeServer{onShutdown: func() { log = append(log, "drain") }}
	app := newTestApp(srv, core.DefaultConfig(),
		fx.Provide(AsController(func() *lifecycleCtrl { return &lifecycleCtrl{log: &log} })),
	)
	if err := app.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := app.Stop(context.Background()); err != nil {
		t.Fatalf("stop: %v", err)
	}
	want := []string{"routes", "init", "drain", "destroy"}
	if len(log) != len(want) {
		t.Fatalf("log = %v, want %v", log, want)
	}
	for i := range want {
		if log[i] != want[i] {
			t.Fatalf("log = %v, want %v", log, want)
		}
	}
}

// orderSvc and orderCtrl carry distinct log prefixes so
// TestServiceHooksRunBeforeControllerHooks can tell service hooks and
// controller hooks apart in the shared log.
type orderSvc struct{ log *[]string }

func (s *orderSvc) OnModuleInit(context.Context) error {
	*s.log = append(*s.log, "init:svc")
	return nil
}
func (s *orderSvc) OnModuleDestroy(context.Context) error {
	*s.log = append(*s.log, "destroy:svc")
	return nil
}

type orderCtrl struct{ log *[]string }

func (c *orderCtrl) RegisterRoutes(core.Router) {}
func (c *orderCtrl) OnModuleInit(context.Context) error {
	*c.log = append(*c.log, "init:ctrl")
	return nil
}
func (c *orderCtrl) OnModuleDestroy(context.Context) error {
	*c.log = append(*c.log, "destroy:ctrl")
	return nil
}

// Service hooks (di.Service, AsInitHook/AsDestroyHook) must run before
// controller hooks on start, and after them on stop — see the comment on
// CoreModule.
func TestServiceHooksRunBeforeControllerHooks(t *testing.T) {
	var log []string
	srv := &fakeServer{onShutdown: func() { log = append(log, "drain") }}
	app := newTestApp(srv, core.DefaultConfig(),
		Service(func() *orderSvc { return &orderSvc{log: &log} }),
		fx.Provide(AsController(func() *orderCtrl { return &orderCtrl{log: &log} })),
	)
	if err := app.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := app.Stop(context.Background()); err != nil {
		t.Fatalf("stop: %v", err)
	}
	want := "init:svc,init:ctrl,drain,destroy:ctrl,destroy:svc"
	if got := strings.Join(log, ","); got != want {
		t.Fatalf("log = %s, want %s", got, want)
	}
}
