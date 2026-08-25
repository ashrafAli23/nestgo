package app_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/ashrafAli23/nestgo/app"
	core "github.com/ashrafAli23/nestgo/core"
)

// ─── Fakes ──────────────────────────────────────────────────────────────────

type fakeRouter struct{ routes []string }

func (f *fakeRouter) add(m, p string) { f.routes = append(f.routes, m+" "+p) }

func (f *fakeRouter) GET(p string, _ core.HandlerFunc, _ ...core.MiddlewareFunc)  { f.add("GET", p) }
func (f *fakeRouter) POST(p string, _ core.HandlerFunc, _ ...core.MiddlewareFunc) { f.add("POST", p) }
func (f *fakeRouter) PUT(p string, _ core.HandlerFunc, _ ...core.MiddlewareFunc)  { f.add("PUT", p) }
func (f *fakeRouter) DELETE(p string, _ core.HandlerFunc, _ ...core.MiddlewareFunc) {
	f.add("DELETE", p)
}
func (f *fakeRouter) PATCH(p string, _ core.HandlerFunc, _ ...core.MiddlewareFunc) { f.add("PATCH", p) }
func (f *fakeRouter) OPTIONS(p string, _ core.HandlerFunc, _ ...core.MiddlewareFunc) {
	f.add("OPTIONS", p)
}
func (f *fakeRouter) HEAD(p string, _ core.HandlerFunc, _ ...core.MiddlewareFunc) { f.add("HEAD", p) }
func (f *fakeRouter) ANY(p string, _ core.HandlerFunc, _ ...core.MiddlewareFunc)  { f.add("ANY", p) }
func (f *fakeRouter) Group(string, ...core.MiddlewareFunc) core.Router            { return f }
func (f *fakeRouter) Use(...core.MiddlewareFunc)                                  { f.routes = append(f.routes, "USE") }
func (f *fakeRouter) Static(string, string, ...core.MiddlewareFunc)               {}
func (f *fakeRouter) StaticFile(string, string, ...core.MiddlewareFunc)           {}

// fakeServer records lifecycle events. Start blocks until Shutdown (like a
// real server) unless startErr is set.
type fakeServer struct {
	fakeRouter
	startErr error
	mu       sync.Mutex
	events   []string
	closed   chan struct{}
	once     sync.Once
}

func newFakeServer() *fakeServer { return &fakeServer{closed: make(chan struct{})} }

func (s *fakeServer) record(ev string) {
	s.mu.Lock()
	s.events = append(s.events, ev)
	s.mu.Unlock()
}

func (s *fakeServer) log() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.events...)
}

func (s *fakeServer) Start(string) error {
	if s.startErr != nil {
		return s.startErr
	}
	s.record("listen")
	<-s.closed
	return http.ErrServerClosed
}

func (s *fakeServer) StartTLS(string, string, string) error { return s.Start("") }

func (s *fakeServer) Shutdown(context.Context) error {
	s.record("drain")
	s.once.Do(func() { close(s.closed) })
	return nil
}

func (s *fakeServer) Name() string            { return "fake" }
func (s *fakeServer) Underlying() interface{} { return nil }

func provider(s *fakeServer) app.ServerProvider {
	return func(*core.Config) core.Server { return s }
}

