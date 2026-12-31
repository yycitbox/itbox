package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"it-platform/ai/internal/dbx"
	"it-platform/ai/internal/platform"
	"it-platform/ai/internal/think"
	"it-platform/ai/internal/tools"
)

// The admin asks, and watches the assistant look into it: one JSON line for
// each thing as it happens.

const (
	// How long one question may take.
	thinkOnCard = 3 * time.Minute
	thinkSlow   = 10 * time.Minute
	// Keeps a quiet line from being taken for dead.
	tickEvery = 15 * time.Second
)

// canThink reports whether a model is big enough to look further.
func canThink(m Model) bool { return m.ID != "light" }

// line is an event the service adds to those of the looking.
type line struct {
	Type     string    `json:"type"` // waiting, quick, refused, tick, done
	Checkup  string    `json:"checkup,omitempty"`
	Person   string    `json:"person,omitempty"`
	Feature  string    `json:"feature,omitempty"`
	Findings []Finding `json:"findings,omitempty"`
	Code     string    `json:"code,omitempty"`
}

// stream writes events as they happen. It is used from two goroutines.
type stream struct {
	mu sync.Mutex
	w  http.ResponseWriter
}

func (s *stream) send(event any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if json.NewEncoder(s.w).Encode(event) == nil {
		http.NewResponseController(s.w).Flush()
	}
}

// begin starts the answer and keeps it alive until the returned end.
func begin(w http.ResponseWriter) (*stream, func()) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") // or nginx holds it back
	w.WriteHeader(http.StatusOK)
	http.NewResponseController(w).Flush() // the page knows at once it was taken
	s := &stream{w: w}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		tick := time.NewTicker(tickEvery)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				s.send(line{Type: "tick"})
			}
		}
	}()
	return s, func() {
		close(stop)
		<-stopped
	}
}

// enter keeps one question a person, and only so many waiting.
func (a *App) enter(session string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.looking[session] || len(a.looking) > maxWaiting {
		return false
	}
	a.looking[session] = true
	return true
}

func (a *App) leave(session string) {
	a.mu.Lock()
	delete(a.looking, session)
	a.mu.Unlock()
}

func (a *App) think(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Question string `json:"question"`
		Chat     int64  `json:"chat"`
	}
	if !read(w, r, &in) {
		return
	}
	in.Question = strings.TrimSpace(in.Question)
	if in.Question == "" || len([]rune(in.Question)) > maxQuestion {
		problem(w, http.StatusBadRequest, "a question of up to 1000 characters is needed")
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
	c, err := r.Cookie(adminCookie)
	if err != nil {
		reply(w, http.StatusUnauthorized, nil)
		return
	}
	if !a.enter(c.Value) {
		problem(w, http.StatusTooManyRequests, "busy")
		return
	}
	defer a.leave(c.Value)

	owner, err := a.adminOwner(r)
	if err != nil {
		reply(w, http.StatusUnauthorized, nil)
		return
	}
	_, before, ok := a.earlier(w, r, owner, in.Chat)
	if !ok {
		return
	}
	history := turns(before, 6)

	ctx := r.Context()
	rec := a.record(ctx, owner, in.Chat, "", in.Question)
	defer rec.finish(ctx)
	s, end := begin(w)
	defer end()
	s.send(rec.opening())
	send := func(e any) {
		rec.saw(e)
		s.send(e)
	}
	done := func() {
		if !rec.finish(ctx) && rec.message != 0 {
			s.send(chatLine{Type: "unsaved"})
		}
		s.send(line{Type: "done"})
	}
	if isCommand(in.Question) {
		send(line{Type: "refused", Code: "change"})
		done()
		return
	}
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
	err = a.lookInto(ctx, r, model, in.Question, history, send, func(tool string) { used = append(used, tool) })
	// What was looked at, never what was asked or found.
	if len(used) == 0 {
		used = []string{"nothing more"}
	}
	dbx.SystemLog("info", "Looked into a question: %s in %.0fs", strings.Join(used, ", "), time.Since(start).Seconds())
	if err != nil {
		if ctx.Err() != nil {
			return // stopped by the person
		}
		log.Printf("think: %v", err)
		code := "model"
		if errors.Is(err, context.DeadlineExceeded) {
			code = "timeout"
		}
		send(think.Event{Type: "error", Code: code})
	}
	done()
}

