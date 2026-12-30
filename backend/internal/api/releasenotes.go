package api

// What a release changes, from the CHANGELOG.md in the repository at that
// release's tag: the running install doesn't have the newer file yet.

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"it-platform/backend/internal/syslog"
)

type ReleaseSection struct {
	Title string   `json:"title" doc:"Core or a module's name"`
	Items []string `json:"items"`
}

type ReleaseNotes struct {
	Version  string           `json:"version"`
	Sections []ReleaseSection `json:"sections"`
}

// parseChangelog reads "## version", "### title" and "- item" lines. An
// indented line continues the item above it; everything else is ignored.
func parseChangelog(text string) []ReleaseNotes {
	var out []ReleaseNotes
	inComment, inItem := false, false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, " \t\r")
		if inComment || strings.HasPrefix(line, "<!--") {
			inComment, inItem = !strings.Contains(line, "-->"), false
			continue
		}
		if v, ok := strings.CutPrefix(line, "## "); ok {
			out = append(out, ReleaseNotes{Version: strings.TrimSpace(v)})
			inItem = false
			continue
		}
		if len(out) == 0 {
			continue
		}
		release := &out[len(out)-1]
		if title, ok := strings.CutPrefix(line, "### "); ok {
			release.Sections = append(release.Sections, ReleaseSection{Title: strings.TrimSpace(title)})
			inItem = false
			continue
		}
		if len(release.Sections) == 0 {
			continue
		}
		section := &release.Sections[len(release.Sections)-1]
		if item, ok := strings.CutPrefix(line, "- "); ok {
			section.Items = append(section.Items, strings.TrimSpace(item))
			inItem = true
		} else if inItem && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			section.Items[len(section.Items)-1] += " " + strings.TrimSpace(line)
		} else {
			inItem = false
		}
	}
	return out
}

func fetchChangelog(ctx context.Context, url string) ([]ReleaseNotes, error) {
	// The answer is kept for everyone, so one browser giving up must not spoil it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release notes answered %d", resp.StatusCode)
	}
	data, err := io.ReadAll(http.MaxBytesReader(nil, resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return parseChangelog(string(data)), nil
}

type fetchedNotes struct {
	all []ReleaseNotes
	at  time.Time
}

// releaseNotes lists what an update would bring: every release after current up
// to latest. With nothing newer it is the running release's own notes. No notes
// is an empty list, never an error: they must not get in the way of updating.
func (s *Server) releaseNotes(ctx context.Context, current, latest string) []ReleaseNotes {
	behind := latest != "" && newerVersion(latest, current)
	tag := current
	if behind {
		tag = latest
	}
	url := os.Getenv("UPDATE_CHANGELOG_URL")
	if url == "" {
		if s.UpdateRepo == "" {
			return []ReleaseNotes{}
		}
		url = "https://raw.githubusercontent.com/" + s.UpdateRepo + "/v" + tag + "/CHANGELOG.md"
	}

	s.notesMu.Lock()
	defer s.notesMu.Unlock()
	got, ok := s.notes[tag]
	keep := latestKeptFor
	if got.all == nil {
		keep = time.Minute // try again soon
	}
	if !ok || time.Since(got.at) >= keep {
		all, err := fetchChangelog(ctx, url)
		if err != nil {
			syslog.Warn("platform", "Couldn't read the release notes: %v", err)
		}
		// Failures are kept too: the page asks every few seconds during an update.
		got = fetchedNotes{all: all, at: time.Now()}
		if s.notes == nil {
			s.notes = map[string]fetchedNotes{}
		}
		s.notes[tag] = got
	}

	out := []ReleaseNotes{}
	for _, n := range got.all {
		wanted := n.Version == current
		if behind {
			wanted = newerVersion(n.Version, current) && !newerVersion(n.Version, latest)
		}
		if wanted && len(n.Sections) > 0 {
			out = append(out, n)
		}
	}
	return out
}
