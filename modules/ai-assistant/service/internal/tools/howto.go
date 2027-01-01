package tools

import (
	"context"
	"embed"
	"io/fs"
	"slices"
	"strings"

	"it-platform/ai/internal/platform"
)

// How a member of staff does things in OfficeMarmot, checked against the pages they
// have. The notes in notes/ are the administrator's.
//
//go:embed howto/*.md
var howtos embed.FS

var howTo = Tool{
	Name: "howto", Role: platform.Staff, run: runHowTo,
	About:  "how you do something in OfficeMarmot itself, such as sharing a file or changing a password",
	Params: []Param{{Name: "topic", About: "what you want to do, in English", Required: true}},
}

type howNote struct {
	title, needs, text string
	// The subject says which note is meant; the keywords help.
	subject, keywords []string
	// A note about one task of a page is picked only when the question has one
	// of these words: deleting mail is not deleting a file.
	onlyWith []string
	// Said only when a feature is, or is not, there for this person.
	with, without map[string]string
}

func howNotes() ([]howNote, error) {
	files, err := fs.Glob(howtos, "howto/*.md")
	if err != nil {
		return nil, err
	}
	var all []howNote
	for _, file := range files {
		text, err := howtos.ReadFile(file)
		if err != nil {
			return nil, err
		}
		parts := strings.Split(string(text), "\n## ")
		n := howNote{with: map[string]string{}, without: map[string]string{}}
		head, body, _ := strings.Cut(parts[0], "\n\n")
		for _, l := range strings.Split(head, "\n") {
			if v, ok := strings.CutPrefix(l, "# "); ok {
				n.title = v
			} else if v, ok := strings.CutPrefix(l, "Subject:"); ok {
				n.subject = platform.Words(v)
			} else if v, ok := strings.CutPrefix(l, "Keywords:"); ok {
				n.keywords = platform.Words(v)
			} else if v, ok := strings.CutPrefix(l, "Only with:"); ok {
				n.onlyWith = platform.Words(v)
			} else if v, ok := strings.CutPrefix(l, "Needs:"); ok {
				n.needs = strings.TrimSpace(v)
			}
		}
		n.text = strings.TrimSpace(body)
		for _, part := range parts[1:] {
			heading, body, _ := strings.Cut(part, "\n")
			if id, ok := strings.CutPrefix(heading, "With: "); ok {
				n.with[id] = strings.TrimSpace(body)
			} else if id, ok := strings.CutPrefix(heading, "Without: "); ok {
				n.without[id] = strings.TrimSpace(body)
			}
		}
		all = append(all, n)
	}
	return all, nil
}

func runHowTo(ctx context.Context, c *call) error {
	notes, err := howNotes()
	if err != nil {
		return err
	}
	asked := platform.Words(c.args["topic"])
	var best howNote
	most := 0
	for _, n := range notes {
		if len(n.onlyWith) > 0 && !slices.ContainsFunc(asked, func(w string) bool { return slices.Contains(n.onlyWith, w) }) {
			continue
		}
		score := 0
		for _, w := range asked {
			switch {
			case slices.Contains(n.subject, w):
				score += 3
			case slices.Contains(n.keywords, w):
				score++
			}
		}
		if score > most {
			best, most = n, score
		}
	}
	if most == 0 {
		c.add(platform.StatusInfo, "no_howto", "topic", c.args["topic"])
		return nil
	}
	up, denied, ok := c.have(ctx)
	if !ok {
		return nil
	}
	has := func(id string) bool { return up[id] && !slices.Contains(denied, id) }
	if best.needs != "" && !has(best.needs) {
		c.add(platform.StatusProblem, "howto_off", "title", best.title, "module", featureName(best.needs))
		return nil
	}
	c.add(platform.StatusInfo, "howto", "title", best.title, "text", best.text)
	for id, text := range best.with {
		if has(id) {
			c.add(platform.StatusInfo, "howto", "title", best.title, "text", text)
		}
	}
	for id, text := range best.without {
		if !has(id) {
			c.add(platform.StatusInfo, "howto", "title", best.title, "text", text)
		}
	}
	return nil
}
