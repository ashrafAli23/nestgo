package conformance

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

var requestChecks = []check{
	{"request/query-default-absent-vs-empty", func(t *testing.T, f Factory) {
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/qd", func(c core.Context) error {
				return c.String(200, "[%s]", c.QueryDefault("q", "DEFAULT"))
			})
		})
		if r := get(t, base+"/qd"); r.body != "[DEFAULT]" {
			t.Errorf("absent key: body = %q, want %q", r.body, "[DEFAULT]")
		}
		if r := get(t, base+"/qd?q="); r.body != "[]" {
			t.Errorf("present-but-empty key: body = %q, want %q (must NOT fall back to the default)", r.body, "[]")
		}
		if r := get(t, base+"/qd?q=v"); r.body != "[v]" {
			t.Errorf("present key: body = %q, want %q", r.body, "[v]")
		}
	}},

	{"request/headers-and-content-type", func(t *testing.T, f Factory) {
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.POST("/h", func(c core.Context) error {
				return c.JSON(200, map[string]string{
					"ct": c.ContentType(),
					"x":  c.GetHeader("X-Conformance"),
				})
			})
		})
		req, _ := http.NewRequest(http.MethodPost, base+"/h", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Conformance", "yes")
		r := do(t, req)
		if !strings.Contains(r.body, `"x":"yes"`) {
			t.Errorf("GetHeader: body %q missing %q", r.body, `"x":"yes"`)
		}
		if !strings.Contains(r.body, "application/json") {
			t.Errorf("ContentType: body %q missing %q", r.body, "application/json")
		}
	}},

	{"request/full-url-absolute", func(t *testing.T, f Factory) {
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/full", func(c core.Context) error {
				return c.String(200, "%s", c.FullURL())
			})
		})
		want := base + "/full?q=1"
		if r := get(t, base+"/full?q=1"); r.body != want {
			t.Errorf("FullURL = %q, want %q (scheme://host/path?query)", r.body, want)
		}
	}},

	{"request/body-double-read-and-stability", func(t *testing.T, f Factory) {
		captured := make(chan []byte, 2)
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.POST("/echo", func(c core.Context) error {
				b1, err := c.Body()
				if err != nil {
					return err
				}
				b2, err := c.Body()
				if err != nil {
					return err
				}
				if !bytes.Equal(b1, b2) {
					return core.NewHTTPError(500, "second Body() read differs from first")
				}
				captured <- b1
				return c.NoContent(204)
			})
		})
		bodyA := strings.Repeat("A", 512)
		if r := post(t, base+"/echo", "text/plain", bodyA); r.status != 204 {
			t.Fatalf("first request status = %d, want 204 (body: %s)", r.status, r.body)
		}
		var first []byte
		select {
		case first = <-captured:
		case <-time.After(2 * time.Second):
			t.Fatal("handler never captured the body")
		}
		// Second request on the (reused) connection — if the adapter handed
		// out a transport-owned slice, these bytes now change underneath us.
		post(t, base+"/echo", "text/plain", strings.Repeat("B", 512))
		<-captured
		if string(first) != bodyA {
			t.Fatalf("captured body mutated to %q after a later request — Body() returned an aliased transport buffer", string(first[:32])+"…")
		}
	}},
}
