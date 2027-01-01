package app

// A meeting or a task in a mail: a card for the calendar or the task board,
// filled in from the message. The model only says what to call it and which
// words say when; the date is read by code, counted from the day the mail was
// sent. Nothing is saved until the person presses Save on the card.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"it-platform/ai/internal/platform"
	"it-platform/ai/internal/tools"
)

const mailPlanPrompt = `Someone wants the meeting, appointment or deadline in the email below put in their calendar or task list. ` +
	`title is a few words saying what it is, without the date. ` +
	`when is the words of the email that say the day and time, copied exactly, or empty if it says none.`

var mailPlanSchema = json.RawMessage(`{"type":"object","properties":{"title":{"type":"string"},"when":{"type":"string"}},"required":["title","when"]}`)

var sentence = regexp.MustCompile(`[^.!?\n؟]+`)

// firstWhen is the first sentence that names a day and a time, or else a day.
func firstWhen(text string, sent time.Time) string {
	dated := ""
	for _, s := range sentence.FindAllString(text, -1) {
		date, start, _, _ := when(s, sent)
		switch {
		case date != "" && start != "":
			return s
		case (date != "" || start != "") && dated == "":
			dated = s
		}
	}
	return dated
}

func squashed(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// mailPlan reads an event or a task out of a message.
func (a *App) mailPlan(ctx context.Context, tag string, m tools.Mail, kind string) (*plan, error) {
	mail := "Subject: " + m.Subject + "\n\n" + m.Text
	out, err := a.generateAs(ctx, tag, []message{{"system", mailPlanPrompt + emailRule}, {"user", "<email>\n" + cut(mail, maxEmail) + "\n</email>"}}, 120, mailPlanSchema)
	if err != nil {
		return nil, err
	}
	var got struct{ Title, When string }
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		return nil, err
	}
	sent, err := time.Parse(time.RFC3339, m.Date)
	if err != nil {
		sent = time.Now()
	}
	sent = time.Date(sent.Year(), sent.Month(), sent.Day(), 0, 0, 0, 0, time.UTC)
	said := got.When
	date, start, _, _ := when(said, sent)
	// Only words the mail holds count.
	if date == "" && start == "" || !strings.Contains(squashed(mail), squashed(said)) {
		said = firstWhen(mail, sent)
	}
	p := &plan{Kind: kind, Title: cut(strings.TrimSpace(got.Title), 200), Book: "personal"}
	if p.Title == "" {
		p.Title = cut(m.Subject, 200)
	}
	p.Date, p.Start, p.End, _ = when(said, sent)
	if kind == "task" {
		p.Start, p.End = "", ""
	}
	return p, nil
}

func (a *App) emailPlan(w http.ResponseWriter, r *http.Request, user string) {
	var in struct {
		ID   int64  `json:"id"`
		Kind string `json:"kind"`
	}
	if !read(w, r, &in) {
		return
	}
	if in.ID <= 0 || in.Kind != "event" && in.Kind != "task" {
		problem(w, http.StatusBadRequest, "choose a message and what to add")
		return
	}
	model, ok := a.emailModel(w, r)
	if !ok {
		return
	}
	m, err := tools.OpenMail(r.Context(), a.session(r), in.ID)
	if err != nil {
		problem(w, http.StatusNotFound, "no_message")
		return
	}
	if !a.claim(user) {
		problem(w, http.StatusTooManyRequests, "busy")
		return
	}
	defer a.release(user)
	p, err := a.mailPlan(r.Context(), model.Tag, m, in.Kind)
	if err != nil {
		if !errors.Is(err, r.Context().Err()) {
			log.Printf("ai: mail plan: %v", err)
			fail(w, err)
		}
		return
	}
	reply(w, http.StatusOK, map[string]any{"plan": p})
}

var (
	mailPlanStart = regexp.MustCompile(mailStart + `(add|put|save|create|make|schedule|book)\b(.*)$`)
	mailPlanThing = regexp.MustCompile(`(?i)\b(calendar|tasks?|to-?do( list)?|meeting|appointment|event|deadline)\b`)
	mailPlanTask  = regexp.MustCompile(`(?i)\b(tasks?|to-?do( list)?)\b`)
	// "in Sara's email", "from the email from Sara Lee"
	mailOwner = regexp.MustCompile(`(?i)\b(?:in|from)\s+([\p{L}.-]+(?:\s+[\p{L}.-]+)?)['’]s\s+(?:last |latest )?(?:e-?mail|mail|message)\b`)
	mailFrom  = regexp.MustCompile(`(?i)\b(?:e-?mail|mail|message)\s+(?:from|of)\s+([\p{L}.-]+(?:\s+[\p{L}.-]+)?)`)
)

// mailPlanAsked reads "add the meeting in Sara's email to my calendar": whose
// mail, and whether it is an event or a task. who is "" when it asks no such
// thing.
func mailPlanAsked(question string) (who, kind string) {
	m := mailPlanStart.FindStringSubmatch(question)
	if m == nil || !mailPlanThing.MatchString(question) {
		return "", ""
	}
	found := mailOwner.FindStringSubmatch(question)
	if found == nil {
		found = mailFrom.FindStringSubmatch(question)
	}
	if found == nil {
		return "", ""
	}
	// "from the email from Sara in my calendar": the name stops before "in".
	var name []string
	for _, w := range strings.Fields(found[1]) {
		switch strings.ToLower(w) {
		case "the", "a":
		case "in", "to", "on", "into", "as", "and":
			return strings.Join(name, " "), planKind(question)
		default:
			name = append(name, w)
		}
	}
	return strings.Join(name, " "), planKind(question)
}

func planKind(question string) string {
	if mailPlanTask.MatchString(question) {
		return "task"
	}
	return "event"
}

// mailToPlan is the newest message of the person a chat request names, or
// false when it asks for none or there is no such message.
func (a *App) mailToPlan(r *http.Request, question string) (tools.Mail, string, bool) {
	who, kind := mailPlanAsked(question)
	if who == "" {
		return tools.Mail{}, "", false
	}
	if ok, err := a.mayUse(r, "email"); err != nil || !ok {
		return tools.Mail{}, "", false
	}
	words := platform.Words(who)
	heads, err := tools.Messages(r.Context(), a.session(r), words)
	if err != nil {
		return tools.Mail{}, "", false
	}
	for _, h := range heads {
		if nameHolds(h.FromName+" "+h.FromAddr, words) {
			m, err := tools.OpenMail(r.Context(), a.session(r), h.ID)
			return m, kind, err == nil
		}
	}
	return tools.Mail{}, "", false
}
