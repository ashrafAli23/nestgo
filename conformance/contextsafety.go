package conformance

import (
	"testing"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

var contextChecks = []check{
	{"context/clone-detached-snapshot", func(t *testing.T, f Factory) {
		type snap struct{ method, id string }
		got := make(chan snap, 1)
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/c/:id", func(c core.Context) error {
				cl := c.Clone()
				go func() {
					// Read AFTER the handler returned and the original
					// context was recycled.
					time.Sleep(150 * time.Millisecond)
					got <- snap{cl.Method(), cl.Param("id")}
				}()
				return c.NoContent(204)
			})
		})
		if r := get(t, base+"/c/77"); r.status != 204 {
			t.Fatalf("status = %d, want 204", r.status)
		}
		select {
		case sn := <-got:
			if sn.method != "GET" || sn.id != "77" {
				t.Fatalf("clone read {method:%q id:%q}, want {GET 77} — snapshot must stay valid after the handler returns", sn.method, sn.id)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("clone reader goroutine never reported (did it panic?)")
		}
	}},

	{"context/use-after-release-panics", func(t *testing.T, f Factory) {
		leak := make(chan core.Context, 1)
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/l", func(c core.Context) error {
				leak <- c
				return c.NoContent(204)
			})
		})
		if r := get(t, base+"/l"); r.status != 204 {
			t.Fatalf("status = %d, want 204", r.status)
		}
		c := <-leak
		panicked := func() (p bool) {
			defer func() {
				if recover() != nil {
					p = true
				}
			}()
			_ = c.Method()
			return
		}
		deadline := time.Now().Add(2 * time.Second)
		for !panicked() {
			if time.Now().After(deadline) {
				t.Fatal("using the original context after the handler returned did not panic — stale references would silently read recycled data")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}},

	{"context/request-context-present", func(t *testing.T, f Factory) {
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/rc", func(c core.Context) error {
				ctx := c.RequestCtx()
				if ctx == nil {
					return core.NewHTTPError(500, "RequestCtx returned nil")
				}
				if ctx.Err() != nil {
					return core.NewHTTPError(500, "RequestCtx already canceled during handler")
				}
				return c.NoContent(204)
			})
		})
		if r := get(t, base+"/rc"); r.status != 204 {
			t.Fatalf("status = %d, want 204 (body: %s)", r.status, r.body)
		}
	}},
}
