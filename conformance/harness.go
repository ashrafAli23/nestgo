package conformance

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

// Factory creates a fresh, unstarted server for one conformance check.
type Factory func(cfg *core.Config) core.Server

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("freePort: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	return port
}

// newServer builds a server via f, lets the check register routes and
// middleware via setup, starts it, waits for readiness, and returns its
// base URL. Shutdown is registered as a t.Cleanup.
func newServer(t *testing.T, f Factory, cfg *core.Config, setup func(s core.Server)) (string, core.Server) {
	t.Helper()
	if cfg == nil {
		cfg = core.DefaultConfig()
	}
	cfg.DisableLogger = true
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	srv := f(cfg)
	if setup != nil {
		setup(srv)
	}
	go func() { _ = srv.Start(addr) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not become ready on %s within 5s", addr)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return "http://" + addr, srv
}

type resp struct {
	status  int
	body    string
	headers http.Header
}

func do(t *testing.T, req *http.Request) resp {
	t.Helper()
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", req.Method, req.URL, err)
	}
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read body of %s: %v", req.URL, err)
	}
	return resp{status: r.StatusCode, body: string(b), headers: r.Header}
}

func get(t *testing.T, url string) resp {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	return do(t, req)
}

func post(t *testing.T, url, contentType, body string) resp {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", contentType)
	return do(t, req)
}
