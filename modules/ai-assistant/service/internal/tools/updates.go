package tools

import (
	"context"

	"it-platform/ai/internal/platform"
)

var updates = Tool{
	Name: "updates", Role: platform.Admin, run: runUpdates,
	About: "whether a newer OfficeMarmot or newer feature versions exist",
}

func runUpdates(ctx context.Context, c *call) error {
	var p platform.Update
	readPlatform := c.read(ctx, "platform version", "/api/platform/update", &p)
	if readPlatform {
		switch {
		case p.Latest == "": // the release check got no answer
			c.add(platform.StatusUnknown, "platform_unknown", "current", p.Current)
		case p.Available:
			c.add(platform.StatusProblem, "platform_update", "current", p.Current, "latest", p.Latest)
		default:
			c.add(platform.StatusOK, "platform_current", "current", p.Current)
		}
	}
	modules, ok := c.modules(ctx)
	if !ok {
		return nil
	}
	newer := 0
	for _, m := range modules {
		if m.Latest != "" && m.Status != "not_installed" {
			c.add(platform.StatusProblem, "module_update", "module", m.Name, "latest", m.Latest)
			newer++
		}
	}
	if newer == 0 {
		c.add(platform.StatusUnknown, "modules_current")
	}
	return nil
}
