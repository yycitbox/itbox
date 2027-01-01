package app

// "Send me the contract": ordinary code finds the file among the ones the
// person's own session lists, and the page shows it with a Download button.
// The model never sees or chooses it.

import (
	"context"
	"log"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"it-platform/ai/internal/platform"
	"it-platform/ai/internal/tools"
)

var (
	sendStart = regexp.MustCompile(`(?i)^\s*(please |pls )?((can|could|will) you )?(please )?` +
		`((send|give|get|show|download|share) me|find( me)?|download|open)\b(.*)$`)
	fileWord = regexp.MustCompile(`(?i)\b(files?|pdf|docx|documents?|doc|spreadsheet|xlsx|contract|agreement|invoice|receipt)\b|\.(pdf|docx|txt|md|xlsx)\b`)
	// These ask for something other than the file itself.
	notTheFile = regexp.MustCompile(`(?i)\b(about|that|says?|with|which|list|summary|summari[sz]e|today|week|latest|newest|recent|new|yesterday|folder|link|message|write|draft|template|sample|example)\b`)
	fileKind   = regexp.MustCompile(`(?i)\b(pdf|docx|xlsx)\b|\.(pdf|docx|txt|md|xlsx)\b`)
)

var sendFiller = func() map[string]bool {
	filler := map[string]bool{}
	for _, w := range strings.Fields(`a an the my me our of for from in please copy file files pdf docx document documents doc spreadsheet xlsx txt md s`) {
		filler[w] = true
	}
	return filler
}()

// fileAsked reads a request for a file: the words its name should hold and,
// if said, its ending.
func fileAsked(question string) (words []string, ext string, ok bool) {
	m := sendStart.FindStringSubmatch(question)
	if m == nil {
		return nil, "", false
	}
	rest := m[len(m)-1]
	if !fileWord.MatchString(rest) || notTheFile.MatchString(rest) {
		return nil, "", false
	}
	if kind := fileKind.FindStringSubmatch(rest); kind != nil {
		ext = "." + strings.ToLower(kind[1]+kind[2])
	}
	for _, w := range platform.Words(rest) {
		if !sendFiller[w] && !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	return words, ext, len(words) > 0
}

type sentFile struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

type filesLine struct {
	Type  string     `json:"type"` // files
	Files []sentFile `json:"files"`
}

const maxSent = 5

// sendFile answers a request for a file, and says whether it did. A person
// without the Files feature is left to the usual way, which says so.
func (a *App) sendFile(ctx context.Context, session platform.Session, question string, send func(any)) bool {
	words, ext, ok := fileAsked(question)
	if !ok {
		return false
	}
	files, err := tools.Files(ctx, session)
	if err != nil {
		log.Printf("send file: %v", err)
		return false
	}
	found := tools.ByName(files, words, ext)
	if len(found) == 0 {
		// The name may say nothing, as with a scanned-in number.
		for _, h := range tools.SearchInside(ctx, session, files, strings.Join(words, " ")).Hits {
			if h.Has(words) && (ext == "" || strings.EqualFold(path.Ext(h.File.Path), ext)) {
				found = append(found, h.File)
			}
		}
	}
	line := filesLine{Type: "files", Files: []sentFile{}}
	for _, f := range found[:min(len(found), maxSent)] {
		line.Files = append(line.Files, sentFile{Path: f.Path, Name: f.Name(), Size: f.Size, Modified: f.Modified})
	}
	send(line)
	return true
}
