package di

import (
	"context"
	"testing"

	core "github.com/ashrafAli23/nestgo/core"
	"go.uber.org/fx"
)

type lifecycleCtrl struct{ log *[]string }

func (c *lifecycleCtrl) RegisterRoutes(core.Router)            { *c.log = append(*c.log, "routes") }
func (c *lifecycleCtrl) OnModuleInit(context.Context) error    { *c.log = append(*c.log, "init"); return nil }
func (c *lifecycleCtrl) OnModuleDestroy(context.Context) error { *c.log = append(*c.log, "destroy"); return nil }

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
