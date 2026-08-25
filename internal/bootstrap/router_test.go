package bootstrap

import (
	"errors"
	"testing"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

func TestBuildRouterUsesGlobalPrefixGroup(t *testing.T) {
	srv := newFakeServer(nil)
	cfg := core.DefaultConfig()
	cfg.GlobalPrefix = "/api"
	r := BuildRouter(srv, cfg)
	if len(srv.groups) != 1 || srv.groups[0].prefix != "/api" {
		t.Fatalf("expected one /api group, got %+v", srv.groups)
	}
	if r != core.Router(srv.groups[0]) {
		t.Fatal("BuildRouter must return the prefix group router")
	}
}

func TestBuildRouterWithoutPrefixReturnsServer(t *testing.T) {
	srv := newFakeServer(nil)
	if r := BuildRouter(srv, core.DefaultConfig()); r != core.Router(srv) {
		t.Fatal("without GlobalPrefix the server itself is the router")
	}
}

func TestBuildRouterAppliesGlobalsInOrder(t *testing.T) {
	srv := newFakeServer(nil)
	cfg := core.DefaultConfig()
	noop := func(next core.HandlerFunc) core.HandlerFunc { return next }
	cfg.GlobalMiddlewares = []core.MiddlewareFunc{noop, noop}
	cfg.RequestTimeout = time.Second
	cfg.GlobalGuards = []core.Guard{core.GuardFunc(func(core.Context) (bool, error) { return true, nil })}
	BuildRouter(srv, cfg)
	// Use #1: the two GlobalMiddlewares; #2: the RequestTimeout middleware;
	// #3: the guards/pipes/interceptors/filters chain.
	if len(srv.uses) != 3 {
		t.Fatalf("Use called %d times, want 3", len(srv.uses))
	}
	if len(srv.uses[0]) != 2 {
		t.Fatalf("first Use must carry the 2 GlobalMiddlewares, got %d", len(srv.uses[0]))
	}
	if len(srv.uses[1]) != 1 {
		t.Fatalf("second Use must carry the RequestTimeout middleware, got %d", len(srv.uses[1]))
	}
}

func TestBuildRouterSkipsEmptyGlobals(t *testing.T) {
	srv := newFakeServer(nil)
	BuildRouter(srv, core.DefaultConfig())
	if len(srv.uses) != 0 {
		t.Fatalf("no globals configured but Use called %d times", len(srv.uses))
	}
}

func TestRegisterHealthGating(t *testing.T) {
	srv := newFakeServer(nil)
	RegisterHealth(srv, core.DefaultConfig())
	if len(srv.routes) != 0 {
		t.Fatalf("no probes configured but %d routes registered", len(srv.routes))
	}

	srv = newFakeServer(nil)
	cfg := core.DefaultConfig()
	cfg.HealthCheck = true
	cfg.ReadinessCheck = func() error { return errors.New("db down") }
	RegisterHealth(srv, cfg)
	if len(srv.routes) != 2 || srv.routes[0].path != "/health" || srv.routes[1].path != "/ready" {
		t.Fatalf("routes = %+v, want /health then /ready", srv.routes)
	}
	c := &fakeCtx{}
	_ = srv.routes[0].handler(c)
	if c.status != 200 {
		t.Fatalf("/health status = %d, want 200", c.status)
	}
	c = &fakeCtx{}
	_ = srv.routes[1].handler(c)
	if c.status != 503 {
		t.Fatalf("/ready with a failing check: status = %d, want 503", c.status)
	}
}

func TestRegisterHealthReadyWithoutHealthCheck(t *testing.T) {
	srv := newFakeServer(nil)
	cfg := core.DefaultConfig()
	cfg.ReadinessCheck = func() error { return nil }
	RegisterHealth(srv, cfg)
	if len(srv.routes) != 1 || srv.routes[0].path != "/ready" {
		t.Fatalf("routes = %+v, want only /ready", srv.routes)
	}
}
