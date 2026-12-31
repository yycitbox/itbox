package app

import (
	"context"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"it-platform/ai/internal/dbx"
	"it-platform/ai/internal/platform"
	"it-platform/ai/internal/think"
	"it-platform/ai/internal/tools"
)

// A member of staff asks, and watches the assistant look through what they may
// see. There is no checkup first: those read the administrator's pages.

// A question about how something is done.
var howWords = regexp.MustCompile(`(?i)\bhow (can|do|to|should|would)\b|\bcan i\b|\bcan you (delete|remove|erase)\b|\bpuedes (borrar|eliminar)\b|\bpeux-tu (supprimer|effacer)\b|(حذف|پاک) کن|\bis there a way\b|cómo|^\s*¿?como\b|^\s*comment\b|چطور|چگونه`)

// A question about the calendar in days gone by.
var pastWords = regexp.MustCompile(`(?i)\b(yesterday|last (week|month))\b.*\b(calendar|meeting|meetings|event|events|appointment|appointments)\b|\b(calendar|meeting|meetings|event|events|appointment|appointments)\b.*\b(yesterday|last (week|month))\b`)

// offered is the card for a contact, event or task the message asks for.
type offered struct {
	Type    string `json:"type"` // offer
	Contact any    `json:"contact,omitempty"`
	Plan    any    `json:"plan,omitempty"`
	Request string `json:"request"`
}

func (a *App) staffThink(w http.ResponseWriter, r *http.Request, user string) {
	var in struct {
		Question string       `json:"question"`
		History  []think.Turn `json:"history"`
		Pending  string       `json:"pending"`
		Today    string       `json:"today"`
	}
	if !read(w, r, &in) {
		return
	}
	in.Question = strings.TrimSpace(in.Question)
	if in.Question == "" || len([]rune(in.Question)) > maxQuestion {
		problem(w, http.StatusBadRequest, "a question of up to 1000 characters is needed")
		return
	}
	for i := range in.History {
		in.History[i].Question = cut(in.History[i].Question, maxQuestion)
	}
	// The proxy checks this too; it is repeated in case it is ever bypassed.
	if ok, err := a.mayUse(r, "ai-assistant"); err != nil || !ok {
		refused(w, err)
		return
	}
	model, ready, err := a.ready(r.Context())
	switch {
	case err != nil || !ready:
		if err != nil {
			log.Printf("think: %v", err)
		}
		problem(w, http.StatusConflict, "not_ready")
		return
	case !canThink(model):
		problem(w, http.StatusConflict, "too_small")
		return
	}
	// A name can't hold a colon, so this can't be an administrator's session.
	who := "staff:" + user
	if !a.enter(who) {
		problem(w, http.StatusTooManyRequests, "busy")
		return
	}
	defer a.leave(who)

	// "her email is …" adds to the unsaved card, as in the plain chat.
	text := in.Question
	if in.Pending != "" && addsTo(in.Question) {
		text = cut(in.Pending, maxQuestion) + "\n" + in.Question
	}
	var card map[string]any
	if mightBeContact(text) || mightBePlan(text) {
		card, err = a.offer(r, user, model.Tag, text, in.Today)
		if errors.Is(err, errBusy) {
			problem(w, http.StatusTooManyRequests, "busy")
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
	}

	s, end := begin(w)
	defer end()
	if card != nil {
		s.send(offered{Type: "offer", Contact: card["contact"], Plan: card["plan"], Request: text})
		s.send(line{Type: "done"})
		return
	}
	ctx := r.Context()
	select {
	case a.one <- struct{}{}:
	default:
		s.send(line{Type: "waiting"})
		select {
		case a.one <- struct{}{}:
		case <-ctx.Done():
			return
		}
	}
	defer func() { <-a.one }()

	start := time.Now()
	used := []string{}
	today := in.Today
	if _, err := time.Parse(time.DateOnly, today); err != nil {
		today = time.Now().Format(time.DateOnly)
	}
	talked, err := a.talk(ctx, model, in.Question, in.History, today, s.send)
	if !talked && err == nil {
		err = a.lookThrough(ctx, r, model, in.Question, in.History, today, func(e any) {
			if step, ok := e.(think.Event); ok && step.Type == "step" {
				used = append(used, step.Tool)
			}
			s.send(e)
		})
		if len(used) == 0 {
			used = []string{"nothing"}
		}
		// What was looked at, never who asked what.
		dbx.SystemLog("info", "Looked through a staff question: %s in %.0fs", strings.Join(used, ", "), time.Since(start).Seconds())
	}
	if err != nil {
		if ctx.Err() != nil {
			return // stopped by the person
		}
		log.Printf("think: %v", err)
		code := "model"
		if errors.Is(err, context.DeadlineExceeded) {
			code = "timeout"
		}
		s.send(think.Event{Type: "error", Code: code})
	}
	s.send(line{Type: "done"})
}

// lookThrough lets the model look, with the person's own session and tools.
func (a *App) lookThrough(ctx context.Context, r *http.Request, model Model, question string, history []think.Turn, today string, send func(any)) error {
	allowed := thinkSlow
	if a.card.Load() {
		allowed = thinkOnCard
	}
	// Only the employee's cookie goes on, whatever else the browser sent.
	only := r.Clone(ctx)
	only.Header.Del("Cookie")
	if c, err := r.Cookie(employeeCookie); err == nil {
		only.AddCookie(c)
	}
	session := platform.NewSession(only, a.Platform)
	session.Wiki, session.Tasks = a.Wiki, a.Tasks
	session.Chat, session.Mail, session.Transcripts, session.Phone = a.Chat, a.Mail, a.Transcripts, a.Phone
	in := think.Input{
		Question: question, History: history, Session: session,
		Features: []string{"Wiki", "Tasks", "Calendar", "Contacts", "Files", "Chat", "Email", "Phone", "Meeting Transcripts"},
		Tokens:   a.contextTokens(model.Tag), Time: allowed, Today: today,
	}
	// How ITBox itself is used comes first when that is asked, and then the
	// wiki, as the plain chat always did: the model need not think of either.
	var first []think.Fact
	read := func(tool, code string, args map[string]string) {
		found, err := tools.Run(ctx, session, tool, args)
		if err != nil {
			log.Printf("think: %s: %v", tool, err)
		}
		var facts []think.Fact
		for _, f := range found {
			if !strings.HasPrefix(f.Code, code) {
				continue
			}
			fact := think.Fact{N: len(first) + 1, Tool: tool, Finding: f}
			first, facts = append(first, fact), append(facts, fact)
			in.Quick = append(in.Quick, think.Known{Finding: f, Text: tools.English(f)})
		}
		if len(facts) > 0 {
			send(think.Event{Type: "facts", Tool: tool, Facts: facts})
		}
	}
	if howWords.MatchString(question) {
		read("howto", "howto", map[string]string{"topic": question})
	}
	if found := pastWords.FindString(question); found != "" {
		days := "7"
		if strings.Contains(strings.ToLower(found), "month") {
			days = "31"
		}
		read("calendar", "", map[string]string{"past": "yes", "days": days})
	}
	read("wiki", "wiki_page", map[string]string{"words": question})
	ask := func(ctx context.Context, messages []think.Message, maxTokens int, schema any) (string, error) {
		sent := make([]message, len(messages))
		for i, m := range messages {
			sent[i] = message(m)
		}
		return a.generateAs(ctx, model.Tag, sent, maxTokens, schema)
	}
	return think.Run(ctx, ask, in, func(e think.Event) { send(e) })
}
