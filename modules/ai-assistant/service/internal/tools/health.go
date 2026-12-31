package tools

import (
	"context"
	"math"
	"strconv"
	"strings"

	"it-platform/ai/internal/platform"
)

var health = Tool{
	Name: "health", Role: platform.Admin, run: runHealth,
	About: "what the health checks report now, and how disk and memory use changed over the last week",
}

func percent(v float64) string { return strconv.Itoa(int(math.Round(v))) }

// healthCheck states one of the platform's checks. One that could not be run
// is neither a fault nor fine.
func (c *call) healthCheck(h platform.Check) {
	status, code := platform.StatusProblem, "health_problem"
	switch {
	case strings.HasPrefix(h.Detail, "Couldn't check") || strings.HasPrefix(h.Detail, "Could not read"):
		status, code = platform.StatusUnknown, "health_unchecked"
	case h.Status == "ok":
		status, code = platform.StatusOK, "health_ok"
	}
	c.add(status, code, "name", h.Name, "detail", h.Detail)
}

func runHealth(ctx context.Context, c *call) error {
	var report struct {
		Checks []platform.Check `json:"checks"`
	}
	if c.read(ctx, "health report", "/api/health/report", &report) {
		passed := true
		for _, check := range report.Checks {
			if check.Status == "ok" && check.Name != "Disk space" && check.Name != "Memory" {
				continue
			}
			c.healthCheck(check)
			passed = passed && check.Status == "ok"
		}
		if passed {
			c.add(platform.StatusOK, "all_ok")
		}
	}

	var history struct {
		Samples []struct {
			Time string  `json:"t"`
			Disk float64 `json:"disk"`
			Mem  float64 `json:"mem"`
		} `json:"samples"`
	}
	if !c.read(ctx, "health history", "/api/health/history", &history) || len(history.Samples) == 0 {
		return nil
	}
	first, last := history.Samples[0], history.Samples[len(history.Samples)-1]
	disk, mem := first.Disk, first.Mem
	for _, s := range history.Samples {
		disk, mem = max(disk, s.Disk), max(mem, s.Mem)
	}
	c.add(platform.StatusInfo, "disk_over_time", "since", first.Time, "first", percent(first.Disk), "last", percent(last.Disk), "highest", percent(disk))
	c.add(platform.StatusInfo, "memory_over_time", "since", first.Time, "first", percent(first.Mem), "last", percent(last.Mem), "highest", percent(mem))
	return nil
}
