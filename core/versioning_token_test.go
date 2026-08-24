package core

import "testing"

type versionTestCtx struct {
	Context
	headers map[string]string
}

func (c *versionTestCtx) GetHeader(key string) string { return c.headers[key] }

func TestMediaTypeAcceptsVersion(t *testing.T) {
	cases := []struct {
		accept  string
		version string
		want    bool
	}{
		{"application/vnd.api.v1+json", "1", true},
		{"application/vnd.api.v12+json", "12", true},
		{"application/vnd.api.v12+json", "1", false},  // v1 must not match v12
		{"application/vnd.api.v10+json", "1", false},  // v1 must not match v10
		{"application/vnd.api.v1.2+json", "1", false}, // v1 must not match v1.2
		{"application/vnd.api.v2+json", "1", false},
		{"application/json, application/vnd.api.v1+json", "1", true},
		{"v1", "1", true},
		{"xv1+json", "1", false}, // token must start at a boundary
		{"", "1", false},
		{"application/vnd.api.v1+json", "", false},
	}
	for _, tc := range cases {
		if got := MediaTypeAcceptsVersion(tc.accept, tc.version); got != tc.want {
			t.Errorf("MediaTypeAcceptsVersion(%q, %q) = %v, want %v", tc.accept, tc.version, got, tc.want)
		}
	}
}

func TestVersionGuardMediaTypeExactToken(t *testing.T) {
	guard := VersionGuard(VersioningConfig{Strategy: MediaTypeVersioning}, "1")

	ctx := &versionTestCtx{headers: map[string]string{"Accept": "application/vnd.api.v12+json"}}
	allowed, err := guard.CanActivate(ctx)
	if allowed || err == nil {
		t.Fatalf("v1 guard must reject v12 request, got allowed=%v err=%v", allowed, err)
	}

	ctx = &versionTestCtx{headers: map[string]string{"Accept": "application/vnd.api.v1+json"}}
	allowed, err = guard.CanActivate(ctx)
	if !allowed || err != nil {
		t.Fatalf("v1 guard must accept v1 request, got allowed=%v err=%v", allowed, err)
	}
}
