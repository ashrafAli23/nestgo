package bootstrap

import (
	"errors"
	"fmt"
	"strings"

	core "github.com/ashrafAli23/nestgo/core"
)

// ─── Header/MediaType Version Dispatch ──────────────────────────────────────
//
// For HeaderVersioning and MediaTypeVersioning, multiple controller versions
// share the same URI paths. Registering each version directly on the router
// (differentiated only by a guard) is broken on both adapters: gin panics at
// startup on the duplicate route, and fiber stops at the first version's
// guard with 404 so later versions are never reachable.
//
// Instead, versioned controllers register their routes into a versionCollector
// via a recording Router. After all controllers are processed, exactly ONE
// route per method+path is mounted on the real router; its handler dispatches
// to the correct version's handler chain based on the version header or the
// Accept media type.

// versionCollector gathers versioned routes and mounts dispatch routes.
type versionCollector struct {
	cfg    core.VersioningConfig
	order  []routeKey
	routes map[routeKey]*versionedRoute
	errs   []error
}

type routeKey struct {
	method string
	path   string
}

type versionedRoute struct {
	versions []string // registration order
	handlers map[string]core.HandlerFunc
}

func newVersionCollector(cfg core.VersioningConfig) *versionCollector {
	return &versionCollector{
		cfg:    cfg,
		routes: make(map[routeKey]*versionedRoute),
	}
}

// forVersion returns a recording Router for one controller version.
func (c *versionCollector) forVersion(version string) core.Router {
	return &versionRouter{collector: c, version: version}
}

func (c *versionCollector) add(method, path, version string, handler core.HandlerFunc) {
	key := routeKey{method: method, path: path}
	vr, ok := c.routes[key]
	if !ok {
		vr = &versionedRoute{handlers: make(map[string]core.HandlerFunc)}
		c.routes[key] = vr
		c.order = append(c.order, key)
	}
	if _, dup := vr.handlers[version]; dup {
		c.errs = append(c.errs, fmt.Errorf(
			"nestgo: duplicate route %s %s registered twice for version %q", method, path, version))
		return
	}
	vr.versions = append(vr.versions, version)
	vr.handlers[version] = handler
}

// mount registers one dispatch route per collected method+path on the router.
// It returns an error (instead of letting the underlying router panic) for
// configurations that cannot be represented.
func (c *versionCollector) mount(router core.Router) (err error) {
	if len(c.errs) > 0 {
		return errors.Join(c.errs...)
	}

	// A path that mixes ANY with specific methods across versions cannot be
	// mounted (ANY claims every method on the path), so fail fast.
	specific := make(map[string]string)
	for _, key := range c.order {
		if key.method != "ANY" {
			specific[key.path] = key.method
		}
	}
	for _, key := range c.order {
		if key.method == "ANY" {
			if m, clash := specific[key.path]; clash {
				return fmt.Errorf(
					"nestgo: versioned route %q registers both ANY and %s across versions; use one or the other with header/media-type versioning",
					key.path, m)
			}
		}
	}

	// The underlying router may panic on registration (e.g. gin, when a
	// non-versioned route already claimed the same path). Convert that into
	// a startup error instead of an opaque panic.
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf(
				"nestgo: registering versioned dispatch route failed: %v (a non-versioned route may already use the same path)", r)
		}
	}()

	for _, key := range c.order {
		handler := c.dispatchHandler(c.routes[key])
		switch key.method {
		case "GET":
			router.GET(key.path, handler)
		case "POST":
			router.POST(key.path, handler)
		case "PUT":
			router.PUT(key.path, handler)
		case "DELETE":
			router.DELETE(key.path, handler)
		case "PATCH":
			router.PATCH(key.path, handler)
		case "OPTIONS":
			router.OPTIONS(key.path, handler)
		case "HEAD":
			router.HEAD(key.path, handler)
		case "ANY":
			router.ANY(key.path, handler)
		}
	}
	return nil
}

