package conformance

import (
	"context"
	"net/http"
	"testing"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

var lifecycleChecks = []check{
	{"lifecycle/shutdown-drains-inflight", func(t *testing.T, f Factory) {
		base, srv := newServer(t, f, nil, func(s core.Server) {
			s.GET("/slow", func(c core.Context) error {
				time.Sleep(400 * time.Millisecond)
				return c.String(200, "finished")
			})
		})
		type result struct {
			status int
			err    error
		}
		res := make(chan result, 1)
		go func() {
			// Raw client: t.Fatalf is not allowed off the test goroutine.
			r, err := http.Get(base + "/slow")
			if err != nil {
				res <- result{0, err}
				return
			}
			r.Body.Close()
			res <- result{r.StatusCode, nil}
		}()
		time.Sleep(100 * time.Millisecond) // let the request reach the handler
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			t.Fatalf("Shutdown returned %v, want nil (graceful drain)", err)
		}
		select {
		case got := <-res:
			if got.err != nil {
				t.Fatalf("in-flight request failed during shutdown: %v — Shutdown must drain, not drop", got.err)
			}
			if got.status != 200 {
				t.Fatalf("in-flight request status = %d, want 200", got.status)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("in-flight request never completed")
		}
	}},
}
