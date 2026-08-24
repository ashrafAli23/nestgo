package di

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
	"go.uber.org/fx"
)

// fakeServer implements core.Server on top of fakeRouter.
type fakeServer struct {
	fakeRouter
	startErr   error
	onShutdown func()
}

func (s *fakeServer) Start(string) error                    { return s.startErr }
func (s *fakeServer) StartTLS(string, string, string) error { return s.startErr }
func (s *fakeServer) Shutdown(context.Context) error {
	if s.onShutdown != nil {
		s.onShutdown()
	}
	return nil
}
func (s *fakeServer) Name() string            { return "fake" }
func (s *fakeServer) Underlying() interface{} { return nil }

type recordingDestroy struct {
	record func()
}

func (d *recordingDestroy) OnModuleDestroy(context.Context) error {
	d.record()
	return nil
}

func newTestApp(srv *fakeServer, cfg *core.Config, extra ...fx.Option) *fx.App {
	opts := []fx.Option{
		fx.NopLogger,
		fx.Provide(func() *core.Config { return cfg }),
		fx.Provide(func() core.Server { return srv }),
		fx.Provide(func(s core.Server) core.Router { return s }),
	}
	opts = append(opts, extra...)
	opts = append(opts, CoreModule)
	return fx.New(opts...)
}

// The server must drain in-flight requests BEFORE user OnShutdown hooks and
// BEFORE OnModuleDestroy hooks run.
func TestShutdownOrderDrainsBeforeCleanup(t *testing.T) {
	var order []string
	srv := &fakeServer{onShutdown: func() { order = append(order, "drain") }}
	cfg := &core.Config{
		Addr: ":0",
		OnShutdown: []func(ctx context.Context) error{
			func(context.Context) error { order = append(order, "onshutdown"); return nil },
		},
	}

	app := newTestApp(srv, cfg, fx.Provide(AsDestroyHook(func() *recordingDestroy {
		return &recordingDestroy{record: func() { order = append(order, "destroy") }}
	})))

	ctx := context.Background()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	if err := app.Stop(ctx); err != nil {
		t.Fatalf("stop failed: %v", err)
	}

	want := []string{"drain", "onshutdown", "destroy"}
	if len(order) != len(want) {
		t.Fatalf("expected order %v, got %v", want, order)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("expected order %v, got %v", want, order)
		}
	}
}

// A server that fails to bind must shut the app down with exit code 1 instead
// of leaving a zombie process that never serves traffic.
func TestStartFailureShutsDownApp(t *testing.T) {
	srv := &fakeServer{startErr: errors.New("bind: address already in use")}
	cfg := &core.Config{Addr: ":0"}
	app := newTestApp(srv, cfg)

	ctx := context.Background()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	select {
	case sig := <-app.Wait():
		if sig.ExitCode != 1 {
			t.Fatalf("expected exit code 1, got %d", sig.ExitCode)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("app did not shut down after server start failure")
	}
	_ = app.Stop(ctx)
}

// Exactly one of TLSCertFile/TLSKeyFile set must fail startup, never fall
// back to plaintext HTTP.
func TestHalfConfiguredTLSFailsStartup(t *testing.T) {
	srv := &fakeServer{}
	cfg := &core.Config{Addr: ":0", TLSCertFile: "/etc/tls/cert.pem"}
	app := newTestApp(srv, cfg)

	err := app.Start(context.Background())
	if err == nil {
		_ = app.Stop(context.Background())
		t.Fatal("expected startup error for half-configured TLS")
	}
	if !strings.Contains(err.Error(), "TLS") {
		t.Fatalf("expected TLS configuration error, got %v", err)
	}
}