func waitFor(t *testing.T, s *fakeServer, event string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, ev := range s.log() {
			if ev == event {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("event %q never recorded; log = %v", event, s.log())
}

func assertLog(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("log = %v\nwant  %v", got, want)
	}
}

// ─── Components ─────────────────────────────────────────────────────────────

type svc struct {
	s    *fakeServer
	name string
}

func (v *svc) OnModuleInit(context.Context) error    { v.s.record("init:" + v.name); return nil }
func (v *svc) OnModuleDestroy(context.Context) error { v.s.record("destroy:" + v.name); return nil }

type ctrl struct{ s *fakeServer }

func (c *ctrl) RegisterRoutes(r core.Router) {
	c.s.record("routes")
	r.GET("/x", func(core.Context) error { return nil })
}
func (c *ctrl) OnModuleInit(context.Context) error { c.s.record("init:ctrl"); return nil }

type failingInit struct{}

func (failingInit) OnModuleInit(context.Context) error { return errors.New("init boom") }

type blockingInit struct{ entered, release chan struct{} }

func (b *blockingInit) OnModuleInit(context.Context) error {
	close(b.entered)
	<-b.release
	return nil
}

type brokenSvc struct{ s *fakeServer }

func (b *brokenSvc) OnModuleInit(context.Context) error    { return errors.New("init boom") }
func (b *brokenSvc) OnModuleDestroy(context.Context) error { b.s.record("destroy:broken"); return nil }

// ─── Tests ──────────────────────────────────────────────────────────────────

func TestStartAndStopOrdering(t *testing.T) {
	srv := newFakeServer()
	cfg := core.DefaultConfig()
	cfg.HealthCheck = true
	cfg.OnShutdown = []func(context.Context) error{
		func(context.Context) error { srv.record("hook"); return nil },
	}
	a := app.New(cfg, provider(srv)).
		Register(&ctrl{s: srv}, &svc{s: srv, name: "db"}, &svc{s: srv, name: "cache"})

	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitFor(t, srv, "listen")
	if err := a.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if err := a.Wait(); err != nil {
		t.Fatalf("Wait after Stop = %v, want nil", err)
	}
	assertLog(t, srv.log(), []string{
		"routes", "init:ctrl", "init:db", "init:cache", "listen",
		"drain", "hook", "destroy:cache", "destroy:db", // destroy in reverse registration order
	})
	if strings.Join(srv.routes, ",") != "GET /health,GET /x" {
		t.Fatalf("routes = %v, want health probe then controller route", srv.routes)
	}
}

func TestRegisterRejectsUnknownValues(t *testing.T) {
	srv := newFakeServer()
	err := app.New(nil, provider(srv)).Register("not a component").Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), "implements none of") {
		t.Fatalf("Start = %v, want 'implements none of' error", err)
	}
}

func TestStartTwice(t *testing.T) {
	srv := newFakeServer()
	a := app.New(nil, provider(srv))
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer a.Stop(context.Background())
	if err := a.Start(context.Background()); !errors.Is(err, app.ErrAlreadyStarted) {
		t.Fatalf("second Start = %v, want ErrAlreadyStarted", err)
	}
}

func TestFatalListenErrorSurfacesViaWait(t *testing.T) {
	srv := newFakeServer()
	srv.startErr = errors.New("bind: address already in use")
	a := app.New(nil, provider(srv))
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start must not fail synchronously: %v", err)
	}
	if err := a.Wait(); err == nil || !strings.Contains(err.Error(), "bind") {
		t.Fatalf("Wait = %v, want the listen error", err)
	}
	if err := a.Stop(context.Background()); err != nil {
		t.Fatalf("Stop after fatal = %v", err)
	}
}

func TestSignalStopsWait(t *testing.T) {
	srv := newFakeServer()
	a := app.New(nil, provider(srv))
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, srv, "listen")
	done := make(chan error, 1)
	go func() { done <- a.Wait() }()
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Wait after SIGTERM = %v, want nil", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("SIGTERM did not release Wait")
	}
	_ = a.Stop(context.Background())
}

func TestStopBeforeStartAndDoubleStop(t *testing.T) {
	srv := newFakeServer()
	a := app.New(nil, provider(srv))
	if err := a.Stop(context.Background()); err != nil {
		t.Fatalf("Stop before Start = %v, want nil", err)
	}
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, srv, "listen")
	if err := a.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := a.Stop(context.Background()); err != nil {
		t.Fatalf("second Stop = %v, want nil", err)
	}
	assertLog(t, srv.log(), []string{"listen", "drain"})
}

func TestNilProviderFailsStart(t *testing.T) {
	if err := app.New(nil, nil).Start(context.Background()); err == nil {
		t.Fatal("Start with nil provider must fail")
	}
}

