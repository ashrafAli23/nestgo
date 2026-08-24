package conformance

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	core "github.com/ashrafAli23/nestgo/core"
)

// readLine reads one line from r with a timeout, failing t on timeout.
func readLine(t *testing.T, r *bufio.Reader, what string) string {
	t.Helper()
	type res struct {
		line string
		err  error
	}
	ch := make(chan res, 1)
	go func() {
		line, err := r.ReadString('\n')
		ch <- res{line, err}
	}()
	select {
	case got := <-ch:
		if got.err != nil {
			t.Fatalf("reading %s: %v", what, got.err)
		}
		return got.line
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out reading %s — the adapter is buffering instead of flushing per chunk", what)
		return ""
	}
}

var streamingChecks = []check{
	{"streaming/sendstream-incremental", func(t *testing.T, f Factory) {
		pr, pw := io.Pipe()
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/stream", func(c core.Context) error {
				return c.SendStream(pr)
			})
		})
		httpRes, err := http.Get(base + "/stream")
		if err != nil {
			t.Fatalf("GET /stream: %v", err)
		}
		defer httpRes.Body.Close()
		br := bufio.NewReader(httpRes.Body)

		go pw.Write([]byte("chunk-1\n"))
		if line := readLine(t, br, "first chunk"); line != "chunk-1\n" {
			t.Fatalf("first chunk = %q, want %q", line, "chunk-1\n")
		}
		go pw.Write([]byte("chunk-2\n"))
		if line := readLine(t, br, "second chunk"); line != "chunk-2\n" {
			t.Fatalf("second chunk = %q, want %q", line, "chunk-2\n")
		}
		pw.Close()
		if rest, _ := io.ReadAll(httpRes.Body); len(rest) != 0 {
			t.Errorf("unexpected trailing bytes after stream EOF: %q", rest)
		}
	}},

	{"streaming/sse-format-and-disconnect", func(t *testing.T, f Factory) {
		handlerDone := make(chan struct{})
		base, _ := newServer(t, f, nil, func(s core.Server) {
			s.GET("/events", func(c core.Context) error {
				// Capture the request context BEFORE spawning the
				// producer: touching c after the handler returns panics.
				ctx := c.RequestCtx()
				stream := core.NewSSEStream(4)
				go func() {
					defer close(stream)
					for i := 0; ; i++ {
						select {
						case <-ctx.Done():
							return
						case stream <- core.SSEEvent{Event: "tick", Data: fmt.Sprintf("%d", i)}:
							time.Sleep(50 * time.Millisecond)
						}
					}
				}()
				err := core.SSE(c, stream)
				close(handlerDone)
				return err
			})
		})
		httpRes, err := http.Get(base + "/events")
		if err != nil {
			t.Fatalf("GET /events: %v", err)
		}
		if ct := httpRes.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
			t.Errorf("Content-Type = %q, want text/event-stream", ct)
		}
		br := bufio.NewReader(httpRes.Body)
		sawData := false
		for i := 0; i < 10 && !sawData; i++ {
			line := readLine(t, br, "SSE frame")
			if strings.HasPrefix(line, "data:") {
				sawData = true
			}
		}
		if !sawData {
			t.Fatal("no data: frame within the first 10 lines — events are not being delivered live")
		}
		httpRes.Body.Close() // client disconnect
		select {
		case <-handlerDone:
		case <-time.After(5 * time.Second):
			t.Fatal("SSE handler did not terminate after client disconnect — connection/goroutine leak")
		}
	}},
}
