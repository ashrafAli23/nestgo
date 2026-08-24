package conformance

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

// appendOrder returns middleware that appends tag to the "order" context
// value, so the handler can report the execution order it observed.
func appendOrder(tag string) core.MiddlewareFunc {
	return func(next core.HandlerFunc) core.HandlerFunc {
		return func(c core.Context) error {
			cur, _ := c.Get("order").(string)
			c.Set("order", cur+tag)
			return next(c)
		}
	}
}

var middlewareChecks = []check{
	{"middleware/error-propagation-single-response", func(t *testing.T, f Factory) {
		sawErr := make(chan error, 1)
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.Use(func(next core.HandlerFunc) core.HandlerFunc {
				return func(c core.Context) error {
					err := next(c)
					select {
					case sawErr <- err:
					default:
					}
					return err
				}
			})
			s.GET("/boom", func(c core.Context) error {
				return core.ErrNotFound("nope")
			})
		})
		r := get(t, base+"/boom")
		if r.status != 404 {
			t.Fatalf("status = %d, want 404 (body: %s)", r.status, r.body)
		}
		select {
		case err := <-sawErr:
			if err == nil {
				t.Fatal("Use() middleware received nil from next(c) — handler errors must propagate through the chain")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("Use() middleware never ran")
		}
		dec := json.NewDecoder(strings.NewReader(r.body))
		var v any
		if err := dec.Decode(&v); err != nil {
			t.Fatalf("body is not JSON: %q", r.body)
		}
		if dec.More() {
			t.Fatalf("body holds more than one JSON document: %q — the error handler ran more than once", r.body)
		}
	}},

	{"middleware/execution-order-outermost-first", func(t *testing.T, f Factory) {
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.Use(appendOrder("A"))
			g := s.Group("/g", appendOrder("B"))
			g.GET("/x", func(c core.Context) error {
				order, _ := c.Get("order").(string)
				return c.String(200, "%s", order)
			}, appendOrder("C"))
		})
		r := get(t, base+"/g/x")
		if r.body != "ABC" {
			t.Fatalf("execution order = %q, want %q (server Use -> group middleware -> route middleware -> handler)", r.body, "ABC")
		}
	}},

	{"middleware/use-only-applies-to-later-routes", func(t *testing.T, f Factory) {
		mark := func(next core.HandlerFunc) core.HandlerFunc {
			return func(c core.Context) error {
				c.SetHeader("X-Marked", "1")
				return next(c)
			}
		}
		ok := func(c core.Context) error { return c.NoContent(204) }
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/before", ok)
			s.Use(mark)
			s.GET("/after", ok)
		})
		if r := get(t, base+"/before"); r.headers.Get("X-Marked") != "" {
			t.Errorf("route registered BEFORE Use() got the middleware; the contract is registration-time composition")
		}
		if r := get(t, base+"/after"); r.headers.Get("X-Marked") != "1" {
			t.Errorf("route registered AFTER Use() did not get the middleware")
		}
	}},
}
