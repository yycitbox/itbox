// Package tools is everything the model can ask to have looked at. A tool reads
// the platform with the session of the person asking, only ever with GET, and
// returns short facts. There is no other way for the model to read anything.
package tools

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"it-platform/ai/internal/platform"
)

type Param struct {
	Name, About string
	Required    bool
}

type Tool struct {
	Name, About string // About is what the model is told
	Params      []Param
	Role        platform.Role // whose sessions may use it
	run         func(context.Context, *call) error
}

// all the tools, in the order they are offered.
var all = []Tool{
	findPerson, access, features, health, searchLog, moduleLog, whoChanged, backups, updates, servers, vpn, guide,
	staffWiki, staffFiles, staffCalendar, staffTasks, staffContacts, myFeatures, howTo,
	staffWikiPages, staffChat, staffEmail, staffMeetings, staffPhone, staffDocuments,
	staffFileSearch,
	staffMailSearch,
	staffMailNews,
}

// The model is told why a call was refused, so it can try again.
var (
	ErrUnknownTool = errors.New("no such tool")
	ErrNotAllowed  = errors.New("not allowed")
	ErrBadArgs     = errors.New("bad arguments")
)

const (
	maxChars = 1500 // of one tool's facts, worded
	maxArg   = 100
	maxValue = 600
	// The wiki's passages are what the answer is made of.
	maxPageText = 4000
	maxWiki     = 5000
)

// For is the tools a role may use.
func For(role platform.Role) []Tool {
	found := []Tool{}
	for _, t := range all {
		if t.Role == role {
			found = append(found, t)
		}
	}
	return found
}

// Run checks who is asking and what was asked, then runs one tool.
func Run(ctx context.Context, s platform.Session, name string, args map[string]string) ([]platform.Finding, error) {
	i := slices.IndexFunc(all, func(t Tool) bool { return t.Name == name })
	if i < 0 {
		return nil, fmt.Errorf("%w: %q", ErrUnknownTool, cut(name, maxArg))
	}
	t := all[i]
	if s.Role != t.Role {
		return nil, ErrNotAllowed
	}
	c := &call{s: s, args: map[string]string{}}
	for name, value := range args {
		if !slices.ContainsFunc(t.Params, func(p Param) bool { return p.Name == name }) {
			return nil, fmt.Errorf("%w: %s has no %q", ErrBadArgs, t.Name, cut(name, maxArg))
		}
		c.args[name] = cut(strings.TrimSpace(value), maxArg)
	}
	for _, p := range t.Params {
		if p.Required && c.args[p.Name] == "" {
			return nil, fmt.Errorf("%w: %s needs %s", ErrBadArgs, t.Name, p.Name)
		}
	}
	if err := t.run(ctx, c); err != nil {
		return nil, err
	}
	// A value read from the system can hold anything: it stays on its own
	// fact's line, without secrets.
	for _, f := range c.found {
		// Logs are masked hard; a person's own pages only for passwords and
		// the like.
		clean, longest := platform.Clean, maxValue
		if t.Role == platform.Staff {
			clean, longest = platform.Private, maxPageText
		}
		for k, v := range f.Params {
			f.Params[k] = cut(strings.Join(strings.Fields(clean(v)), " "), longest)
		}
	}
	budget := maxChars
	if t.Name == staffWiki.Name || t.Name == staffDocuments.Name || t.Name == staffFileSearch.Name || t.Name == staffMailSearch.Name || t.Name == staffMailNews.Name {
		budget = maxWiki
	}
	return limited(c.found, budget), nil
}

func line(f platform.Finding) int {
	return len([]rune("[" + f.Status + "] " + English(f) + "\n"))
}

