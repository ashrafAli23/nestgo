package bootstrap

import (
	"fmt"

	core "github.com/ashrafAli23/nestgo/core"
)

// RegisterControllers wires controllers onto router, honoring the optional
// VersionedController and PrefixedController interfaces.
//
// For header/media-type versioning, routes of versioned controllers are
// collected and mounted as ONE dispatch route per method+path: registering
// each version directly with a guard is broken (gin panics on the duplicate
// path at startup; fiber stops at the first version's guard, so later
// versions are unreachable). Misconfigurations fail with a clear error.
func RegisterControllers(router core.Router, cfg *core.Config, ctrls []core.Controller) error {
	var collector *versionCollector
	if cfg.Versioning != nil &&
		(cfg.Versioning.Strategy == core.HeaderVersioning || cfg.Versioning.Strategy == core.MediaTypeVersioning) {
		collector = newVersionCollector(*cfg.Versioning)
	}

	for _, ctrl := range ctrls {
		r := router

		if vc, ok := ctrl.(core.VersionedController); ok && cfg.Versioning != nil {
			switch cfg.Versioning.Strategy {
			case core.URIVersioning:
				r = r.Group(fmt.Sprintf("/v%s", vc.Version()))
			case core.HeaderVersioning, core.MediaTypeVersioning:
				r = collector.forVersion(vc.Version())
			}
		}

		if pc, ok := ctrl.(core.PrefixedController); ok {
			r = r.Group(pc.Prefix())
		}

		ctrl.RegisterRoutes(r)
	}

	if collector != nil {
		if err := collector.mount(router); err != nil {
			return err
		}
	}

	core.Log().Info("controllers registered", core.F("count", len(ctrls)))
	return nil
}
