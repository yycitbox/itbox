package tools

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"it-platform/ai/internal/platform"
)

const maxLogLine = 200

var searchLog = Tool{
	Name: "search_log", Role: platform.Admin, run: runSearchLog,
	About: "lines of the system log, newest first",
	Params: []Param{
		{Name: "feature", About: "only this feature's lines; \"platform\" for OfficeMarmot itself"},
		{Name: "words", About: "only lines containing this text"},
		{Name: "days", About: "how far back, 1 to 30; 7 if empty"},
		{Name: "level", About: "warn (warnings and errors, the default), error, or all"},
	},
}

// logText is a log line made safe before it is cut: a cut secret would no
// longer look like one.
func logText(s string) string { return cut(platform.Clean(s), maxLogLine) }

func runSearchLog(ctx context.Context, c *call) error {
	days, err := c.days(7, 30)
	if err != nil {
		return err
	}
	q := url.Values{"limit": {"100"}, "from": {since(days)}}
	switch level := c.args["level"]; level {
	case "", "warn":
		q.Set("level", "warn")
	case "error":
		q.Set("level", "error")
	case "all":
	default:
		return fmt.Errorf("%w: level is warn, error or all", ErrBadArgs)
	}
	words := c.args["words"]
	looked := map[string]string{"": "warnings and errors only", "warn": "warnings and errors only", "error": "errors only", "all": "every level"}
	total, fetched := 0, 0
	read := func(source, search string) ([]platform.LogLine, bool) {
		if source != "" {
			q.Set("source", source)
		}
		if search != "" {
			q.Set("search", search)
		}
		var page struct {
			Entries []platform.LogLine `json:"entries"`
			Total   int                `json:"total"`
		}
		ok := c.read(ctx, "system log", "/api/system-log?"+q.Encode(), &page)
		total, fetched = total+page.Total, fetched+len(page.Entries)
		return page.Entries, ok
	}

	var lines []platform.LogLine
	var ok bool
	switch wanted := c.args["feature"]; {
	case wanted == "" || strings.EqualFold(wanted, "platform"):
		lines, ok = read(strings.ToLower(wanted), words)
	default:
		m, found := c.feature(ctx, wanted)
		if !found {
			return nil
		}
		if lines, ok = read(m.ID, words); !ok {
			return nil
		}
		// OfficeMarmot writes a feature's crashes under its own name.
		var crashes []platform.LogLine
		crashes, ok = read("platform", m.Name)
		for _, l := range crashes {
			if strings.HasPrefix(l.Message, m.Name+":") && strings.Contains(strings.ToLower(l.Message), strings.ToLower(words)) {
				lines = append(lines, l)
			}
		}
		slices.SortStableFunc(lines, func(a, b platform.LogLine) int { return strings.Compare(b.At, a.At) })
	}
	// First, so the limit never drops it: what wasn't read can't be ruled out.
	if total > fetched {
		c.add(platform.StatusUnknown, "only_newest_lines", "count", strconv.Itoa(fetched), "total", strconv.Itoa(total))
	}
	for _, l := range lines {
		c.add(platform.StatusInfo, "log_line", "at", seconds(l.At), "source", l.Source, "message", logText(l.Message))
	}
	if ok && len(lines) == 0 {
		c.add(platform.StatusInfo, "no_log_lines", "looked", looked[c.args["level"]]+", last "+strconv.Itoa(days)+" days")
	}
	return nil
}
