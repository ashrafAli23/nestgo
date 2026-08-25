package di

import (
	"context"
	"strings"
	"testing"

	core "github.com/ashrafAli23/nestgo/core"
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
		if r == nil || !strings.Contains(r.(string), "di.Service") {
			t.Fatalf("expected a di.Service panic for a non-func constructor, got %v", r)
		}
	}()
	Service(42)
}

func TestModuleControllerSupplyCompose(t *testing.T) {
	var log []string
	var supplied *plainSvc
	m := Module("users",
		Controller(func() *lifecycleCtrl { return &lifecycleCtrl{log: &log} }),
		Supply(&plainSvc{v: 3}),
		Invoke(func(p *plainSvc) { supplied = p }),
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
}
