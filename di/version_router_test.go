package di

import (
	"errors"
	"strings"
	"testing"

	core "github.com/ashrafAli23/nestgo/core"
)

// ─── Fakes ──────────────────────────────────────────────────────────────────

type recordedRoute struct {
	method  string
	path    string
	handler core.HandlerFunc
}

type fakeRouter struct {
	routes []recordedRoute
}

func (f *fakeRouter) add(method, path string, h core.HandlerFunc) {
	f.routes = append(f.routes, recordedRoute{method: method, path: path, handler: h})
}

func (f *fakeRouter) GET(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc) { f.add("GET", p, h) }
func (f *fakeRouter) POST(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc) {
	f.add("POST", p, h)
}
func (f *fakeRouter) PUT(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc) { f.add("PUT", p, h) }
func (f *fakeRouter) DELETE(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc) {
	f.add("DELETE", p, h)
}
func (f *fakeRouter) PATCH(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc) {
	f.add("PATCH", p, h)
}
func (f *fakeRouter) OPTIONS(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc) {
	f.add("OPTIONS", p, h)
}
func (f *fakeRouter) HEAD(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc) {
	f.add("HEAD", p, h)
}
func (f *fakeRouter) ANY(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc) { f.add("ANY", p, h) }
func (f *fakeRouter) Group(string, ...core.MiddlewareFunc) core.Router           { return f }
func (f *fakeRouter) Use(...core.MiddlewareFunc)                                 {}
func (f *fakeRouter) Static(string, string, ...core.MiddlewareFunc)              {}
func (f *fakeRouter) StaticFile(string, string, ...core.MiddlewareFunc)          {}

// fakeCtx implements only what dispatch needs; other Context methods panic.
type fakeCtx struct {
	core.Context
	headers map[string]string
}

func (f *fakeCtx) GetHeader(key string) string { return f.headers[key] }

func httpCode(t *testing.T, err error) int {
	t.Helper()
	var httpErr *core.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("expected *core.HTTPError, got %v", err)
	}
	return httpErr.Code
}

// ─── Tests ──────────────────────────────────────────────────────────────────

func TestHeaderVersionDispatch(t *testing.T) {
	c := newVersionCollector(core.VersioningConfig{Strategy: core.HeaderVersioning})

	var called string
	c.forVersion("1").GET("/users", func(core.Context) error { called = "v1"; return nil })
	c.forVersion("2").GET("/users", func(core.Context) error { called = "v2"; return nil })

	router := &fakeRouter{}
	if err := c.mount(router); err != nil {
		t.Fatalf("mount failed: %v", err)
	}
	if len(router.routes) != 1 {
		t.Fatalf("expected 1 dispatch route, got %d", len(router.routes))
	}
	if router.routes[0].method != "GET" || router.routes[0].path != "/users" {
		t.Fatalf("unexpected route %+v", router.routes[0])
	}

	h := router.routes[0].handler
	if err := h(&fakeCtx{headers: map[string]string{"Accept-Version": "2"}}); err != nil {
		t.Fatalf("dispatch v2 failed: %v", err)
	}
	if called != "v2" {
		t.Fatalf("expected v2 handler, got %q", called)
	}
	if err := h(&fakeCtx{headers: map[string]string{"Accept-Version": "1"}}); err != nil {
		t.Fatalf("dispatch v1 failed: %v", err)
	}
	if called != "v1" {
		t.Fatalf("expected v1 handler, got %q", called)
	}

	err := h(&fakeCtx{headers: map[string]string{"Accept-Version": "3"}})
	if code := httpCode(t, err); code != 404 {
		t.Fatalf("expected 404 for unknown version, got %d", code)
	}
}

