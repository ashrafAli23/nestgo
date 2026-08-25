package bootstrap

import (
	"context"
	"errors"
	"os"
	"syscall"
	"testing"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

func TestValidateTLS(t *testing.T) {
	for _, cfg := range []*core.Config{{}, {TLSCertFile: "c.pem", TLSKeyFile: "k.pem"}} {
		if err := ValidateTLS(cfg); err != nil {
			t.Errorf("ValidateTLS(%+v) = %v, want nil", cfg, err)
		}
	}
	for _, cfg := range []*core.Config{{TLSCertFile: "c.pem"}, {TLSKeyFile: "k.pem"}} {
		if err := ValidateTLS(cfg); err == nil {
			t.Errorf("ValidateTLS(%+v) = nil, want incomplete-TLS error", cfg)
		}
	}
}

func TestListenReportsFatalOnce(t *testing.T) {
	boom := errors.New("bind: address already in use")
	srv := newFakeServer(nil)
	srv.startErr = boom
	got := make(chan error, 2)
	Listen(srv, core.DefaultConfig(), func(err error) { got <- err })
	select {
	case err := <-got:
		if !errors.Is(err, boom) {
			t.Fatalf("onFatal got %v, want boom", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("onFatal never called for a failed Start")
	}
	select {
	case err := <-got:
		t.Fatalf("onFatal called twice (second: %v)", err)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestListenTreatsServerClosedAsClean(t *testing.T) {
	srv := newFakeServer(nil)
	called := make(chan error, 1)
	Listen(srv, core.DefaultConfig(), func(err error) { called <- err })
	time.Sleep(50 * time.Millisecond)      // let Start block
	_ = srv.Shutdown(context.Background()) // Start returns http.ErrServerClosed
	select {
	case err := <-called:
		t.Fatalf("onFatal must not fire for http.ErrServerClosed, got %v", err)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestStopDrainsBeforeOnShutdownHooks(t *testing.T) {
	var events []string
	srv := newFakeServer(&events)
	cfg := core.DefaultConfig()
	cfg.OnShutdown = []func(context.Context) error{
		func(context.Context) error {
			events = append(events, "hook")
			return errors.New("logged only")
		},
	}
	if err := Stop(context.Background(), srv, cfg); err != nil {
		t.Fatalf("Stop returned %v, want nil (hook errors are logged, not returned)", err)
	}
	if len(events) != 2 || events[0] != "drain" || events[1] != "hook" {
		t.Fatalf("order = %v, want [drain hook]", events)
	}
}

func TestShutdownTimeoutDefault(t *testing.T) {
	if got := ShutdownTimeout(&core.Config{}); got != 10*time.Second {
		t.Fatalf("default = %v, want 10s", got)
	}
	if got := ShutdownTimeout(&core.Config{ShutdownTimeout: 3 * time.Second}); got != 3*time.Second {
		t.Fatalf("configured = %v, want 3s", got)
	}
}

func TestWatchSignalsInvokesCallback(t *testing.T) {
	prev := signalNotifier
	signalNotifier = func(c chan<- os.Signal, _ ...os.Signal) { c <- syscall.SIGTERM }
	t.Cleanup(func() { signalNotifier = prev })

	got := make(chan os.Signal, 1)
	stop := WatchSignals(func(sig os.Signal) { got <- sig })
	defer stop()
	select {
	case sig := <-got:
		if sig != syscall.SIGTERM {
			t.Fatalf("signal = %v, want SIGTERM", sig)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("onSignal never called")
	}
}

func TestWatchSignalsStopIsIdempotent(t *testing.T) {
	stop := WatchSignals(func(os.Signal) {})
	stop()
	stop() // second call must not panic
}
