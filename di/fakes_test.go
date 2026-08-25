package di

import (
	core "github.com/ashrafAli23/nestgo/core"
)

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
