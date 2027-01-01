package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"it-platform/ai/internal/chats"
	"it-platform/ai/internal/jobs"
	"it-platform/ai/internal/web"
)

// What a member of staff asks to have done later.

var (
	jobWork = regexp.MustCompile(`(?i)^(summari[sz]e|review|check|find|list|search|look|prepare|report|tell)\b`)
	// What may come before the work in a sentence that asks for it.
	jobLead = regexp.MustCompile(`(?i)^(?:[\s,.;:-]*\b(?:please|can you|could you|will you|would you|i want you to|i need you to|today|tonight|tomorrow|this (?:morning|afternoon|evening)|in the (?:morning|afternoon|evening)|(?:next )?(?:monday|tuesday|wednesday|thursday|friday|saturday|sunday)|at|on|by|and|then)\b)*[\s,.;:-]*`)
	// A question about a time, not work to do at it.
	jobAsks   = regexp.MustCompile(`(?i)\b(sent|did|was|were|came|wrote|received|said|am i (free|busy|available)|i am (free|busy|available)|i'm (free|busy|available))\b`)
	jobNot    = regexp.MustCompile(`(?i)^\s*(please\s+)?(add|schedule|create|book|set up|put|remind)\b`)
	everyDay  = regexp.MustCompile(`(?i)\b(every ?day|daily|(each|every) (day|morning|evening|night))\b`)
	leadDay   = regexp.MustCompile(`(?i)^(today|tonight|tomorrow)\b`)
	leftOver  = regexp.MustCompile(`(?i)(\s+(on|by|at))+$`)
	loosePunc = " \t\n,.;:-"
	spaced    = regexp.MustCompile(` ([?!.,])`)
)

