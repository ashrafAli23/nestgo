package conformance

import (
	"strings"
	"testing"

	core "github.com/ashrafAli23/nestgo/core"
)

var routingChecks = []check{
	{"routing/method-param-query", func(t *testing.T, f Factory) {
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/users/:id", func(c core.Context) error {
				return c.JSON(200, map[string]string{
					"method": c.Method(),
					"id":     c.Param("id"),
					"q":      c.Query("q"),
				})
			})
		})
		r := get(t, base+"/users/42?q=x")
		if r.status != 200 {
			t.Fatalf("status = %d, want 200 (body: %s)", r.status, r.body)
		}
		for _, want := range []string{`"method":"GET"`, `"id":"42"`, `"q":"x"`} {
			if !strings.Contains(r.body, want) {
				t.Errorf("body %q missing %q", r.body, want)
			}
		}
	}},
}
