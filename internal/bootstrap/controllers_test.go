package bootstrap

import (
	"testing"

	core "github.com/ashrafAli23/nestgo/core"
)

type prefixedCtrl struct{ registered *[]string }

func (c *prefixedCtrl) Prefix() string { return "/users" }
func (c *prefixedCtrl) RegisterRoutes(r core.Router) {
	r.GET("/", func(core.Context) error { return nil })
	*c.registered = append(*c.registered, "users")
}

type versionedCtrl struct{ version string }

func (c *versionedCtrl) Version() string { return c.version }
func (c *versionedCtrl) RegisterRoutes(r core.Router) {
	r.GET("/items", func(core.Context) error { return nil })
}

func TestRegisterControllersPrefixGroup(t *testing.T) {
	srv := newFakeServer(nil)
	var reg []string
	err := RegisterControllers(srv, core.DefaultConfig(), []core.Controller{&prefixedCtrl{registered: &reg}})
	if err != nil {
		t.Fatal(err)
	}
	if len(srv.groups) != 1 || srv.groups[0].prefix != "/users" {
		t.Fatalf("expected a /users group, got %+v", srv.groups)
	}
	if len(srv.groups[0].routes) != 1 {
		t.Fatalf("route must be registered on the prefix group, got %+v", srv.groups[0].routes)
	}
}

func TestRegisterControllersURIVersioning(t *testing.T) {
	srv := newFakeServer(nil)
	cfg := core.DefaultConfig()
	cfg.Versioning = &core.VersioningConfig{Strategy: core.URIVersioning}
	if err := RegisterControllers(srv, cfg, []core.Controller{&versionedCtrl{version: "2"}}); err != nil {
		t.Fatal(err)
	}
	if len(srv.groups) != 1 || srv.groups[0].prefix != "/v2" {
		t.Fatalf("expected a /v2 group, got %+v", srv.groups)
	}
}

func TestRegisterControllersHeaderVersioningMountsOneDispatchRoute(t *testing.T) {
	srv := newFakeServer(nil)
	cfg := core.DefaultConfig()
	cfg.Versioning = &core.VersioningConfig{Strategy: core.HeaderVersioning}
	ctrls := []core.Controller{&versionedCtrl{version: "1"}, &versionedCtrl{version: "2"}}
	if err := RegisterControllers(srv, cfg, ctrls); err != nil {
		t.Fatal(err)
	}
	if len(srv.routes) != 1 || srv.routes[0].path != "/items" {
		t.Fatalf("expected one dispatch route /items on the root router, got %+v", srv.routes)
	}
}