// lookInto runs the checkup that fits, then lets the model look further.
func (a *App) lookInto(ctx context.Context, r *http.Request, model Model, question string, history []think.Turn, send func(any), used func(string)) error {
	start := time.Now()
	allowed := thinkSlow
	if a.hardware(r).CardGB > 0 {
		allowed = thinkOnCard
	}
	quick, cancel := context.WithTimeout(ctx, allowed)
	defer cancel()
	previous := ""
	if len(history) > 0 {
		previous = history[len(history)-1].Question
	}
	d, s, err := a.diagnose(quick, r.WithContext(quick), model.Tag, question, previous, false)
	if err != nil {
		return err
	}
	in := think.Input{
		Question: question, History: history,
		Session: platform.NewSession(r, a.Platform),
		Tokens:  a.contextTokens(model.Tag),
		Time:    allowed - time.Since(start),
	}
	// The other outcomes (which Sara? no such feature?) are left to the
	// looking, which can ask.
	in.Unclear = d.Outcome == "which_person"
	in.Settled = d.Outcome == "checked"
	if d.Outcome == "checked" {
		send(line{Type: "quick", Checkup: d.Checkup, Person: d.Person, Feature: d.Feature, Findings: d.Findings})
		for _, f := range d.Findings {
			in.Quick = append(in.Quick, think.Known{Finding: f, Text: english(f)})
		}
	}
	a.readNamed(ctx, question, d, &in, send, used)
	if s != nil {
		for _, u := range s.users {
			in.People = append(in.People, name(u))
		}
		for _, m := range s.modules {
			in.Features = append(in.Features, m.Name)
		}
	}
	ask := func(ctx context.Context, messages []think.Message, maxTokens int, schema any) (string, error) {
		sent := make([]message, len(messages))
		for i, m := range messages {
			sent[i] = message(m)
		}
		return a.generateAs(ctx, model.Tag, sent, maxTokens, schema)
	}
	return think.Run(ctx, ask, in, func(e think.Event) {
		if e.Type == "step" {
			used(e.Tool)
		}
		send(e)
	})
}

// What a question can name that a small model doesn't think to open.
var (
	vpnWords    = regexp.MustCompile(`(?i)\bvpn\b|وی[ \x{200c}]?پی[ \x{200c}]?ان`)
	serverWords = regexp.MustCompile(`(?i)\b(second|another|other|new) server\b|سرور (دوم|دیگر|جدید)`)
	// Someone getting at the administrator's account: the audit log has the
	// failed sign-ins.
	adminWords  = regexp.MustCompile(`(?i)\badmin(istrator)?\b|مدیر`)
	signInWords = regexp.MustCompile(`(?i)\b(account|password|sign|log)|حساب|رمز|ورود`)
	breakWords  = regexp.MustCompile(`(?i)\bhack|\b(break|broke|broken) into\b|\bbreak-?in\b|هک`)
	// How to give or take a feature from a group of people.
	groupWords = regexp.MustCompile(`(?i)\bhow\b.*\b(group|team|department)\b|(چطور|چگونه).*(گروه|تیم)`)
)

// readNamed reads, before the model is asked, what is plainly needed: what the
// question names (the VPN, the second servers, the administrator's account,
// access for a group), and the log and recent changes of a feature the check
// found broken.
func (a *App) readNamed(ctx context.Context, question string, d Diagnosis, in *think.Input, send func(any), used func(string)) {
	read := func(tool string, args map[string]string) {
		found, err := tools.Run(ctx, in.Session, tool, args)
		if err != nil {
			log.Printf("think: %s: %v", tool, err)
			return
		}
		var facts []think.Fact
		for _, f := range found {
			facts = append(facts, think.Fact{N: len(in.Quick) + 1, Tool: tool, Finding: f})
			in.Quick = append(in.Quick, think.Known{Finding: f, Text: tools.English(f)})
		}
		if len(facts) > 0 {
			used(tool)
			send(think.Event{Type: "facts", Tool: tool, Facts: facts})
		}
	}
	if vpnWords.MatchString(question) {
		args := map[string]string{}
		if d.Person != "" {
			args["person"] = d.Person
		}
		read("vpn", args)
	}
	if serverWords.MatchString(question) {
		read("servers", nil)
	}
	if breakWords.MatchString(question) || adminWords.MatchString(question) && signInWords.MatchString(question) {
		read("who_changed", map[string]string{"about": "sign in"})
	}
	if groupWords.MatchString(question) {
		read("guide", map[string]string{"topic": "users access"})
	}
	broken := slices.ContainsFunc(d.Findings, func(f Finding) bool {
		return f.Code == "module_state" && f.Status == statusProblem && f.Params["status"] != "stopped"
	})
	if d.Outcome == "checked" && d.Feature != "" && broken {
		read("module_log", map[string]string{"feature": d.Feature})
		// A failed update or install is often why.
		read("who_changed", map[string]string{"about": d.Feature})
	}
}

// OnCard tells the looking the engine has a graphics card, for measuring a model
// without the panel that would find one.
func (a *App) OnCard(gb int) {
	a.card.Store(true)
	a.Hardware = func() Hardware { return Hardware{CardGB: float64(gb)} }
}

// LookInto is the looking without the web around it, for measuring a model.
func (a *App) LookInto(ctx context.Context, r *http.Request, tag, question string, history []think.Turn, send func(any)) error {
	return a.lookInto(ctx, r, Model{Tag: tag}, question, history, send, func(string) {})
}
