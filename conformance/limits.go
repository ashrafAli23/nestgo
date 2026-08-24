package conformance

import (
	"strings"
	"testing"

	core "github.com/ashrafAli23/nestgo/core"
)

var limitChecks = []check{
	{"limits/body-limit-413", func(t *testing.T, f Factory) {
		cfg := core.DefaultConfig()
		cfg.BodyLimit = 1024
		base, _ := newServer(t, f, cfg, func(s core.Server) {
			s.POST("/upload", func(c core.Context) error {
				b, err := c.Body() // reading triggers limit enforcement
				if err != nil {
					return err
				}
				return c.JSON(200, map[string]int{"n": len(b)})
			})
		})
		if r := post(t, base+"/upload", "text/plain", strings.Repeat("x", 100)); r.status != 200 {
			t.Errorf("under-limit status = %d, want 200 (body: %s)", r.status, r.body)
		}
		if r := post(t, base+"/upload", "text/plain", strings.Repeat("x", 4096)); r.status != 413 {
			t.Errorf("over-limit status = %d, want 413 — Config.BodyLimit must be enforced at the transport", r.status)
		}
	}},
}
