package tools

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"it-platform/ai/internal/platform"
)

const maxLogLines = 30

// Docker stamps every line and names its container, and the program often
// stamps it again: one time is enough.
var stamped = regexp.MustCompile(`^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.\d+)?Z \[[^\]]*\] (?:\d{4}/\d\d/\d\d \d\d:\d\d:\d\d )?`)

var moduleLog = Tool{
	Name: "module_log", Role: platform.Admin, run: runModuleLog,
	About: "the last lines a feature itself wrote",
	Params: []Param{
		{Name: "feature", About: "id or name of a feature, or \"platform\"", Required: true},
		{Name: "contains", About: "only lines containing this text"},
	},
}

func runModuleLog(ctx context.Context, c *call) error {
	id := "platform"
	if wanted := c.args["feature"]; !strings.EqualFold(wanted, id) {
		m, ok := c.feature(ctx, wanted)
		if !ok {
			return nil
		}
		if m.Status == "not_installed" {
			c.add(platform.StatusInfo, "not_installed", "module", m.Name)
			return nil
		}
		id = m.ID
	}
	text, err := c.s.Text(ctx, "/api/modules/"+id+"/logs?lines=200")
	if err != nil {
		c.failed("feature log", err)
		return nil
	}
	var lines []string
	contains := strings.ToLower(c.args["contains"])
	for _, l := range strings.Split(text, "\n") {
		if l = stamped.ReplaceAllString(strings.TrimSpace(l), "${1}Z "); l != "" && strings.Contains(strings.ToLower(l), contains) {
			lines = append(lines, l)
		}
	}
	// The newest lines matter, so the cut is made here, from the end: the
	// limit on every tool's facts would keep the oldest.
	var newest collected
	total := 0
	for i := len(lines) - 1; i >= 0 && len(newest) < maxLogLines; i-- {
		var one collected
		one.add(platform.StatusInfo, "module_line", "line", logText(lines[i]))
		if total += line(one[0]); total > maxChars-100 {
			break
		}
		newest = append(newest, one[0])
	}
	if earlier := len(lines) - len(newest); earlier > 0 {
		c.add(platform.StatusInfo, "earlier_lines", "count", strconv.Itoa(earlier))
	}
	slices.Reverse(newest)
	c.found = append(c.found, newest...)
	if len(lines) == 0 {
		c.add(platform.StatusInfo, "no_log_lines", "looked", "the last 200 lines")
	}
	return nil
}
