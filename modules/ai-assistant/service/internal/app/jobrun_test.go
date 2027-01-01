package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// works is a model that looks once and answers.
func works() []string {
	return []string{isWork, `{"next":"my_features","args":{},"text":""}`, enough, "You have no tasks [1]."}
}

// due confirms a job and brings its time round.
func (f *fixture) due(t *testing.T, task string, daily bool) (id int, chat any) {
	t.Helper()
	status, out := f.confirm(t, fmt.Sprintf(`{"task":%q,"run_at":%q,"zone":"UTC","daily":%v}`, task, soon(time.Hour), daily))
	if status != 200 {
		t.Fatal(status, out)
	}
	if _, err := f.a.DB.Exec(t.Context(), `UPDATE ai_jobs SET next_run = now() - interval '1 second' WHERE state = 'waiting'`); err != nil {
		t.Fatal(err)
	}
	return int(out["job"].(map[string]any)["id"].(float64)), out["chat"]
}

func (f *fixture) messages(t *testing.T, chat any) []any {
	t.Helper()
	_, out := f.do("GET", fmt.Sprintf("/api/portal/ai/chats/%v", chat), "staff", "")
	all, _ := out["messages"].([]any)
	return all
}

func (f *fixture) job(t *testing.T) map[string]any {
	t.Helper()
	return f.jobs(t, "staff")[0].(map[string]any)
}

func TestDueJobAnswersInItsChat(t *testing.T) {
	f, p, _ := jobbed(t)
	_, chat := f.due(t, "summarize my tasks", false)
	f.replies = works()
	if !f.a.runNext(t.Context()) {
		t.Fatal("nothing ran")
	}
	all := f.messages(t, chat)
	last := all[len(all)-1].(map[string]any)
	if len(all) != 2 || last["state"] != "done" || last["question"] != "summarize my tasks" || last["answer"] == "" || last["detail"].(map[string]any)["job"] == nil {
		t.Fatal(all)
	}
	if got := f.job(t); got["state"] != "done" || got["error"] != nil || got["last_run"] == nil {
		t.Fatal(got)
	}
	if strings.Join(p.ended, ",") != "1" {
		t.Fatal("the grant of a finished job stays", p.ended)
	}
	if f.a.runNext(t.Context()) {
		t.Fatal("ran twice")
	}
}

func TestOpeningShowsTheNewAnswer(t *testing.T) {
	f, _, _ := jobbed(t)
	_, chat := f.due(t, "summarize my tasks", false)
	f.replies = works()
	f.a.runNext(t.Context())
	unseen := func() bool {
		_, out := f.do("GET", "/api/portal/ai/chats", "staff", "")
		return out["chats"].([]any)[0].(map[string]any)["unseen"] == true
	}
	if !unseen() {
		t.Fatal("no mark")
	}
	f.messages(t, chat)
	if unseen() {
		t.Fatal("still marked")
	}
}

func TestJobSendsOnlyThePass(t *testing.T) {
	f, p, _ := jobbed(t)
	f.due(t, "summarize my tasks", false)
	p.cookies = nil
	f.replies = works()
	f.a.runNext(t.Context())
	if len(p.cookies) == 0 {
		t.Fatal("nothing was read")
	}
	for _, c := range p.cookies {
		if c != "itp_job_pass=job_x" {
			t.Fatal(p.cookies)
		}
	}
}

func TestNotDueNothingRuns(t *testing.T) {
	f, p, _ := jobbed(t)
	f.confirm(t, ask("summarize my tasks", soon(time.Hour)))
	if f.a.runNext(t.Context()) || p.passes != 0 {
		t.Fatal("ran early")
	}
}

func TestRefusedGrant(t *testing.T) {
	for status, daily := range map[int]bool{http.StatusNotFound: true, http.StatusForbidden: false} {
		f, p, _ := jobbed(t)
		_, chat := f.due(t, "summarize my tasks", daily)
		p.refuse = status
		f.a.runNext(t.Context())
		if got := f.job(t); got["state"] != "error" || got["error"] != "no_access" {
			t.Fatal(status, got)
		}
		all := f.messages(t, chat)
		last := all[len(all)-1].(map[string]any)
		if last["state"] != "error" || last["detail"].(map[string]any)["code"] != "no_access" {
			t.Fatal(all)
		}
		if f.a.runNext(t.Context()) {
			t.Fatal("tried again")
		}
	}
}

