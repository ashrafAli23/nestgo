package conformance

import (
	"strings"
	"testing"

	core "github.com/ashrafAli23/nestgo/core"
)

var errorChecks = []check{
	{"errors/http-error-status-mapping", func(t *testing.T, f Factory) {
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/teapot", func(c core.Context) error {
				return core.NewHTTPError(418, "i am a teapot")
			})
		})
		r := get(t, base+"/teapot")
		if r.status != 418 {
			t.Errorf("status = %d, want 418", r.status)
		}
		if !strings.Contains(r.body, "i am a teapot") {
			t.Errorf("body %q missing the HTTPError message", r.body)
		}
	}},

	{"errors/panic-generic-500-and-survival", func(t *testing.T, f Factory) {
		const secret = "conformance-secret-panic-detail"
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/panic", func(c core.Context) error { panic(secret) })
			s.GET("/alive", func(c core.Context) error { return c.NoContent(204) })
		})
		r := get(t, base+"/panic")
		if r.status != 500 {
			t.Errorf("panic status = %d, want 500", r.status)
		}
		if strings.Contains(r.body, secret) {
			t.Errorf("panic detail leaked to the client: %q", r.body)
		}
		if r := get(t, base+"/alive"); r.status != 204 {
			t.Fatalf("server did not survive the panic: follow-up status = %d, want 204", r.status)
		}
	}},
}
