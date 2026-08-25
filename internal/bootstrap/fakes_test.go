package bootstrap

import (
	"context"
	"net/http"
	"sync"

	core "github.com/ashrafAli23/nestgo/core"
)

// ─── Fakes shared by the bootstrap tests ───────────────────────────────────

type recordedRoute struct {
	method  string
	path    string
	handler core.HandlerFunc
}

// fakeRouter records routes, Use calls, and child groups.
type fakeRouter struct {
	prefix string
	routes []recordedRoute
	uses   [][]core.MiddlewareFunc
	groups []*fakeRouter
}

func (f *fakeRouter) add(method, path string, h core.HandlerFunc) {
	f.routes = append(f.routes, recordedRoute{method: method, path: path, handler: h})
}

func (f *fakeRouter) GET(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc)     { f.add("GET", p, h) }
func (f *fakeRouter) POST(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc)    { f.add("POST", p, h) }
func (f *fakeRouter) PUT(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc)     { f.add("PUT", p, h) }
func (f *fakeRouter) DELETE(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc)  { f.add("DELETE", p, h) }
func (f *fakeRouter) PATCH(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc)   { f.add("PATCH", p, h) }
func (f *fakeRouter) OPTIONS(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc) { f.add("OPTIONS", p, h) }
func (f *fakeRouter) HEAD(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc)    { f.add("HEAD", p, h) }
func (f *fakeRouter) ANY(p string, h core.HandlerFunc, _ ...core.MiddlewareFunc)     { f.add("ANY", p, h) }

func (f *fakeRouter) Group(prefix string, _ ...core.MiddlewareFunc) core.Router {
	g := &fakeRouter{prefix: prefix}
	f.groups = append(f.groups, g)
	return g
}
func (f *fakeRouter) Use(mw ...core.MiddlewareFunc)                      { f.uses = append(f.uses, mw) }
func (f *fakeRouter) Static(string, string, ...core.MiddlewareFunc)     {}
func (f *fakeRouter) StaticFile(string, string, ...core.MiddlewareFunc) {}

// fakeServer implements core.Server. Like a real server, Start blocks until
// Shutdown and then returns http.ErrServerClosed — unless startErr is set,
// in which case Start returns it immediately (port in use, bad cert, ...).
type fakeServer struct {
	fakeRouter
	startErr error
	events   *[]string
	mu       sync.Mutex
	closed   chan struct{}
	once     sync.Once
}

func newFakeServer(events *[]string) *fakeServer {
	return &fakeServer{events: events, closed: make(chan struct{})}
}

func (s *fakeServer) record(ev string) {
	if s.events == nil {
		return
	}
	s.mu.Lock()
	*s.events = append(*s.events, ev)
	s.mu.Unlock()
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

// fakeCtx implements only what the tests need; other Context methods panic
// via the embedded nil interface.
type fakeCtx struct {
	core.Context
	headers map[string]string
	status  int
	body    interface{}
}

func (f *fakeCtx) GetHeader(key string) string { return f.headers[key] }

func (f *fakeCtx) JSON(status int, data interface{}) error {
	f.status = status
	f.body = data
	return nil
}
