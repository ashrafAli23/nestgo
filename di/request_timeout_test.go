package di

import (
	"context"
	"errors"
	"testing"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

// timeoutRecordingServer records Use() middleware so the test can exercise
// the globally applied chain.
type timeoutRecordingServer struct {
	fakeServer
	mws []core.MiddlewareFunc
}

func (s *timeoutRecordingServer) Use(mw ...core.MiddlewareFunc) { s.mws = append(s.mws, mw...) }

// timeoutCtx implements only the Context surface the Timeout middleware
// touches; other methods panic via the embedded nil interface.
type timeoutCtx struct {
	core.Context
	ctx    context.Context
	status int
}

func (c *timeoutCtx) RequestCtx() context.Context       { return c.ctx }
func (c *timeoutCtx) SetRequestCtx(ctx context.Context) { c.ctx = ctx }
func (c *timeoutCtx) ResponseStatus() int               { return c.status }

// Config.RequestTimeout must be applied by NewApp as a global timeout
// middleware: a context-aware handler exceeding it gets a 504.
func TestRequestTimeoutAppliedGlobally(t *testing.T) {
	srv := &timeoutRecordingServer{}
	cfg := core.DefaultConfig()
	cfg.RequestTimeout = 20 * time.Millisecond

	app := NewApp(cfg, func(*core.Config) core.Server { return srv })
	startCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := app.Start(startCtx); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer app.Stop(context.Background())

	if len(srv.mws) == 0 {
		t.Fatal("expected NewApp to register the global RequestTimeout middleware via Use()")
	}

	compose := func(h core.HandlerFunc) core.HandlerFunc {
		for i := len(srv.mws) - 1; i >= 0; i-- {
			h = srv.mws[i](h)
		}
		return h
	}

	// A slow but context-aware handler must be cut off with a 504.
	slow := compose(func(c core.Context) error {
		select {
		case <-c.RequestCtx().Done():
			return c.RequestCtx().Err()
		case <-time.After(500 * time.Millisecond):
			return nil
		}
	})
	err := slow(&timeoutCtx{ctx: context.Background()})
	var httpErr *core.HTTPError
	if !errors.As(err, &httpErr) || httpErr.Code != 504 {
		t.Fatalf("expected 504 HTTPError from RequestTimeout, got %v", err)
	}

	// A fast handler must pass through untouched.
	fast := compose(func(c core.Context) error { return nil })
	if err := fast(&timeoutCtx{ctx: context.Background()}); err != nil {
		t.Fatalf("fast handler should succeed, got %v", err)
	}
}