func TestMediaTypeVersionDispatchExactToken(t *testing.T) {
	c := newVersionCollector(core.VersioningConfig{Strategy: core.MediaTypeVersioning})

	var called string
	c.forVersion("1").GET("/users", func(core.Context) error { called = "v1"; return nil })
	c.forVersion("12").GET("/users", func(core.Context) error { called = "v12"; return nil })

	router := &fakeRouter{}
	if err := c.mount(router); err != nil {
		t.Fatalf("mount failed: %v", err)
	}
	h := router.routes[0].handler

	// v1 must NOT swallow a v12 request even though "v1" is a substring of "v12".
	if err := h(&fakeCtx{headers: map[string]string{"Accept": "application/vnd.api.v12+json"}}); err != nil {
		t.Fatalf("dispatch v12 failed: %v", err)
	}
	if called != "v12" {
		t.Fatalf("expected v12 handler, got %q", called)
	}

	if err := h(&fakeCtx{headers: map[string]string{"Accept": "application/vnd.api.v1+json"}}); err != nil {
		t.Fatalf("dispatch v1 failed: %v", err)
	}
	if called != "v1" {
		t.Fatalf("expected v1 handler, got %q", called)
	}

	err := h(&fakeCtx{headers: map[string]string{"Accept": "application/vnd.api.v10+json"}})
	if code := httpCode(t, err); code != 404 {
		t.Fatalf("expected 404 for unregistered v10, got %d", code)
	}
}

func TestDuplicateRouteSameVersionFailsMount(t *testing.T) {
	c := newVersionCollector(core.VersioningConfig{Strategy: core.HeaderVersioning})
	r := c.forVersion("1")
	r.GET("/users", func(core.Context) error { return nil })
	r.GET("/users", func(core.Context) error { return nil })

	err := c.mount(&fakeRouter{})
	if err == nil || !strings.Contains(err.Error(), "duplicate route") {
		t.Fatalf("expected duplicate route error, got %v", err)
	}
}

func TestStaticNotSupportedOnVersionedControllers(t *testing.T) {
	c := newVersionCollector(core.VersioningConfig{Strategy: core.HeaderVersioning})
	c.forVersion("1").Static("/assets", "./assets")

	err := c.mount(&fakeRouter{})
	if err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("expected static-not-supported error, got %v", err)
	}
}

func TestAnyMixedWithSpecificMethodFailsMount(t *testing.T) {
	c := newVersionCollector(core.VersioningConfig{Strategy: core.HeaderVersioning})
	c.forVersion("1").GET("/users", func(core.Context) error { return nil })
	c.forVersion("2").ANY("/users", func(core.Context) error { return nil })

	err := c.mount(&fakeRouter{})
	if err == nil || !strings.Contains(err.Error(), "ANY") {
		t.Fatalf("expected ANY/method conflict error, got %v", err)
	}
}

func TestVersionRouterMiddlewareComposition(t *testing.T) {
	c := newVersionCollector(core.VersioningConfig{Strategy: core.HeaderVersioning})

	var order []string
	mw := func(name string) core.MiddlewareFunc {
		return func(next core.HandlerFunc) core.HandlerFunc {
			return func(ctx core.Context) error {
				order = append(order, name)
				return next(ctx)
			}
		}
	}

	g := c.forVersion("1").Group("/api", mw("group"))
	g.Use(mw("use"))
	g.GET("/users", func(core.Context) error {
		order = append(order, "handler")
		return nil
	}, mw("route"))

	router := &fakeRouter{}
	if err := c.mount(router); err != nil {
		t.Fatalf("mount failed: %v", err)
	}
	if got := router.routes[0].path; got != "/api/users" {
		t.Fatalf("expected path /api/users, got %q", got)
	}

	err := router.routes[0].handler(&fakeCtx{headers: map[string]string{"Accept-Version": "1"}})
	if err != nil {
		t.Fatalf("handler failed: %v", err)
	}
	want := []string{"group", "use", "route", "handler"}
	if len(order) != len(want) {
		t.Fatalf("expected order %v, got %v", want, order)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("expected order %v, got %v", want, order)
		}
	}
}

func TestJoinPaths(t *testing.T) {
	cases := []struct{ prefix, path, want string }{
		{"", "/users", "/users"},
		{"/api", "", "/api"},
		{"/api", "/users", "/api/users"},
		{"/api/", "/users", "/api/users"},
		{"/api", "users", "/api/users"},
		{"/api", "/", "/api/"},
	}
	for _, tc := range cases {
		if got := joinPaths(tc.prefix, tc.path); got != tc.want {
			t.Errorf("joinPaths(%q, %q) = %q, want %q", tc.prefix, tc.path, got, tc.want)
		}
	}
}