func TestDailyRefusedWaitsForTomorrow(t *testing.T) {
	f, p, _ := jobbed(t)
	f.due(t, "summarize my tasks", true)
	p.refuse = http.StatusForbidden
	f.a.runNext(t.Context())
	got := f.job(t)
	next, err := time.Parse(time.RFC3339Nano, got["next_run"].(string))
	if err != nil || got["state"] != "waiting" || got["error"] != "no_access" || !next.After(time.Now().Add(23*time.Hour)) {
		t.Fatal(got, err)
	}
}

func TestDailyJobIsMovedToTheNextDay(t *testing.T) {
	f, p, _ := jobbed(t)
	f.due(t, "summarize my tasks", true)
	next := time.Now().Add(24 * time.Hour).Truncate(time.Second).UTC()
	p.next = &next
	f.replies = works()
	f.a.runNext(t.Context())
	got := f.job(t)
	at, _ := time.Parse(time.RFC3339Nano, got["next_run"].(string))
	if got["state"] != "waiting" || !at.Equal(next) || len(p.ended) != 0 {
		t.Fatal(got, p.ended)
	}
}

func TestPlatformAwayLeavesTheJobWaiting(t *testing.T) {
	f, p, _ := jobbed(t)
	_, chat := f.due(t, "summarize my tasks", false)
	p.refuse = http.StatusBadGateway
	if f.a.runNext(t.Context()) {
		t.Fatal("counted as run")
	}
	if got := f.job(t); got["state"] != "waiting" || len(f.messages(t, chat)) != 1 {
		t.Fatal(got)
	}
}

func TestChatQuestionGoesFirst(t *testing.T) {
	f, _, _ := jobbed(t)
	f.due(t, "summarize my tasks", false)
	f.a.enter("staff:ben")
	if f.a.runNext(t.Context()) {
		t.Fatal("ran while someone was waiting")
	}
	f.a.leave("staff:ben")
	f.replies = works()
	if !f.a.runNext(t.Context()) {
		t.Fatal("did not run after")
	}
}

func TestStopWhileRunningSavesNothing(t *testing.T) {
	for _, how := range []string{"stop", "delete the chat"} {
		f, _, _ := jobbed(t)
		id, chat := f.due(t, "summarize my tasks", false)
		asked := make(chan struct{}, 8)
		f.before = func(r *http.Request, _ string) {
			asked <- struct{}{}
			<-r.Context().Done()
		}
		ran := make(chan bool)
		go func() { ran <- f.a.runNext(context.Background()) }()
		<-asked
		if how == "stop" {
			f.do("POST", fmt.Sprintf("/api/portal/ai/jobs/%d/stop", id), "staff", "")
		} else {
			f.do("DELETE", fmt.Sprintf("/api/portal/ai/chats/%v", chat), "staff", "")
		}
		select {
		case <-ran:
		case <-time.After(10 * time.Second):
			t.Fatal(how, ": the run did not end")
		}
		if how == "stop" {
			if got := f.job(t); got["state"] != "stopped" || len(f.messages(t, chat)) != 1 {
				t.Fatal(got, f.messages(t, chat))
			}
		} else if len(f.jobs(t, "staff")) != 0 {
			t.Fatal("the job outlived its chat")
		}
	}
}

func TestRunStopsAfterTheLimit(t *testing.T) {
	f, _, _ := jobbed(t)
	_, chat := f.due(t, "summarize my tasks", false)
	f.a.JobLimit = 200 * time.Millisecond
	f.before = func(r *http.Request, _ string) { <-r.Context().Done() }
	f.a.runNext(t.Context())
	if got := f.job(t); got["state"] != "error" || got["error"] != "timeout" {
		t.Fatal(got)
	}
	all := f.messages(t, chat)
	if last := all[len(all)-1].(map[string]any); last["state"] != "error" {
		t.Fatal(all)
	}
}

