package conformance

import (
	"strings"
	"testing"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

var responseChecks = []check{
	{"response/string-verbatim-without-args", func(t *testing.T, f Factory) {
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/pct", func(c core.Context) error {
				return c.String(200, "Sale: 50% off")
			})
		})
		if r := get(t, base+"/pct"); r.body != "Sale: 50% off" {
			t.Errorf("body = %q, want %q (String without varargs must not run Sprintf)", r.body, "Sale: 50% off")
		}
	}},

	{"response/sendbytes-default-content-type", func(t *testing.T, f Factory) {
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/raw", func(c core.Context) error {
				return c.SendBytes(200, []byte{0x01, 0x02, 0x03})
			})
		})
		r := get(t, base+"/raw")
		if ct := r.headers.Get("Content-Type"); !strings.HasPrefix(ct, "application/octet-stream") {
			t.Errorf("Content-Type = %q, want application/octet-stream", ct)
		}
	}},

	{"response/no-content-204", func(t *testing.T, f Factory) {
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/nc", func(c core.Context) error { return c.NoContent(204) })
		})
		r := get(t, base+"/nc")
		if r.status != 204 || r.body != "" {
			t.Errorf("got status=%d body=%q, want 204 with empty body", r.status, r.body)
		}
	}},

	{"response/post-handler-header-mutation", func(t *testing.T, f Factory) {
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.Use(func(next core.HandlerFunc) core.HandlerFunc {
				return func(c core.Context) error {
					err := next(c)
					c.SetHeader("X-Post-Handler", "yes")
					return err
				}
			})
			s.GET("/x", func(c core.Context) error {
				return c.JSON(200, map[string]int{"ok": 1})
			})
		})
		r := get(t, base+"/x")
		if got := r.headers.Get("X-Post-Handler"); got != "yes" {
			t.Fatalf("X-Post-Handler = %q, want %q — headers set after next() must reach the client", got, "yes")
		}
	}},

	{"response/response-body-stable-copy", func(t *testing.T, f Factory) {
		captured := make(chan []byte, 2)
		const bodyA = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.Use(func(next core.HandlerFunc) core.HandlerFunc {
				return func(c core.Context) error {
					err := next(c)
					captured <- c.ResponseBody()
					return err
				}
			})
			s.GET("/a", func(c core.Context) error { return c.String(200, bodyA) })
			s.GET("/b", func(c core.Context) error {
				return c.String(200, strings.Repeat("B", len(bodyA)))
			})
		})
		get(t, base+"/a")
		var first []byte
		select {
		case first = <-captured:
		case <-time.After(2 * time.Second):
			t.Fatal("middleware never captured ResponseBody")
		}
		if string(first) != bodyA {
			t.Fatalf("ResponseBody = %q, want %q", string(first), bodyA)
		}
		get(t, base+"/b")
		<-captured
		if string(first) != bodyA {
			t.Fatalf("captured ResponseBody mutated after a later request — adapter returned an aliased buffer (the exact bug behind the idempotency cache leak)")
		}
	}},
}
