package core

import (
	"context"
	"io"
	"strconv"
	"strings"
)

// SSEEvent represents a Server-Sent Event.
type SSEEvent struct {
	// Event is the event type (optional). Maps to the "event:" field.
	Event string
	// Data is the event payload. Maps to the "data:" field.
	Data string
	// ID is the event ID (optional). Maps to the "id:" field.
	ID string
	// Retry is the reconnection time in milliseconds (optional). Maps to the "retry:" field.
	Retry int
}

// sseFieldSanitizer strips newlines from single-line SSE fields (id/event)
// so user-derived values cannot inject additional SSE fields or events.
var sseFieldSanitizer = strings.NewReplacer("\n", "", "\r", "")

// Format returns the SSE-formatted string for this event.
//
// Fields are sanitized per the SSE spec: newlines are stripped from ID and
// Event (preventing field injection), carriage returns are removed from Data,
// and multi-line Data is emitted as one "data:" line per line.
func (e SSEEvent) Format() string {
	var b strings.Builder
	if e.ID != "" {
		b.WriteString("id: ")
		b.WriteString(sseFieldSanitizer.Replace(e.ID))
		b.WriteByte('\n')
	}
	if e.Event != "" {
		b.WriteString("event: ")
		b.WriteString(sseFieldSanitizer.Replace(e.Event))
		b.WriteByte('\n')
	}
	if e.Retry > 0 {
		b.WriteString("retry: ")
		b.WriteString(strconv.Itoa(e.Retry))
		b.WriteByte('\n')
	}
	data := strings.ReplaceAll(e.Data, "\r", "")
	for _, line := range strings.Split(data, "\n") {
		b.WriteString("data: ")
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	return b.String()
}

// SSEStream represents a channel-based SSE stream.
// Create one, start a goroutine to send events, then pass it to SSE().
// Close the channel when done.
type SSEStream chan SSEEvent

// NewSSEStream creates a new SSE stream with the given buffer size.
func NewSSEStream(bufferSize int) SSEStream {
	return make(SSEStream, bufferSize)
}

// sseReader adapts an SSEStream to io.Reader for use with SendStream.
//
// Each Read returns at most one whole formatted event (when it fits in p),
// so adapters that flush after every write deliver events in real time.
// Read observes ctx so a client disconnect terminates the stream instead of
// blocking forever on the channel.
type sseReader struct {
	ctx    context.Context
	stream SSEStream
	buf    []byte
}

func (r *sseReader) Read(p []byte) (n int, err error) {
	// Drain buffer first (an event larger than p spans multiple reads).
	if len(r.buf) > 0 {
		n = copy(p, r.buf)
		r.buf = r.buf[n:]
		return n, nil
	}

	// Read next event from channel, aborting when the request context is
	// canceled (client disconnect, server shutdown, timeout).
	var event SSEEvent
	var ok bool
	if r.ctx == nil {
		event, ok = <-r.stream
	} else {
		select {
		case <-r.ctx.Done():
			return 0, io.EOF
		case event, ok = <-r.stream:
		}
	}
	if !ok {
		return 0, io.EOF
	}

	data := []byte(event.Format())
	n = copy(p, data)
	if n < len(data) {
		r.buf = data[n:]
	}
	return n, nil
}

// SSE sets up Server-Sent Events headers and streams events from the channel.
// The function blocks until the channel is closed or the client disconnects
// (the request context is canceled).
//
// Producers should also select on the request context so they stop instead of
// blocking on a full channel after the client goes away:
//
//	func (ctrl *Controller) Events(c core.Context) error {
//	    ctx := c.RequestCtx()
//	    stream := core.NewSSEStream(10)
//	    go func() {
//	        defer close(stream)
//	        for i := 0; i < 5; i++ {
//	            select {
//	            case stream <- core.SSEEvent{
//	                Event: "message",
//	                Data:  fmt.Sprintf(`{"count": %d}`, i),
//	                ID:    fmt.Sprintf("%d", i),
//	            }:
//	            case <-ctx.Done():
//	                return
//	            }
//	            time.Sleep(time.Second)
//	        }
//	    }()
//	    return core.SSE(c, stream)
//	}
func SSE(c Context, stream SSEStream) error {
	c.SetHeader("Content-Type", "text/event-stream")
	c.SetHeader("Cache-Control", "no-cache")
	c.SetHeader("Connection", "keep-alive")
	c.SetHeader("X-Accel-Buffering", "no")

	reader := &sseReader{ctx: c.RequestCtx(), stream: stream}
	return c.SendStream(reader)
}