// readJob finds work asked for at a later time. now is in the person's zone.
// Code reads the time, as for an event card; it reads English only.
func readJob(text string, now time.Time) (task string, at time.Time, daily, ok bool) {
	if jobNot.MatchString(text) || jobAsks.MatchString(text) {
		return "", time.Time{}, false, false
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	days := dates(text, today)
	noDates := without(text, days)
	clocks, _ := times(noDates)
	t, said := last(clocks)
	if !said {
		return "", time.Time{}, false, false
	}
	daily = everyDay.MatchString(text)
	day := today
	if d, found := last(days); found {
		day = d.value
	}
	at = time.Date(day.Year(), day.Month(), day.Day(), t.value.Hour(), t.value.Minute(), 0, 0, now.Location())
	if !at.After(now) {
		// A time that has gone today means tomorrow; an earlier day means
		// the sentence is about the past.
		if day.After(today) || day.Before(today) {
			return "", time.Time{}, false, false
		}
		at = at.AddDate(0, 0, 1)
	}
	// The card shows the time, so it leaves the sentence. Day words that say
	// what to work on stay.
	var b []byte = []byte(text)
	for _, c := range clocks {
		for i := c.from; i < c.to; i++ {
			b[i] = 0
		}
	}
	// The work comes first in the sentence, or right after when to do it.
	rest := []byte(noDates)
	for _, c := range clocks {
		for i := c.from; i < c.to; i++ {
			rest[i] = ' '
		}
	}
	asked := strings.Join(strings.Fields(everyDay.ReplaceAllString(string(rest), " ")), " ")
	if !jobWork.MatchString(jobLead.ReplaceAllString(asked, "")) {
		return "", time.Time{}, false, false
	}
	task = strings.ReplaceAll(string(b), "\x00", "")
	task = everyDay.ReplaceAllString(task, "")
	task = strings.Trim(spaced.ReplaceAllString(strings.Join(strings.Fields(task), " "), "$1"), loosePunc)
	task = strings.Trim(leadDay.ReplaceAllString(task, ""), loosePunc)
	// A web search is run from these words, so when to do it leaves them whole.
	search := strings.Trim(jobLead.ReplaceAllString(asked, ""), loosePunc)
	search = strings.Trim(leftOver.ReplaceAllString(search, ""), loosePunc)
	if _, ok := web.Query(search); ok {
		task = search
	}
	return task, at, daily, task != ""
}

// jobOffer is the card for a job, sent instead of an answer.
type jobOffer struct {
	Type  string `json:"type"` // job
	Task  string `json:"task"`
	RunAt string `json:"run_at"`
	Daily bool   `json:"daily"`
}

func offerJob(question, zone string) (jobOffer, bool) {
	loc, err := time.LoadLocation(zone)
	if zone == "" || err != nil {
		return jobOffer{}, false
	}
	task, at, daily, ok := readJob(question, time.Now().In(loc))
	if !ok {
		return jobOffer{}, false
	}
	return jobOffer{Type: "job", Task: task, RunAt: at.Format(time.RFC3339), Daily: daily}, true
}

// platformCall sends a JSON request to the platform, with the caller's sign-in
// when r is given.
func (a *App) platformCall(ctx context.Context, r *http.Request, method, path string, body, into any) (int, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, a.Platform+path, bytes.NewReader(raw))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if r != nil {
		if c, err := r.Cookie(employeeCookie); err == nil {
			req.AddCookie(&http.Cookie{Name: employeeCookie, Value: c.Value})
		}
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK && into != nil {
		err = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(into)
	}
	return res.StatusCode, err
}

// endGrant tells the platform a job will not run again. Without its secret,
// which goes with the job, a grant left behind can do nothing.
func (a *App) endGrant(ctx context.Context, j jobs.Job) {
	path := "/api/internal/jobs/grants/" + strconv.FormatInt(j.Grant, 10)
	status, err := a.platformCall(context.WithoutCancel(ctx), nil, http.MethodDelete, path, map[string]string{"secret": j.Secret}, nil)
	if err != nil || status != http.StatusNoContent {
		log.Printf("jobs: end a grant: %d %v", status, err)
	}
}

func (a *App) addJob(w http.ResponseWriter, r *http.Request, user string) {
	var in struct {
		Chat  int64  `json:"chat"`
		Task  string `json:"task"`
		RunAt string `json:"run_at"`
		Zone  string `json:"zone"`
		Daily bool   `json:"daily"`
	}
	if !read(w, r, &in) {
		return
	}
	in.Task = strings.TrimSpace(in.Task)
	at, timeErr := time.Parse(time.RFC3339, in.RunAt)
	_, zoneErr := time.LoadLocation(in.Zone)
	switch {
	case in.Task == "" || utf8.RuneCountInString(in.Task) > maxQuestion || timeErr != nil || zoneErr != nil || in.Zone == "":
		problem(w, http.StatusBadRequest, "a task, a time and a time zone are needed")
		return
	case at.Before(time.Now().Add(-time.Minute)):
		problem(w, http.StatusConflict, "past")
		return
	}
	model, ready, err := a.ready(r.Context())
	switch {
	case err != nil || !ready:
		if err != nil {
			log.Printf("jobs: %v", err)
		}
		problem(w, http.StatusConflict, "not_ready")
		return
	case !canThink(model):
		problem(w, http.StatusConflict, "too_small")
		return
	}
	ctx, owner := r.Context(), staffOwner(user)
	chat, message, _, err := a.Chats.Start(ctx, owner, in.Chat, "", in.Task)
	if err != nil {
		changed(w, err, 0, nil)
		return
	}
	// From here, what goes wrong takes the question back.
	undo := func() {
		if err := a.Chats.Drop(context.WithoutCancel(ctx), message); err != nil {
			log.Printf("jobs: drop: %v", err)
		}
	}
	var grant struct {
		Grant  int64  `json:"grant"`
		Secret string `json:"secret"`
	}
	status, err := a.platformCall(ctx, r, http.MethodPost, "/api/internal/jobs/grants",
		map[string]any{"run_at": at.Format(time.RFC3339), "zone": in.Zone, "daily": in.Daily}, &grant)
	switch {
	case status == http.StatusTooManyRequests:
		undo()
		problem(w, http.StatusConflict, "too_many")
		return
	case err != nil || status != http.StatusOK:
		undo()
		fail(w, fmt.Errorf("make a grant: %d %w", status, errors.Join(err)))
		return
	}
	j, err := a.Jobs.Add(ctx, jobs.Job{Owner: owner, Chat: chat.ID, Task: in.Task, NextRun: at, Zone: in.Zone,
		Daily: in.Daily, Grant: grant.Grant, Secret: grant.Secret})
	if err != nil {
		a.endGrant(ctx, jobs.Job{Grant: grant.Grant, Secret: grant.Secret})
		undo()
		if errors.Is(err, jobs.ErrTooMany) {
			problem(w, http.StatusConflict, "too_many")
			return
		}
		fail(w, err)
		return
	}
	note := chats.Detail{Card: "job", Job: &chats.JobNote{RunAt: j.NextRun, Daily: j.Daily}}
	if err := a.Chats.Finish(context.WithoutCancel(ctx), message, "", note, chats.Done); err != nil {
		log.Printf("jobs: %v", err)
	}
	a.kickJobs()
	reply(w, http.StatusOK, map[string]any{"job": j, "chat": chat.ID, "title": chat.Title})
}

func (a *App) listJobs(w http.ResponseWriter, r *http.Request, owner string) {
	all, err := a.Jobs.List(r.Context(), owner)
	if err != nil {
		fail(w, err)
		return
	}
	if all == nil {
		all = []jobs.Job{}
	}
	reply(w, http.StatusOK, map[string]any{"jobs": all})
}

// ended stops a job that was stopped or deleted, wherever it has got to.
func (a *App) ended(ctx context.Context, j jobs.Job) {
	a.cancelJob(j.ID)
	a.endGrant(ctx, j)
}

func (a *App) stopJob(w http.ResponseWriter, r *http.Request, owner string) {
	j, err := a.Jobs.Stop(r.Context(), owner, chatID(r))
	if err == nil {
		a.ended(r.Context(), j)
	}
	jobChanged(w, err)
}

func (a *App) deleteJob(w http.ResponseWriter, r *http.Request, owner string) {
	j, err := a.Jobs.Delete(r.Context(), owner, chatID(r))
	if err == nil {
		a.ended(r.Context(), j)
	}
	jobChanged(w, err)
}

func jobChanged(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, chats.ErrNotFound):
		problem(w, http.StatusNotFound, "no_job")
	case err != nil:
		fail(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