func TestHalfConfiguredTLSFailsStart(t *testing.T) {
	cfg := core.DefaultConfig()
	cfg.TLSCertFile = "cert.pem"
	err := app.New(cfg, provider(newFakeServer())).Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), "incomplete TLS") {
		t.Fatalf("Start = %v, want incomplete-TLS error", err)
	}
}

func TestInitFailureAbortsStart(t *testing.T) {
	srv := newFakeServer()
	err := app.New(nil, provider(srv)).Register(failingInit{}).Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), "init boom") {
		t.Fatalf("Start = %v, want init error", err)
	}
	for _, ev := range srv.log() {
		if ev == "listen" {
			t.Fatal("server must not listen when OnModuleInit fails")
		}
	}
}

func TestRunReturnsAfterSignal(t *testing.T) {
	srv := newFakeServer()
	a := app.New(nil, provider(srv))
	go func() {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			for _, ev := range srv.log() {
				if ev == "listen" {
					_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
					return
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	if err := a.Run(); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
	assertLog(t, srv.log(), []string{"listen", "drain"})
}

func TestUseIsAppliedBeforeRoutes(t *testing.T) {
	srv := newFakeServer()
	cfg := core.DefaultConfig()
	cfg.HealthCheck = true
	a := app.New(cfg, provider(srv)).
		Use(func(next core.HandlerFunc) core.HandlerFunc { return next }).
		Register(&ctrl{s: srv})
	if a.Server() != core.Server(srv) {
		t.Fatal("Server() must return the provider's server")
	}
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, srv, "listen")
	_ = a.Stop(context.Background())
	if got := strings.Join(srv.routes, ","); got != "USE,GET /health,GET /x" {
		t.Fatalf("routes = %q, want Use middleware registered before any route", got)
	}
}

func TestStopDuringStartNeverListens(t *testing.T) {
	srv := newFakeServer()
	b := &blockingInit{entered: make(chan struct{}), release: make(chan struct{})}
	a := app.New(nil, provider(srv)).Register(b)
	startErr := make(chan error, 1)
	go func() { startErr <- a.Start(context.Background()) }()
	<-b.entered
	if err := a.Stop(context.Background()); err != nil {
		t.Fatalf("Stop during Start = %v", err)
	}
	close(b.release)
	if err := <-startErr; err != nil {
		t.Fatalf("Start = %v, want nil", err)
	}
	if err := a.Wait(); err != nil {
		t.Fatalf("Wait = %v, want nil", err)
	}
	for _, ev := range srv.log() {
		if ev == "listen" {
			t.Fatal("server must not listen after Stop")
		}
	}
}

func TestHealthProbesRegisteredBeforeGlobals(t *testing.T) {
	srv := newFakeServer()
	cfg := core.DefaultConfig()
	cfg.HealthCheck = true
	cfg.GlobalGuards = []core.Guard{core.GuardFunc(func(core.Context) (bool, error) {
		return false, core.NewHTTPError(403, "no")
	})}
	a := app.New(cfg, provider(srv))
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitFor(t, srv, "listen")
	_ = a.Stop(context.Background())
	if len(srv.routes) < 2 || srv.routes[0] != "GET /health" || srv.routes[1] != "USE" {
		t.Fatalf("routes = %v, want health probe registered before the global guard middleware", srv.routes)
	}
}

func TestStopAfterFailedInitDestroysOnlyInitialized(t *testing.T) {
	srv := newFakeServer()
	a := app.New(nil, provider(srv)).
		Register(&svc{s: srv, name: "db"}, &brokenSvc{s: srv}, &svc{s: srv, name: "cache"})
	if err := a.Start(context.Background()); err == nil || !strings.Contains(err.Error(), "init boom") {
		t.Fatalf("Start = %v, want init error", err)
	}
	if err := a.Stop(context.Background()); err != nil {
		t.Fatalf("Stop = %v", err)
	}
	assertLog(t, srv.log(), []string{"init:db", "drain", "destroy:db"})
}
