package tools

import (
	"context"
	"errors"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"it-platform/ai/internal/doctext"
	"it-platform/ai/internal/platform"
)

var staffDocuments = Tool{
	Name: "documents", Role: platform.Staff, run: runDocuments,
	About: "reads what is written inside your documents (PDF, Word, text): the newest ones, those changed today or this week, or those with a name",
	Params: []Param{
		{Name: "name", About: "part of a file name; empty for the newest"},
		{Name: "changed", About: "today or week, by when they were changed; empty otherwise"},
	},
}

const (
	maxDocuments = 5
	maxSkipped   = 5
)

type document struct {
	Name     string    `json:"name"`
	Dir      bool      `json:"dir"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// listed is the files asked about, the newest first.
func (c *call) listed(ctx context.Context) ([]document, bool) {
	var page struct {
		Files   []document `json:"files"`
		Results []document `json:"results"`
	}
	changed := strings.ToLower(c.args["changed"])
	from := time.Time{}
	zone := c.s.Zone
	if zone == nil {
		zone = time.Local
	}
	now := time.Now().In(zone)
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone)
	ask := "/api/portal/files/recent"
	switch changed {
	case "today":
		from, ask = midnight, ask+"?days=2"
	case "week":
		from, ask = midnight.AddDate(0, 0, -6), ask+"?days=7"
	}
	if name := c.args["name"]; name != "" {
		ask = "/api/portal/files/search?q=" + url.QueryEscape(name)
	}
	if !c.read(ctx, "files", ask, &page) {
		return nil, false
	}
	var found []document
	for _, f := range append(page.Files, page.Results...) {
		if !f.Dir && !f.Modified.Before(from) {
			found = append(found, f)
		}
	}
	return found, true
}

func runDocuments(ctx context.Context, c *call) error {
	if !c.allowed(ctx, "files", "fileshare-webdav") {
		return nil
	}
	files, ok := c.listed(ctx)
	if !ok {
		return nil
	}
	read, skipped, more := 0, 0, 0
	skip := func(code, name string) {
		if skipped++; skipped <= maxSkipped {
			c.add(platform.StatusInfo, code, "name", name)
		}
	}
	for _, f := range files {
		name := path.Base(f.Name)
		switch {
		case !doctext.Readable(name):
			skip("document_kind", name)
			continue
		case f.Size > doctext.MaxFileBytes:
			skip("document_big", name)
			continue
		case read == maxDocuments:
			more++
			continue
		}
		data, err := c.s.Bytes(ctx, "/api/portal/files/download?path="+url.QueryEscape(f.Name), doctext.MaxFileBytes)
		if errors.Is(err, platform.ErrTooBig) {
			skip("document_big", name)
			continue
		}
		if err != nil {
			c.failed("files", err)
			continue
		}
		blocks, err := doctext.Extract(ctx, name, data)
		switch {
		case errors.Is(err, doctext.ErrNoText):
			skip("document_scan", name)
			continue
		case err != nil:
			skip("document_damaged", name)
			continue
		}
		var all strings.Builder
		for _, b := range blocks {
			all.WriteString(b.Text + "\n")
		}
		text, code := strings.TrimSpace(all.String()), "document"
		// Said in words: from a time alone a model has answered "nothing today".
		if strings.EqualFold(c.args["changed"], "today") {
			code = "document_today"
		}
		if r := []rune(text); len(r) > doctext.Budget {
			text, code = string(r[:doctext.Budget]), "document_part"
		}
		// A file at a time, so that each gets the model's attention.
		if c.s.Digest != nil {
			if text, err = c.s.Digest(ctx, name, text); err != nil {
				if ctx.Err() != nil {
					return err
				}
				// The others are still worth reading.
				skip("document_unread", name)
				continue
			}
		} else if r := []rune(text); len(r) > doctext.Budget/maxDocuments {
			text, code = string(r[:doctext.Budget/maxDocuments]), "document_part"
		}
		read++
		c.add(platform.StatusInfo, code, "name", name, "at", c.clock(f.Modified.Format(time.RFC3339)), "text", text)
	}
	// The unreadable ones past those named are counted with the rest.
	if more += max(0, skipped-maxSkipped); more > 0 {
		c.add(platform.StatusUnknown, "document_more", "count", strconv.Itoa(more))
	}
	if read == 0 && skipped == 0 {
		c.add(platform.StatusInfo, "no_documents")
	}
	return nil
}