// dispatchHandler selects the handler for the version requested by the client.
func (c *versionCollector) dispatchHandler(vr *versionedRoute) core.HandlerFunc {
	strategy := c.cfg.Strategy
	header := c.cfg.Header
	if header == "" {
		header = "Accept-Version"
	}

	return func(ctx core.Context) error {
		switch strategy {
		case core.HeaderVersioning:
			v := ctx.GetHeader(header)
			if h, ok := vr.handlers[v]; ok {
				return h(ctx)
			}
			return core.ErrNotFound(fmt.Sprintf("version '%s' not found", v))

		case core.MediaTypeVersioning:
			accept := ctx.GetHeader("Accept")
			for _, v := range vr.versions {
				if core.MediaTypeAcceptsVersion(accept, v) {
					return vr.handlers[v](ctx)
				}
			}
			return core.ErrNotFound("unsupported media type version")

		default:
			return core.ErrNotFound("unsupported version")
		}
	}
}

// versionRouter is a core.Router that records routes into a versionCollector
// instead of registering them, composing group/route middleware around each
// handler at registration time (matching adapter semantics: Use only affects
// routes registered afterwards).
type versionRouter struct {
	collector *versionCollector
	version   string
	prefix    string
	mws       []core.MiddlewareFunc // outermost first
}

func (r *versionRouter) handle(method, path string, h core.HandlerFunc, mw []core.MiddlewareFunc) {
	handler := h
	for i := len(mw) - 1; i >= 0; i-- {
		handler = mw[i](handler)
	}
	for i := len(r.mws) - 1; i >= 0; i-- {
		handler = r.mws[i](handler)
	}
	r.collector.add(method, joinPaths(r.prefix, path), r.version, handler)
}

func (r *versionRouter) GET(path string, h core.HandlerFunc, mw ...core.MiddlewareFunc) {
	r.handle("GET", path, h, mw)
}

func (r *versionRouter) POST(path string, h core.HandlerFunc, mw ...core.MiddlewareFunc) {
	r.handle("POST", path, h, mw)
}

func (r *versionRouter) PUT(path string, h core.HandlerFunc, mw ...core.MiddlewareFunc) {
	r.handle("PUT", path, h, mw)
}

func (r *versionRouter) DELETE(path string, h core.HandlerFunc, mw ...core.MiddlewareFunc) {
	r.handle("DELETE", path, h, mw)
}

func (r *versionRouter) PATCH(path string, h core.HandlerFunc, mw ...core.MiddlewareFunc) {
	r.handle("PATCH", path, h, mw)
}

func (r *versionRouter) OPTIONS(path string, h core.HandlerFunc, mw ...core.MiddlewareFunc) {
	r.handle("OPTIONS", path, h, mw)
}

func (r *versionRouter) HEAD(path string, h core.HandlerFunc, mw ...core.MiddlewareFunc) {
	r.handle("HEAD", path, h, mw)
}

func (r *versionRouter) ANY(path string, h core.HandlerFunc, mw ...core.MiddlewareFunc) {
	r.handle("ANY", path, h, mw)
}

func (r *versionRouter) Group(prefix string, mw ...core.MiddlewareFunc) core.Router {
	child := &versionRouter{
		collector: r.collector,
		version:   r.version,
		prefix:    joinPaths(r.prefix, prefix),
	}
	child.mws = append(append([]core.MiddlewareFunc{}, r.mws...), mw...)
	return child
}

func (r *versionRouter) Use(mw ...core.MiddlewareFunc) {
	r.mws = append(r.mws, mw...)
}

func (r *versionRouter) Static(path string, root string, mw ...core.MiddlewareFunc) {
	r.collector.errs = append(r.collector.errs, fmt.Errorf(
		"nestgo: Static(%q) is not supported on header/media-type versioned controllers", path))
}

func (r *versionRouter) StaticFile(path string, filePath string, mw ...core.MiddlewareFunc) {
	r.collector.errs = append(r.collector.errs, fmt.Errorf(
		"nestgo: StaticFile(%q) is not supported on header/media-type versioned controllers", path))
}

func joinPaths(prefix, path string) string {
	if prefix == "" {
		return path
	}
	if path == "" {
		return prefix
	}
	return strings.TrimSuffix(prefix, "/") + "/" + strings.TrimPrefix(path, "/")
}
