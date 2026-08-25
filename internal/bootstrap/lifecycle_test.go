package bootstrap

import (
	"context"
	"errors"
	"testing"

	core "github.com/ashrafAli23/nestgo/core"
)

type recHook struct {
	name    string
	log     *[]string
	initErr error
	destErr error
}

func (h *recHook) OnModuleInit(context.Context) error {
	*h.log = append(*h.log, "init:"+h.name)
	return h.initErr
}

func (h *recHook) OnModuleDestroy(context.Context) error {
	*h.log = append(*h.log, "destroy:"+h.name)
	return h.destErr
}

type initOnly struct{ log *[]string }

func (h *initOnly) OnModuleInit(context.Context) error {
	*h.log = append(*h.log, "init:only")
	return nil
}

func TestLifecycleOfClassifies(t *testing.T) {
	var log []string
	both := &recHook{name: "both", log: &log}
	only := &initOnly{log: &log}
	inits, destroys := LifecycleOf(both, only, "not a hook", 42)
	if len(inits) != 2 || len(destroys) != 1 {
		t.Fatalf("got %d inits, %d destroys; want 2 and 1", len(inits), len(destroys))
	}
	if inits[0] != core.OnModuleInit(both) || inits[1] != core.OnModuleInit(only) {
		t.Fatal("init order must follow registration order")
	}
}

func TestRunInitStopsAtFirstError(t *testing.T) {
	var log []string
	boom := errors.New("boom")
	hooks := []core.OnModuleInit{
		&recHook{name: "a", log: &log},
		&recHook{name: "b", log: &log, initErr: boom},
		&recHook{name: "c", log: &log},
	}
	err := RunInit(context.Background(), hooks)
	if !errors.Is(err, boom) {
		t.Fatalf("RunInit error = %v, want boom", err)
	}
	if len(log) != 2 || log[1] != "init:b" {
		t.Fatalf("hooks after the failure must not run; log = %v", log)
	}
}

func TestRunDestroyContinuesPastErrors(t *testing.T) {
	var log []string
	hooks := []core.OnModuleDestroy{
		&recHook{name: "a", log: &log, destErr: errors.New("ignored")},
		&recHook{name: "b", log: &log},
	}
	RunDestroy(context.Background(), hooks)
	if len(log) != 2 || log[0] != "destroy:a" || log[1] != "destroy:b" {
		t.Fatalf("every destroy hook must run; log = %v", log)
	}
}
