package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"strings"
	"sync"
	"testing"
	"time"
)

// rtMockContext is a minimal Context implementation for unit tests.
type rtMockContext struct {
	queries    map[string]string
	reqCtx     context.Context
	jsonStatus int
	jsonBody   interface{}
	noContent  int
}

func newRTMockContext() *rtMockContext {
	return &rtMockContext{queries: map[string]string{}, reqCtx: context.Background()}
}

func (m *rtMockContext) Method() string          { return "GET" }
func (m *rtMockContext) Path() string            { return "/" }
func (m *rtMockContext) Param(key string) string { return "" }
func (m *rtMockContext) Query(key string) string { return m.queries[key] }
func (m *rtMockContext) QueryDefault(key, def string) string {
	if v := m.queries[key]; v != "" {
		return v
	}
	return def
}
func (m *rtMockContext) GetHeader(key string) string { return "" }
func (m *rtMockContext) Cookie(name string) string   { return "" }
func (m *rtMockContext) Body() ([]byte, error)       { return nil, nil }
func (m *rtMockContext) Bind(v interface{}) error {
	return errors.New("body bind should not be called")
}
func (m *rtMockContext) FormValue(key string) string { return "" }
func (m *rtMockContext) FormFile(key string) (*multipart.FileHeader, error) {
	return nil, errors.New("no file")
}
func (m *rtMockContext) ContentType() string { return "" }
func (m *rtMockContext) IsWebSocket() bool   { return false }
func (m *rtMockContext) Status(code int) Context {
	return m
}
func (m *rtMockContext) JSON(status int, data interface{}) error {
	m.jsonStatus = status
	m.jsonBody = data
	return nil
}
func (m *rtMockContext) XML(status int, data interface{}) error { return nil }
func (m *rtMockContext) String(status int, format string, values ...interface{}) error {
	return nil
}
func (m *rtMockContext) SendBytes(status int, data []byte) error { return nil }
func (m *rtMockContext) SendStream(stream io.Reader) error {
	_, err := io.Copy(io.Discard, stream)
	return err
}
func (m *rtMockContext) SendFile(filePath string) error                  { return nil }
func (m *rtMockContext) Download(filePath string, filename string) error { return nil }
func (m *rtMockContext) NoContent(status int) error {
	m.noContent = status
	return nil
}
func (m *rtMockContext) ResponseStatus() int         { return m.jsonStatus }
func (m *rtMockContext) ResponseBody() []byte        { return nil }
func (m *rtMockContext) SetHeader(key, value string) {}
func (m *rtMockContext) SetCookie(name, value string, maxAge int, path, domain string, secure, httpOnly bool) {
}
func (m *rtMockContext) Redirect(status int, url string) error { return nil }
func (m *rtMockContext) ClientIP() string                      { return "" }
func (m *rtMockContext) FullURL() string                       { return "" }
func (m *rtMockContext) Set(key string, value interface{})     {}
func (m *rtMockContext) Get(key string) interface{}            { return nil }
func (m *rtMockContext) Next() error                           { return nil }
func (m *rtMockContext) Clone() Context                        { return m }
func (m *rtMockContext) Underlying() interface{}               { return nil }
func (m *rtMockContext) RequestCtx() context.Context           { return m.reqCtx }
func (m *rtMockContext) SetRequestCtx(ctx context.Context)     { m.reqCtx = ctx }

// ─── QueryDTO reflection binding ────────────────────────────────────────────

type rtQueryDTO struct {
	Page    int      `query:"page"`
	Limit   int64    `json:"limit"`
	Active  bool     `query:"active"`
	Ratio   float64  `query:"ratio"`
	Count   uint16   `query:"count"`
	Sort    string   // no tag → lowercased field name
	Tags    []string `query:"tags"`
	Skipped string   `query:"-"`
}

func TestQueryDTOReflectionBinding(t *testing.T) {
	c := newRTMockContext()
	c.queries = map[string]string{
		"page":   "5",
		"limit":  "50",
		"active": "true",
		"ratio":  "1.5",
		"count":  "7",
		"sort":   "created_at",
		"tags":   "a,b,c",
	}

	dto, err := QueryDTO[rtQueryDTO](c)
	if err != nil {
		t.Fatalf("QueryDTO returned error: %v", err)
	}
	if dto.Page != 5 || dto.Limit != 50 || !dto.Active || dto.Ratio != 1.5 || dto.Count != 7 {
		t.Errorf("numeric/bool fields not bound: %+v", dto)
	}
	if dto.Sort != "created_at" {
		t.Errorf("lowercased-field-name fallback not bound: %q", dto.Sort)
	}
	if len(dto.Tags) != 3 || dto.Tags[0] != "a" || dto.Tags[2] != "c" {
		t.Errorf("[]string field not bound: %v", dto.Tags)
	}
}

func TestQueryDTOInvalidValue(t *testing.T) {
	c := newRTMockContext()
	c.queries["page"] = "not-a-number"

	_, err := QueryDTO[rtQueryDTO](c)
	if err == nil {
		t.Fatal("expected error for non-integer page")
	}
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.Code != 400 {
		t.Errorf("expected 400 HTTPError, got %v", err)
	}
}

