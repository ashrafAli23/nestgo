// Package conformance is a reusable behavioral test suite for NestGo
// adapters. An adapter passes the suite if and only if it implements the
// NestGo core contract. Run it from an adapter's tests:
//
//	func TestConformance(t *testing.T) {
//	    conformance.Run(t, func(cfg *core.Config) core.Server {
//	        return myadapter.New(cfg)
//	    })
//	}
package conformance

import (
	"testing"

	core "github.com/ashrafAli23/nestgo/core"
)

// silentLogger discards framework logs so a conformance run's output is
// only the test result. Config.DisableLogger keeps its documented meaning
// (the engine's request logger); this covers core.Log() calls.
type silentLogger struct{}

func (silentLogger) Debug(string, ...core.Field) {}
func (silentLogger) Info(string, ...core.Field)  {}
func (silentLogger) Warn(string, ...core.Field)  {}
func (silentLogger) Error(string, ...core.Field) {}

type check struct {
	name string
	fn   func(t *testing.T, f Factory)
}

// Options tunes a conformance run for one adapter.
type Options struct {
	// Skip maps a check name to the reason it is skipped for this
	// adapter. Use only for genuine platform gaps, never to hide bugs.
	Skip map[string]string
}

// Run executes the full conformance suite against servers produced by f.
// Each check runs as a named subtest with a fresh server.
func Run(t *testing.T, f Factory, opts ...Options) {
	var o Options
	if len(opts) > 0 {
		o = opts[0]
	}
	prev := core.Log()
	core.SetLogger(silentLogger{})
	t.Cleanup(func() { core.SetLogger(prev) })
	for _, c := range allChecks() {
		c := c
		t.Run(c.name, func(t *testing.T) {
			if reason, ok := o.Skip[c.name]; ok {
				t.Skipf("skipped for this adapter: %s", reason)
			}
			c.fn(t, f)
		})
	}
}

func allChecks() []check {
	var all []check
	all = append(all, routingChecks...)
	all = append(all, requestChecks...)
	all = append(all, responseChecks...)
	all = append(all, middlewareChecks...)
	all = append(all, errorChecks...)
	all = append(all, contextChecks...)
	all = append(all, streamingChecks...)
	all = append(all, limitChecks...)
	all = append(all, lifecycleChecks...)
	return all
}