// limited keeps the first facts that fit, and says how many did not.
func limited(found []platform.Finding, budget int) []platform.Finding {
	total := 0
	for _, f := range found {
		total += line(f)
	}
	if total <= budget {
		return found
	}
	const note = 80 // room for saying what was left out
	kept, total := 0, 0
	for _, f := range found {
		if total+line(f) > budget-note {
			break
		}
		total += line(f)
		kept++
	}
	var more collected
	more.add(platform.StatusUnknown, "left_out", "count", strconv.Itoa(len(found)-kept))
	return append(found[:kept:kept], more...)
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

type collected []platform.Finding

// add takes params as name, value pairs.
func (c *collected) add(status, code string, params ...string) {
	f := platform.Finding{Status: status, Code: code}
	for i := 0; i+1 < len(params); i += 2 {
		if f.Params == nil {
			f.Params = map[string]string{}
		}
		f.Params[params[i]] = params[i+1]
	}
	*c = append(*c, f)
}

// call is one run of one tool.
type call struct {
	s     platform.Session
	args  map[string]string
	found collected
}

func (c *call) add(status, code string, params ...string) {
	c.found.add(status, code, params...)
}

// failed says a part could not be read, and why in the server's log.
func (c *call) failed(part string, err error) {
	var status *platform.StatusError
	if errors.As(err, &status) && (status.Status == http.StatusUnauthorized || status.Status == http.StatusForbidden) {
		c.add(platform.StatusUnknown, "not_allowed", "part", part)
		return
	}
	// The address can hold the words searched for, which may be the
	// question's: they are not logged.
	var address *url.Error
	if errors.As(err, &address) {
		err = address.Err
	}
	log.Printf("tool: read %s: %v", part, err)
	c.add(platform.StatusUnknown, "unreadable", "part", part)
}

func (c *call) read(ctx context.Context, part, path string, into any) bool {
	if err := c.s.JSON(ctx, path, into); err != nil {
		c.failed(part, err)
		return false
	}
	return true
}

// modules is the whole catalog, the ones not installed included.
func (c *call) modules(ctx context.Context) ([]platform.Module, bool) {
	var page platform.ModulesPage
	if !c.read(ctx, "modules", "/api/modules", &page) {
		return nil, false
	}
	return page.List(), true
}

// feature is the module the model named, by id or by name. If there is none it
// says which there are.
func (c *call) feature(ctx context.Context, value string) (platform.Module, bool) {
	modules, ok := c.modules(ctx)
	if !ok {
		return platform.Module{}, false
	}
	if m, ok := findModule(modules, value); ok {
		return m, true
	}
	var installed []string
	for _, m := range modules {
		if m.Status != "not_installed" {
			installed = append(installed, m.Name)
		}
	}
	c.add(platform.StatusUnknown, "no_feature", "feature", value, "names", strings.Join(installed, ", "))
	return platform.Module{}, false
}

var bracket = regexp.MustCompile(`^(.*?) \((.*)\)$`)

// findModule takes what people call a feature: its id, its name, either half
// of "File Share (WebDAV)", or words only one feature has.
func findModule(modules []platform.Module, said string) (platform.Module, bool) {
	for _, m := range modules {
		if strings.EqualFold(said, m.ID) || strings.EqualFold(said, m.Name) {
			return m, true
		}
	}
	words := platform.Words(said)
	var found []platform.Module
	for _, m := range modules {
		if part := bracket.FindStringSubmatch(m.Name); part != nil && (strings.EqualFold(said, part[1]) || strings.EqualFold(said, part[2])) {
			return m, true
		}
		if within(words, platform.Words(m.Name+" "+m.ID)) {
			found = append(found, m)
		}
	}
	if len(found) == 1 {
		return found[0], true
	}
	return platform.Module{}, false
}

// within reports whether there are words and all of them are among all.
func within(words, all []string) bool {
	return len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !slices.Contains(all, w) })
}

// days is how far back the model asked to look.
func (c *call) days(def, max int) (int, error) {
	if c.args["days"] == "" {
		return def, nil
	}
	n, err := strconv.Atoi(c.args["days"])
	if err != nil || n < 1 || n > max {
		return 0, fmt.Errorf("%w: days is a number from 1 to %d", ErrBadArgs, max)
	}
	return n, nil
}

var fraction = regexp.MustCompile(`(\d\d:\d\d:\d\d)\.\d+`)

// seconds drops the fractions a time is stamped with: they only take room.
func seconds(at string) string { return fraction.ReplaceAllString(at, "$1") }

func since(days int) string {
	return time.Now().AddDate(0, 0, -days).Format(time.DateOnly)
}
