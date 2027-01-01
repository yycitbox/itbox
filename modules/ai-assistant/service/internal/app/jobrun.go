package app

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"it-platform/ai/internal/chats"
	"it-platform/ai/internal/dbx"
	"it-platform/ai/internal/jobs"
	"it-platform/ai/internal/platform"
	"it-platform/ai/internal/think"
)

// Running the jobs that are due, one at a time.

const (
	jobLimit = 30 * time.Minute // one run, unless App.JobLimit says otherwise
	jobLook  = 5 * time.Second  // how often the queue is looked at
	jobRetry = time.Minute      // before a job that got no pass is tried again
)

// kickJobs has the queue looked at now.
func (a *App) kickJobs() {
	select {
	case a.queued <- struct{}{}:
	default:
	}
}

// cancelJob stops the run of a job, if it is the one running.
func (a *App) cancelJob(id int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running == id && a.stopRun != nil {
		a.stopRun()
	}
}

// RunJobs works through the due jobs until ctx ends.
func (a *App) RunJobs(ctx context.Context) {
	for ctx.Err() == nil {
		if a.runNext(ctx) {
			continue
		}
		select {
		case <-ctx.Done():
		case <-a.queued:
		case <-time.After(jobLook):
		}
	}
}

// jobRun marks the context of a job's run.
type jobRun struct{}

// giveWay holds a job's next question to the model while a person has one in.
func (a *App) giveWay(ctx context.Context) error {
	if ctx.Value(jobRun{}) == nil {
		return nil
	}
	for a.someoneWaiting() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return nil
}

// holdJob sets a job aside for a while, so that those behind it can run.
func (a *App) holdJob(id int64) {
	retry := a.JobRetry
	if retry == 0 {
		retry = jobRetry
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.held == nil {
		a.held = map[int64]time.Time{}
	}
	a.held[id] = time.Now().Add(retry)
}

func (a *App) heldJobs() []int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	ids := []int64{}
	for id, until := range a.held {
		if time.Now().After(until) {
			delete(a.held, id)
		} else {
			ids = append(ids, id)
		}
	}
	return ids
}

// someoneWaiting says whether a person has a question in: they go first.
func (a *App) someoneWaiting() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.asking) > 0 || len(a.looking) > 0
}

// runNext runs one due job, and reports whether it did.
func (a *App) runNext(ctx context.Context) bool {
	if a.someoneWaiting() {
		return false
	}
	// An engine that is not up yet is waited for, not a failure.
	model, ready, err := a.ready(ctx)
	if err != nil {
		return false
	}
	// One job runs at a time, so one still marked as working was left by a
	// fault, such as the database going away in the middle of it.
	if err := a.Jobs.Recover(ctx); err != nil {
		log.Printf("jobs: recover: %v", err)
		return false
	}
	j, ok, err := a.Jobs.TakeDue(ctx, time.Now(), a.heldJobs())
	if err != nil {
		log.Printf("jobs: take: %v", err)
	}
	if !ok {
		return false
	}

	limit := a.JobLimit
	if limit == 0 {
		limit = jobLimit
	}
	run, stop := context.WithTimeout(context.WithValue(ctx, jobRun{}, true), limit)
	defer stop()
	a.mu.Lock()
	a.running, a.stopRun = j.ID, stop
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.running, a.stopRun = 0, nil
		a.mu.Unlock()
	}()
	// Stopped between being taken and being listed as running.
	if !a.Jobs.Working(ctx, j.ID) {
		return true
	}

	switch {
	case !ready:
		a.failJob(ctx, j, "not_ready", true)
		return true
	case !canThink(model):
		a.failJob(ctx, j, "too_small", true)
		return true
	}

	var pass struct {
		Pass    string     `json:"pass"`
		NextRun *time.Time `json:"next_run"`
	}
	path := "/api/internal/jobs/grants/" + strconv.FormatInt(j.Grant, 10) + "/pass"
	status, err := a.platformCall(run, nil, http.MethodPost, path, map[string]string{"secret": j.Secret}, &pass)
	switch {
	case status == http.StatusNotFound:
		a.failJob(ctx, j, "no_access", false)
		return true
	case status == http.StatusForbidden:
		a.failJob(ctx, j, "no_access", true)
		return true
	case err != nil || status != http.StatusOK:
		// The platform is away, or says not yet: try again shortly.
		log.Printf("jobs: pass: %d %v", status, err)
		a.holdJob(j.ID)
		if err := a.Jobs.Back(context.WithoutCancel(ctx), j.ID); err != nil {
			log.Printf("jobs: %v", err)
		}
		return false
	}
	if err := a.Jobs.Passed(ctx, j.ID, pass.NextRun); err != nil {
		log.Printf("jobs: %v", err)
	}
	a.runJob(ctx, run, j, model, pass.Pass)
	return true
}

