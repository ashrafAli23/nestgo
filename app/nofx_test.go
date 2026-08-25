package app_test

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// The app package's promise: fx is never linked into a binary that does not
// import di. Guard it at the dependency-graph level.
func TestAppDoesNotDependOnFx(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").CombinedOutput()
	if errors.Is(err, exec.ErrNotFound) {
		t.Skip("go binary not on PATH")
	}
	if err != nil {
		t.Fatalf("go list failed: %v\n%s", err, out)
	}
	for _, dep := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.HasPrefix(dep, "go.uber.org/fx") || strings.HasPrefix(dep, "go.uber.org/dig") {
			t.Fatalf("app must not depend on fx, but the dependency graph contains %s", dep)
		}
	}
}
