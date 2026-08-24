package middleware

import (
	"context"
	"encoding/json"
	"io"
	"mime/multipart"

	core "github.com/ashrafAli23/nestgo/core"
)

// mockContext is a minimal in-memory core.Context for middleware unit tests.
type mockContext struct {
	method   string
	path     string
	clientIP string
	headers  map[string]string // request headers
	body     []byte

	respStatus  int
	respBody    []byte
	respHeaders map[string]string

	store map[string]interface{}
	ctx   context.Context
}

func newMockContext(method, path string) *mockContext {
	return &mockContext{
		method:      method,
		path:        path,
		clientIP:    "127.0.0.1",
		headers:     map[string]string{},
		respHeaders: map[string]string{},
		store:       map[string]interface{}{},
		ctx:         context.Background(),
	}
}

func (m *mockContext) Method() string { return m.method }
func (m *mockContext) Path() string   { return m.path }

func (m *mockContext) Param(key string) string { return "" }
func (m *mockContext) Query(key string) string { return "" }
func (m *mockContext) QueryDefault(key, defaultValue string) string {
	return defaultValue
}
func (m *mockContext) GetHeader(key string) string { return m.headers[key] }
func (m *mockContext) Cookie(name string) string   { return "" }
func (m *mockContext) Body() ([]byte, error)       { return m.body, nil }
func (m *mockContext) Bind(v interface{}) error    { return json.Unmarshal(m.body, v) }
func (m *mockContext) FormValue(key string) string { return "" }
func (m *mockContext) FormFile(key string) (*multipart.FileHeader, error) {
	return nil, nil
}
func (m *mockContext) ContentType() string { return m.headers["Content-Type"] }
func (m *mockContext) IsWebSocket() bool   { return false }

func (m *mockContext) Status(code int) core.Context {
	m.respStatus = code
	return m
}

func (m *mockContext) JSON(status int, data interface{}) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	m.respHeaders["Content-Type"] = "application/json"
	m.respStatus = status
	m.respBody = b
	return nil
}

func (m *mockContext) XML(status int, data interface{}) error { return m.JSON(status, data) }
func (m *mockContext) String(status int, format string, values ...interface{}) error {
	m.respStatus = status
	m.respBody = []byte(format)
	return nil
}

func (m *mockContext) SendBytes(status int, data []byte) error {
	m.respStatus = status
	m.respBody = append([]byte(nil), data...)
	return nil
}

func (m *mockContext) SendStream(stream io.Reader) error { return nil }
func (m *mockContext) SendFile(filePath string) error    { return nil }
func (m *mockContext) Download(filePath, filename string) error {
	return nil
}
func (m *mockContext) NoContent(status int) error {
	m.respStatus = status
	m.respBody = nil
	return nil
}

func (m *mockContext) ResponseStatus() int  { return m.respStatus }
func (m *mockContext) ResponseBody() []byte { return m.respBody }
func (m *mockContext) SetHeader(key, value string) {
	m.respHeaders[key] = value
}
func (m *mockContext) SetCookie(name, value string, maxAge int, path, domain string, secure, httpOnly bool) {
}
func (m *mockContext) Redirect(status int, url string) error { return nil }

func (m *mockContext) ClientIP() string { return m.clientIP }
func (m *mockContext) FullURL() string  { return m.path }

func (m *mockContext) Set(key string, value interface{}) { m.store[key] = value }
func (m *mockContext) Get(key string) interface{}        { return m.store[key] }

func (m *mockContext) Next() error { return nil }

func (m *mockContext) Clone() core.Context { clone := *m; return &clone }

func (m *mockContext) Underlying() interface{} { return nil }

func (m *mockContext) RequestCtx() context.Context       { return m.ctx }
func (m *mockContext) SetRequestCtx(ctx context.Context) { m.ctx = ctx }

// ResponseHeader implements core.ResponseHeaderReader so tests can exercise
// Content-Type capture in the idempotency middleware.
func (m *mockContext) ResponseHeader(key string) string { return m.respHeaders[key] }

var _ core.Context = (*mockContext)(nil)
var _ core.ResponseHeaderReader = (*mockContext)(nil)