// answerTo starts the message a run answers into, and says what came before.
func (a *App) answerTo(ctx context.Context, j jobs.Job) (*record, []chats.Message, error) {
	chat, message, before, err := a.Chats.Start(context.WithoutCancel(ctx), j.Owner, j.Chat, "", j.Task)
	if err != nil {
		return nil, nil, err
	}
	rec := &record{a: a, chat: chat, message: message}
	rec.detail.Job = &chats.JobNote{RunAt: time.Now(), Daily: j.Daily}
	return rec, before, nil
}

// closeJob saves what a run came to, and marks the chat.
func (a *App) closeJob(ctx context.Context, j jobs.Job, rec *record, code string, again bool) {
	save := context.WithoutCancel(ctx)
	if rec != nil {
		rec.finish(save)
		if err := a.Chats.Mark(save, j.Chat); err != nil {
			log.Printf("jobs: mark: %v", err)
		}
	}
	if err := a.Jobs.Finish(save, j.ID, code, again); err != nil {
		log.Printf("jobs: finish: %v", err)
	}
	if !j.Daily || !again {
		a.endGrant(save, j)
	}
}

// failJob ends a run that never looked at anything, and says why in the chat.
func (a *App) failJob(ctx context.Context, j jobs.Job, code string, again bool) {
	// A daily job waits for tomorrow, or it would be due again at once.
	if j.Daily && again {
		next := nextDay(j.NextRun, time.Now(), j.Zone)
		if err := a.Jobs.Passed(ctx, j.ID, &next); err != nil {
			log.Printf("jobs: %v", err)
		}
	}
	rec, _, err := a.answerTo(ctx, j)
	if err != nil {
		log.Printf("jobs: %v", err)
	} else {
		rec.detail.Code, rec.failed = code, true
	}
	a.closeJob(ctx, j, rec, code, again)
}

// nextDay is the same clock time in zone, on the first day still ahead.
func nextDay(due, now time.Time, zone string) time.Time {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	at := due.In(loc)
	for days := 1; ; days++ {
		next := time.Date(at.Year(), at.Month(), at.Day()+days, at.Hour(), at.Minute(), 0, 0, loc)
		if next.After(now) {
			return next
		}
	}
}

// runJob does the work with the pass, exactly as a question in the chat would.
func (a *App) runJob(ctx, run context.Context, j jobs.Job, model Model, pass string) {
	rec, before, err := a.answerTo(ctx, j)
	if err != nil {
		// The chat went, and the job with it.
		log.Printf("jobs: %v", err)
		return
	}
	loc, err := time.LoadLocation(j.Zone)
	if err != nil {
		loc = time.UTC
	}
	today := time.Now().In(loc).Format(time.DateOnly)
	request := &http.Request{Header: http.Header{}}
	request.AddCookie(&http.Cookie{Name: platform.JobCookie, Value: pass})
	history := turns(before, 6)

	start := time.Now()
	send := func(e any) { rec.saw(e) }
	// A job that names its work is not sorted first: it is never a greeting.
	answered, err := a.searchWeb(run, model, j.Task, today, false, send)
	if !answered && err == nil && !jobWork.MatchString(jobLead.ReplaceAllString(j.Task, "")) {
		answered, err = a.talk(run, model, j.Task, history, today, send)
	}
	if !answered && err == nil {
		err = a.lookThrough(run, a.staffSession(request, model, j.Zone), model, j.Task, history, today, send)
	}
	switch {
	case errors.Is(run.Err(), context.Canceled):
		// Stopped or deleted: nothing of the run is kept. On a shutdown the
		// restart puts the job right.
		if ctx.Err() == nil {
			if err := a.Chats.Drop(context.WithoutCancel(ctx), rec.message); err != nil {
				log.Printf("jobs: drop: %v", err)
			}
		}
		return
	}
	code := ""
	if err != nil {
		log.Printf("jobs: run: %v", err)
		code = "model"
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(run.Err(), context.DeadlineExceeded) {
			code = "timeout"
		}
		rec.saw(think.Event{Type: "error", Code: code})
	}
	dbx.SystemLog("info", "Ran a scheduled job in %.0fs", time.Since(start).Seconds())
	a.closeJob(ctx, j, rec, code, true)
}
