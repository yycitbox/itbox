package tools

import (
	"cmp"
	"context"
	"embed"
	"io/fs"
	"slices"
	"strings"

	"it-platform/ai/internal/platform"
)

// OfficeMarmot's own notes: how each part works and what to check when it fails.
//
//go:embed notes/*.md
var notes embed.FS

var guide = Tool{
	Name: "guide", Role: platform.Admin, run: runGuide,
	About:  "OfficeMarmot's notes on how a feature works and how to fix common faults",
	Params: []Param{{Name: "topic", About: "a feature or a problem, in English", Required: true}},
}

// Words too common to say which note is meant.
var common = []string{"the", "and", "not", "for", "how", "does", "will", "can", "cannot", "with", "why", "what", "work", "working", "start", "use", "our"}

// parse splits a note into its title, the words people use for its subject,
// and its sections, each on one line with the heading in front.
func parse(text string) (title, keywords string, sections []string) {
	for i, part := range strings.Split(text, "\n## ") {
		heading, body, _ := strings.Cut(part, "\n")
		if i == 0 {
			title = strings.TrimPrefix(heading, "# ")
			keywords = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body), "Keywords:"))
		} else {
			sections = append(sections, heading+": "+strings.Join(strings.Fields(body), " "))
		}
	}
	return title, keywords, sections
}

func runGuide(_ context.Context, c *call) error {
	var words []string
	for _, w := range platform.Words(c.args["topic"]) {
		if len(w) > 2 && !slices.Contains(common, w) {
			words = append(words, w)
		}
	}
	type scored struct {
		title        string
		sections     []string
		score, named int
	}
	var found []scored
	files, err := fs.Glob(notes, "notes/*.md")
	if err != nil {
		return err
	}
	for _, file := range files {
		text, err := notes.ReadFile(file)
		if err != nil {
			return err
		}
		title, keywords, sections := parse(string(text))
		named := platform.Words(title + " " + strings.TrimSuffix(strings.TrimPrefix(file, "notes/"), ".md"))
		body := platform.Words(strings.Join(sections, " "))
		n := scored{title: title, sections: sections, named: len(named)}
		key := append(platform.Words(keywords), named...)
		for _, w := range words {
			if slices.Contains(key, w) {
				n.score += 10
			} else if slices.Contains(body, w) {
				n.score++
			}
		}
		if n.score > 0 {
			found = append(found, n)
		}
	}
	if len(found) == 0 {
		c.add(platform.StatusUnknown, "no_note", "topic", c.args["topic"])
		return nil
	}
	slices.SortStableFunc(found, func(a, b scored) int {
		// Of two that fit as well, the shorter title is more about the words.
		return cmp.Or(b.score-a.score, a.named-b.named)
	})
	for _, section := range found[0].sections {
		c.add(platform.StatusInfo, "note", "title", found[0].title, "text", section)
	}
	var others []string
	for _, n := range found[1:min(len(found), 3)] {
		others = append(others, n.title)
	}
	if len(others) > 0 {
		c.add(platform.StatusInfo, "see_also", "names", strings.Join(others, ", "))
	}
	return nil
}
