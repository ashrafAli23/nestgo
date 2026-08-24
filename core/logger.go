package core

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Logger is the logging abstraction for NestGo.
// Plug in any logger (zerolog, slog, zap, logrus) by implementing this interface.
type Logger interface {
	Debug(msg string, fields ...Field)
	Info(msg string, fields ...Field)
	Warn(msg string, fields ...Field)
	Error(msg string, fields ...Field)
}

// Field is a structured log field (key-value pair).
type Field struct {
	Key   string
	Value interface{}
}

// F is a shorthand for creating a Field.
//
//	logger.Info("user created", core.F("user_id", 123), core.F("email", "a@b.com"))
func F(key string, value interface{}) Field {
	return Field{Key: key, Value: value}
}

// ─── Default Logger ─────────────────────────────────────────────────────────

// defaultLogger is a simple logger that writes to stderr.
// Replace it with your own via SetLogger().
type defaultLogger struct{}

func (l *defaultLogger) Debug(msg string, fields ...Field) {
	l.log("DEBUG", msg, fields)
}

func (l *defaultLogger) Info(msg string, fields ...Field) {
	l.log("INFO", msg, fields)
}

func (l *defaultLogger) Warn(msg string, fields ...Field) {
	l.log("WARN", msg, fields)
}

func (l *defaultLogger) Error(msg string, fields ...Field) {
	l.log("ERROR", msg, fields)
}

func (l *defaultLogger) log(level, msg string, fields []Field) {
	var b strings.Builder
	b.Grow(48 + len(msg) + 16*len(fields))
	b.WriteByte('[')
	b.WriteString(time.Now().Format("2006-01-02T15:04:05.000Z07:00"))
	b.WriteString("] ")
	b.WriteString(level)
	b.WriteByte(' ')
	b.WriteString(msg)
	for _, f := range fields {
		b.WriteByte(' ')
		b.WriteString(f.Key)
		b.WriteByte('=')
		switch v := f.Value.(type) {
		case string:
			b.WriteString(v)
		case int:
			b.WriteString(strconv.Itoa(v))
		case int64:
			b.WriteString(strconv.FormatInt(v, 10))
		case bool:
			b.WriteString(strconv.FormatBool(v))
		case time.Duration:
			b.WriteString(v.String())
		case float64:
			b.WriteString(strconv.FormatFloat(v, 'g', -1, 64))
		default:
			fmt.Fprintf(&b, "%v", v)
		}
	}
	b.WriteByte('\n')
	_, _ = os.Stderr.WriteString(b.String())
}

// ─── Global Logger ──────────────────────────────────────────────────────────

// globalLogger holds the current Logger behind an atomic pointer so that
// SetLogger and Log are safe to call concurrently (e.g. swapping the logger
// from a lifecycle hook while the server goroutines are already logging).
var globalLogger atomic.Pointer[Logger]

func init() {
	var l Logger = &defaultLogger{}
	globalLogger.Store(&l)
}

// SetLogger replaces the global logger. Safe for concurrent use — it may be
// called at any time, including after the server has started.
//
//	core.SetLogger(myZerologAdapter)
func SetLogger(l Logger) {
	if l != nil {
		globalLogger.Store(&l)
	}
}

// Log returns the global logger instance. Safe for concurrent use.
//
//	core.Log().Info("server started", core.F("addr", ":3000"))
func Log() Logger {
	return *globalLogger.Load()
}

// ─── Adapter Helpers ────────────────────────────────────────────────────────
// These let you wrap popular loggers in a few lines.

// LoggerFunc is a functional adapter for simple logging needs.
// Maps all levels to a single function.
type LoggerFunc func(level, msg string, fields []Field)

func (f LoggerFunc) Debug(msg string, fields ...Field) { f("DEBUG", msg, fields) }
func (f LoggerFunc) Info(msg string, fields ...Field)  { f("INFO", msg, fields) }
func (f LoggerFunc) Warn(msg string, fields ...Field)  { f("WARN", msg, fields) }
func (f LoggerFunc) Error(msg string, fields ...Field) { f("ERROR", msg, fields) }