// "Summarize the documents changed today" reads them without waiting for the
// model to think of it, one at a time.
func TestAJobAboutDocumentsReadsThem(t *testing.T) {
	f, _, state := jobbed(t)
	state.Staff.Running["fileshare-webdav"] = true
	state.Staff.Files = []string{"ann/plan.txt"}
	_, chat := f.due(t, "summarize the documents I changed", false)
	f.replies = []string{isWork, enough, "Done [1]."}
	f.a.runNext(t.Context())
	all := f.messages(t, chat)
	detail, _ := json.Marshal(all[len(all)-1].(map[string]any)["detail"])
	if !strings.Contains(string(detail), `"tool":"documents"`) {
		t.Fatal(string(detail))
	}
}

func TestAPersonGoesBeforeARunningJob(t *testing.T) {
	f, _, _ := jobbed(t)
	f.due(t, "summarize my tasks", false)
	f.replies = works()
	var calls atomic.Int32
	asked, release := make(chan struct{}), make(chan struct{})
	free := sync.OnceFunc(func() { close(release) })
	t.Cleanup(free)
	f.before = func(r *http.Request, _ string) {
		if calls.Add(1) == 1 {
			close(asked)
			<-release
		}
	}
	ran := make(chan bool)
	go func() { ran <- f.a.runNext(context.Background()) }()
	<-asked
	if len(f.a.one) != 0 {
		t.Fatal("a job holds the turn of people's look-throughs")
	}
	f.a.enter("staff:ben")
	free()
	time.Sleep(700 * time.Millisecond)
	if n := calls.Load(); n != 1 {
		t.Fatal("the job asked the model while a person waited:", n)
	}
	f.a.leave("staff:ben")
	select {
	case <-ran:
	case <-time.After(10 * time.Second):
		t.Fatal("the job did not go on")
	}
	if got := f.job(t); got["state"] != "done" {
		t.Fatal(got)
	}
}

func TestAJobNotYetDueDoesNotBlockOthers(t *testing.T) {
	f, p, _ := jobbed(t)
	f.due(t, "summarize my tasks", false)
	f.due(t, "list my tasks", false)
	p.early = "1"
	f.replies = works()
	f.a.runNext(t.Context())
	if !f.a.runNext(t.Context()) {
		t.Fatal("the second job is stuck behind the first")
	}
}

func TestAJobLeftWorkingIsPutRight(t *testing.T) {
	f, _, _ := jobbed(t)
	f.due(t, "summarize my tasks", false)
	if _, err := f.a.DB.Exec(t.Context(), `UPDATE ai_jobs SET state = 'working', passed = true`); err != nil {
		t.Fatal(err)
	}
	f.a.runNext(t.Context())
	if got := f.job(t); got["state"] != "error" || got["error"] != "interrupted" {
		t.Fatal(got)
	}
}

func TestAskingDoesNotMarkTheAnswerSeen(t *testing.T) {
	f, _, _ := jobbed(t)
	_, chat := f.due(t, "summarize my tasks", false)
	f.replies = works()
	f.a.runNext(t.Context())
	f.replies = works()
	f.do("POST", "/api/portal/ai/think", "staff", fmt.Sprintf(`{"question":"list my tasks","chat":%v}`, chat))
	_, out := f.do("GET", "/api/portal/ai/chats", "staff", "")
	if out["chats"].([]any)[0].(map[string]any)["unseen"] != true {
		t.Fatal("the new answer was marked seen without being shown")
	}
}

// A model may take a plain request for general help, and answer that it has no
// access. What is clearly work is not put to it.
func TestClearWorkIsNotSortedAsTalk(t *testing.T) {
	f, _, _ := jobbed(t)
	var asked []string
	f.before = func(_ *http.Request, body string) { asked = append(asked, body) }
	for _, q := range []string{"summarize the documents I changed today", "check what is in my new files"} {
		talked, err := f.a.talk(t.Context(), Models[1], q, nil, "2027-01-04", func(any) {})
		if talked || err != nil || len(asked) != 0 {
			t.Fatal(q, talked, err, asked)
		}
	}
	f.due(t, "summarize my tasks", false)
	f.replies = works()[1:]
	f.a.runNext(t.Context())
	if len(asked) == 0 || strings.Contains(asked[0], `"talk"`) {
		t.Fatal("the job was sorted like a greeting", asked)
	}
}