func TestQueryDTOMissingParamsLeaveZeroValues(t *testing.T) {
	c := newRTMockContext()
	dto, err := QueryDTO[rtQueryDTO](c)
	if err != nil {
		t.Fatalf("QueryDTO returned error: %v", err)
	}
	if dto.Page != 0 || dto.Sort != "" || dto.Tags != nil {
		t.Errorf("expected zero values, got %+v", dto)
	}
}

// ─── Handle typed-nil result ────────────────────────────────────────────────

func TestHandle1TypedNilReturns204(t *testing.T) {
	type user struct{ Name string }

	handler := Handle1(Q("q"), func(q string) (any, error) {
		var u *user
		return u, nil // typed nil inside any
	})

	c := newRTMockContext()
	if err := handler(c); err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if c.noContent != 204 {
		t.Errorf("expected 204 NoContent for typed-nil result, got noContent=%d jsonStatus=%d",
			c.noContent, c.jsonStatus)
	}

	// Nil map and slice should behave the same.
	for _, result := range []any{map[string]int(nil), []int(nil), nil} {
		if !isNilResult(result) {
			t.Errorf("isNilResult(%#v) = false, want true", result)
		}
	}
	for _, result := range []any{&user{}, map[string]int{}, []int{}, 0, ""} {
		if isNilResult(result) {
			t.Errorf("isNilResult(%#v) = true, want false", result)
		}
	}
}

func TestHandle1NonNilReturns200(t *testing.T) {
	handler := Handle1(Q("q"), func(q string) (any, error) {
		return map[string]any{"ok": true}, nil
	})
	c := newRTMockContext()
	if err := handler(c); err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if c.jsonStatus != 200 {
		t.Errorf("expected 200, got %d", c.jsonStatus)
	}
}

// ─── SSE sanitization and context cancellation ──────────────────────────────

func TestSSEEventFormatSanitizesFields(t *testing.T) {
	e := SSEEvent{
		ID:    "1\ndata: injected",
		Event: "msg\r\nevent: fake",
		Data:  "line1\r\nline2",
	}
	got := e.Format()
	want := "id: 1data: injected\nevent: msgevent: fake\ndata: line1\ndata: line2\n\n"
	if got != want {
		t.Errorf("Format() = %q, want %q", got, want)
	}
	if strings.Contains(strings.TrimSuffix(got, "\n\n"), "\n\n") {
		t.Errorf("injected event boundary present in %q", got)
	}
}

func TestSSEReaderStopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	stream := NewSSEStream(1)
	r := &sseReader{ctx: ctx, stream: stream}

	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 512)
		for {
			if _, err := r.Read(buf); err == io.EOF {
				return
			}
		}
	}()

	stream <- SSEEvent{Data: "hello"}
	cancel() // simulate client disconnect; channel is never closed

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("sseReader.Read did not return after context cancellation")
	}
}

// ─── Error handling: errors.As + generic internal message ───────────────────

func TestDefaultErrorHandlerUnwrapsWrappedHTTPError(t *testing.T) {
	c := newRTMockContext()
	wrapped := fmt.Errorf("creating user: %w", ErrConflict("email taken"))
	DefaultErrorHandler(c, wrapped)
	if c.jsonStatus != 409 {
		t.Errorf("expected 409 for wrapped ErrConflict, got %d", c.jsonStatus)
	}
}

func TestDefaultErrorHandlerHidesInternalErrors(t *testing.T) {
	c := newRTMockContext()
	DefaultErrorHandler(c, errors.New("pq: connection refused to db-internal:5432"))
	if c.jsonStatus != 500 {
		t.Errorf("expected 500, got %d", c.jsonStatus)
	}
	body, ok := c.jsonBody.(map[string]interface{})
	if !ok {
		t.Fatalf("unexpected body type %T", c.jsonBody)
	}
	inner, _ := body["error"].(map[string]interface{})
	msg, _ := inner["message"].(string)
	if strings.Contains(msg, "connection refused") {
		t.Errorf("internal error leaked to client: %q", msg)
	}
	if msg != "Internal Server Error" {
		t.Errorf("expected generic message, got %q", msg)
	}
}

// ─── HTTPErrorFilter nil Formatter ──────────────────────────────────────────

func TestHTTPErrorFilterNilFormatterDoesNotPanic(t *testing.T) {
	f := &HTTPErrorFilter{} // zero value, Formatter nil
	c := newRTMockContext()
	err := ErrNotFound("missing")
	if !f.CanHandle(err) {
		t.Fatal("CanHandle should be true for *HTTPError")
	}
	f.Handle(c, err) // must not panic
	if c.jsonStatus != 404 {
		t.Errorf("expected default handler 404 fallback, got %d", c.jsonStatus)
	}
}

func TestHTTPErrorFilterCanHandleWrapped(t *testing.T) {
	f := &HTTPErrorFilter{}
	wrapped := fmt.Errorf("wrap: %w", ErrBadRequest("nope"))
	if !f.CanHandle(wrapped) {
		t.Error("CanHandle should unwrap wrapped *HTTPError")
	}
}

// ─── Global logger concurrency ──────────────────────────────────────────────

func TestSetLoggerLogConcurrent(t *testing.T) {
	orig := Log()
	t.Cleanup(func() { SetLogger(orig) })

	silent := LoggerFunc(func(level, msg string, fields []Field) {})
	SetLogger(silent)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				SetLogger(silent)
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				Log().Info("msg", F("i", j))
			}
		}()
	}
	wg.Wait()
}
