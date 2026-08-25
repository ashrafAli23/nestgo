package di

import (
	"context"
	"strings"
	"testing"

	core "github.com/ashrafAli23/nestgo/core"
	"go.uber.org/fx"
)

type lifecycleSvc struct{ log *[]string }

func (s *lifecycleSvc) OnModuleInit(context.Context) error {
	*s.log = append(*s.log, "init")
	return nil
}
func (s *lifecycleSvc) OnModuleDestroy(context.Context) error {
	*s.log = append(*s.log, "destroy")
	return nil
}

type plainSvc struct{ v int }

func TestServiceProvidesOneInstanceAndHooksLifecycle(t *testing.T) {
	var log []string
	calls := 0
	ctor := func() *lifecycleSvc { calls++; return &lifecycleSvc{log: &log} }
	var injected *lifecycleSvc
	srv := &fakeServer{onShutdown: func() { log = append(log, "drain") }}
	app := newTestApp(srv, core.DefaultConfig(),
		Service(ctor),
		Invoke(func(s *lifecycleSvc) { injected = s }),
	)
	if err := app.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	if calls != 1 {
		t.Fatalf("constructor called %d times, want exactly 1 (one instance)", calls)
	}
	if injected == nil {
		t.Fatal("service must be injectable by its concrete type")
	}
	if err := app.Stop(context.Background()); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if got := strings.Join(log, ","); got != "init,drain,destroy" {
		t.Fatalf("log = %s, want init,drain,destroy", got)
	}
}

func TestServiceWithoutLifecycleJustProvides(t *testing.T) {
	var got *plainSvc
	app := newTestApp(&fakeServer{}, core.DefaultConfig(),
		Service(func() *plainSvc { return &plainSvc{v: 7} }),
		Invoke(func(p *plainSvc) { got = p }),
	)
	if err := app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer app.Stop(context.Background())
	if got == nil || got.v != 7 {
		t.Fatalf("injected = %+v, want v=7", got)
	}
}

func TestServiceWithErrorReturningConstructor(t *testing.T) {
	var got *plainSvc
	app := newTestApp(&fakeServer{}, core.DefaultConfig(),
		Service(func() (*plainSvc, error) { return &plainSvc{v: 1}, nil }),
		Invoke(func(p *plainSvc) { got = p }),
	)
	if err := app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer app.Stop(context.Background())
	if got == nil {
		t.Fatal("(T, error) constructors must be supported")
	}
}

func TestServiceRejectsInvalidConstructor(t *testing.T) {
	defer func() {
		r := recover()
		msg, ok := r.(string)
		if !ok || !strings.Contains(msg, "di.Service") {
			t.Fatalf("expected a di.Service panic for a non-func constructor, got %v", r)
		}
	}()
	Service(42)
}

func TestServiceWithoutLifecycleEmitsNoHook(t *testing.T) {
	var got int
	app := newTestApp(&fakeServer{}, core.DefaultConfig(),
		Service(func() *plainSvc { return &plainSvc{v: 7} }),
		Invoke(func(reg LifecycleRegistration) { got = len(reg.InitHooks) + len(reg.DestroyHooks) }),
	)
	if err := app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer app.Stop(context.Background())
	if got != 0 {
		t.Fatalf("lifecycle hook count = %d, want 0 for a service with no lifecycle interfaces", got)
	}
}

func TestModuleControllerSupplyCompose(t *testing.T) {
	var log []string
	var supplied *plainSvc
	var raw string
	m := Module("users",
		Controller(func() *lifecycleCtrl { return &lifecycleCtrl{log: &log} }),
		Supply(&plainSvc{v: 3}),
		Invoke(func(p *plainSvc) { supplied = p }),
		fx.Provide(func() string { return "raw" }),
		fx.Invoke(func(s string) { raw = s }),
	)
	app := newTestApp(&fakeServer{}, core.DefaultConfig(), m)
	if err := app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer app.Stop(context.Background())
	if len(log) == 0 || log[0] != "routes" {
		t.Fatalf("controller routes not registered; log = %v", log)
	}
	if supplied == nil || supplied.v != 3 {
		t.Fatalf("Supply value not injected: %+v", supplied)
	}
	if raw != "raw" {
		t.Fatalf("raw fx option did not compose with di wrappers inside di.Module: raw = %q, want %q", raw, "raw")
	}
}
