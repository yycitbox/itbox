package tools

import (
	"context"
	"strings"

	"it-platform/ai/internal/platform"
)

var features = Tool{
	Name: "features", Role: platform.Admin, run: runFeatures,
	About:  "each installed feature: running or not, version, which server",
	Params: []Param{{Name: "feature", About: "id or name of one feature; empty for all"}},
}

// state adds how one installed feature stands.
func (c *call) state(m platform.Module) {
	if m.Offline {
		c.add(platform.StatusProblem, "server_unreachable", "module", m.Name, "server", m.Server)
		return
	}
	status := platform.StatusOK
	if m.Status != "running" {
		status = platform.StatusProblem
	}
	code, params := "feature", []string{"module", m.Name, "status", m.Status, "version", m.Version}
	if m.Server != "" {
		code, params = "feature_on_server", append(params, "server", m.Server)
	}
	c.add(status, code, params...)
}

func runFeatures(ctx context.Context, c *call) error {
	if wanted := c.args["feature"]; wanted != "" {
		m, ok := c.feature(ctx, wanted)
		switch {
		case !ok:
		case m.Status == "not_installed":
			c.add(platform.StatusInfo, "not_installed", "module", m.Name)
		default:
			c.state(m)
		}
		return nil
	}
	modules, ok := c.modules(ctx)
	if !ok {
		return nil
	}
	var missing []string
	for _, m := range modules {
		if m.Status == "not_installed" {
			missing = append(missing, m.Name)
		} else {
			c.state(m)
		}
	}
	if len(missing) > 0 {
		c.add(platform.StatusInfo, "not_installed_list", "names", strings.Join(missing, ", "))
	}
	return nil
}
