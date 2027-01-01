package app

// "Make a wiki page called …": a card with the title, the place and the text,
// all to be corrected. Nothing is written until the person presses Create, and
// that is the Wiki's own route with their own session.

import (
	"context"
	"regexp"
	"strings"
	"unicode"
)

type wikiPage struct {
	Title string `json:"title"`
	Under string `json:"under,omitempty"` // the page it goes below
	Text  string `json:"text,omitempty"`
	About string `json:"-"` // what to draft the text about
}

var (
	pageStart = regexp.MustCompile(`(?i)^\s*(please |pls )?((can|could|will) you )?(please )?(make|create|write|add|start|draft)( me)?( a| an| the)?( new)? (wiki ?page\b|page (in|on|to) (the |our )?wiki\b)(.*)$`)
	pageTitle = regexp.MustCompile(`(?i)\b(called|named|titled|name it|call it|title it|with the title)\s+`)
	pageUnder = regexp.MustCompile(`(?i)\bunder\s+(the\s+)?`)
	pageAbout = regexp.MustCompile(`(?i)\b(about|explaining|on how to)\s+`)
	pageSays  = regexp.MustCompile(`(?i)\b(that says|saying|with the text|with this text)\s*:?\s+(.+)$`)
	pagePut   = regexp.MustCompile(`(?i)\b(put|write|add)\s+(.+?)\s+(to|in|into|on|inside) it\b`)
	// Where a title or a place ends.
	partEnd = regexp.MustCompile(`(?i)\s+(and|with|that says|saying|under|about|called|named|titled|name it|call it|title it|in the wiki)\b|[,;:]|\.\s|\s+(in|on|to) the wiki\b`)
)

// after is what follows marker, as far as the next part of the sentence.
func after(marker *regexp.Regexp, text string) string {
	at := marker.FindStringIndex(text)
	if at == nil {
		return ""
	}
	rest := text[at[1]:]
	if end := partEnd.FindStringIndex(rest); end != nil {
		rest = rest[:end[0]]
	}
	return strings.Trim(rest, ` "'“”.?!`)
}

func capital(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// pageAsked reads a request for a new wiki page.
func pageAsked(question string) (wikiPage, bool) {
	m := pageStart.FindStringSubmatch(question)
	if m == nil {
		return wikiPage{}, false
	}
	rest := m[len(m)-1]
	var page wikiPage
	// The text is taken out first, so that its words name nothing.
	if said := pageSays.FindStringSubmatchIndex(rest); said != nil {
		page.Text, rest = strings.Trim(rest[said[4]:said[5]], ` "'“”`), rest[:said[0]]
	} else if put := pagePut.FindStringSubmatchIndex(rest); put != nil {
		page.Text, rest = strings.Trim(rest[put[4]:put[5]], ` "'“”`), rest[:put[0]]
	}
	page.Title = capital(cut(after(pageTitle, rest), 200))
	page.Under = cut(after(pageUnder, rest), 100)
	if at := pageAbout.FindStringIndex(rest); at != nil && page.Text == "" {
		page.About = strings.Trim(rest[at[1]:], ` "'“”.?!`)
		if page.Title == "" {
			page.Title = capital(cut(page.About, 200))
		}
	}
	return page, true
}

const draftPrompt = `Write the text of a short wiki page for a company, as the request asks. ` +
	`Plain text in short paragraphs, without the title. Do not invent names, numbers, dates or rules: ` +
	`where a fact is needed, write [fill in].`

func (a *App) draft(ctx context.Context, tag, request string) (string, error) {
	text, err := a.generate(ctx, tag, []message{{"system", draftPrompt}, {"user", request}}, 500)
	return strings.TrimSpace(text), err
}
