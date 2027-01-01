package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"it-platform/ai/internal/fakeplatform"
)

func TestReadJob(t *testing.T) {
	now := time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC) // a Monday
	for _, c := range []struct {
		text, task, at string
		daily          bool
	}{
		{"at 5pm, summarize the documents I changed today", "summarize the documents I changed today", "2027-01-04 17:00", false},
		{"every day at 6am check my unread email", "check my unread email", "2027-01-05 06:00", true},
		{"tomorrow at 9 list my tasks", "list my tasks", "2027-01-05 09:00", false},
		{"on Tuesday at 6am search the web for desks", "search the web for desks", "2027-01-05 06:00", false},
		{"Tuesday 6am: search the web for desks", "search the web for desks", "2027-01-05 06:00", false},
		{"this evening at 7pm search the web for desks", "search the web for desks", "2027-01-04 19:00", false},
		{"by 6am search the web for desks", "search the web for desks", "2027-01-05 06:00", false},
		{"on 5 January at 6am search the web for desks", "search the web for desks", "2027-01-05 06:00", false},
		{"search the web for desks tomorrow at 6am", "search the web for desks", "2027-01-05 06:00", false},
		{"find desks on the web tomorrow at 6am", "find desks on the web", "2027-01-05 06:00", false},
		{"i want you to search the web for desks at 6am", "search the web for desks", "2027-01-05 06:00", false},
		{"check my calendar at 8am", "check my calendar", "2027-01-05 08:00", false},
		{"Summarize my unread chat at 17:30 daily", "Summarize my unread chat", "2027-01-04 17:30", true},
		{"what did I do at 5pm yesterday", "", "", false},
		{"add a meeting at 5pm", "", "", false},
		{"schedule a review at 5pm", "", "", false},
		{"remind me to check the printer at 5pm", "", "", false},
		{"summarize the documents I changed today", "", "", false},
		{"find the contract from 2027-01-01", "", "", false},
		{"", "", "", false},
		{"please check my calendar at 5pm", "please check my calendar", "2027-01-04 17:00", false},
		{"Can you summarize my tasks at 5pm?", "Can you summarize my tasks?", "2027-01-04 17:00", false},
		{"I have a review with Sara tomorrow at 2pm", "", "", false},
		{"meeting with Bob tomorrow at 3pm to review the budget", "", "", false},
		{"can you remind me to check the report at 5pm", "", "", false},
		{"new task: prepare the report by friday 5pm", "", "", false},
		{"check if I am free tomorrow at 3pm", "", "", false},
		{"find the email Sara sent at 5pm", "", "", false},
		{"summarize what I did at 9am", "", "", false},
	} {
		task, at, daily, ok := readJob(c.text, now)
		got := ""
		if ok {
			got = at.Format("2006-01-02 15:04")
		}
		if ok != (c.at != "") || task != c.task || got != c.at || daily != c.daily {
			t.Errorf("%q: %q %q daily=%v ok=%v", c.text, task, got, daily, ok)
		}
	}
}

// platformJobs stands in for the platform's grants and passes.
type platformJobs struct {
	mu      sync.Mutex
	made    []string // who asked, by session
	ended   []string
	refuse  int // the status to answer a pass with, if not 200
	next    *time.Time
	passes  int
	early   string   // a grant that is not due yet
	cookies []string // of every request for a page
}

// jobbed is staffed, with a platform that gives grants.
func jobbed(t *testing.T) (*fixture, *platformJobs, *fakeplatform.State) {
	f, state := staffed(t)
	p := &platformJobs{}
	pages := state.Handler()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		session := ""
		if c, err := r.Cookie(employeeCookie); err == nil {
			session = c.Value
		}
		switch {
		case r.URL.Path == "/api/internal/access":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/internal/jobs/grants":
			p.made = append(p.made, session)
			fmt.Fprintf(w, `{"grant":%d,"secret":"s%d"}`, len(p.made), len(p.made))
		case p.early != "" && r.URL.Path == "/api/internal/jobs/grants/"+p.early+"/pass":
			w.WriteHeader(http.StatusTooEarly)
		case strings.HasSuffix(r.URL.Path, "/pass"):
			if p.refuse != 0 {
				w.WriteHeader(p.refuse)
				return
			}
			p.passes++
			json.NewEncoder(w).Encode(map[string]any{"pass": "job_x", "username": "ann", "next_run": p.next})
		case strings.HasPrefix(r.URL.Path, "/api/internal/jobs/grants/"):
			p.ended = append(p.ended, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
			w.WriteHeader(http.StatusNoContent)
		default:
			p.cookies = append(p.cookies, r.Header.Get("Cookie"))
			// The made-up platform knows ann by her sign-in.
			if c, err := r.Cookie("itp_job_pass"); err == nil && c.Value == "job_x" {
				r.AddCookie(&http.Cookie{Name: employeeCookie, Value: "staff"})
			}
			pages.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(server.Close)
	f.a.Platform, f.a.Wiki, f.a.Tasks = server.URL, server.URL, server.URL
	return f, p, state
}

func soon(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }

func (f *fixture) confirm(t *testing.T, body string) (int, map[string]any) {
	t.Helper()
	return f.do("POST", "/api/portal/ai/jobs", "staff", body)
}

func ask(task string, at string) string {
	return fmt.Sprintf(`{"task":%q,"run_at":%q,"zone":"UTC"}`, task, at)
}

func (f *fixture) jobs(t *testing.T, token string) []any {
	t.Helper()
	status, out := f.do("GET", "/api/portal/ai/jobs", token, "")
	if status != 200 {
		t.Fatal(status, out)
	}
	return out["jobs"].([]any)
}

func TestATimedRequestOffersACard(t *testing.T) {
	f, p, _ := jobbed(t)
	status, events := f.staffAsk("staff", "at 11:59pm summarize my tasks")
	if status != 200 || len(events) == 0 {
		t.Fatal(status, events)
	}
	if events[0]["type"] == "job" {
		t.Fatal("no zone given, so no job", events)
	}
	req := `{"question":"at 11:59pm summarize my tasks","zone":"UTC"}`
	status, events = f.staffBody("staff", req)
	if status != 200 || kinds(events) != "job done" || events[0]["task"] != "summarize my tasks" || events[0]["run_at"] == "" {
		t.Fatal(status, events)
	}
	if len(p.made) != 0 || len(f.jobs(t, "staff")) != 0 {
		t.Fatal("scheduled before Confirm")
	}
	// "Answer now" goes on to answer.
	f.replies = []string{enough, "Nothing."}
	_, events = f.staffBody("staff", `{"question":"at 11:59pm summarize my tasks","zone":"UTC","now_ok":true}`)
	if len(events) == 0 || events[0]["type"] == "job" {
		t.Fatal(events)
	}
}

func TestConfirmMakesGrantAndJob(t *testing.T) {
	f, p, _ := jobbed(t)
	status, out := f.confirm(t, ask("summarize my tasks", soon(time.Hour)))
	if status != 200 || out["chat"] == nil || out["title"] != "summarize my tasks" {
		t.Fatal(status, out)
	}
	if len(p.made) != 1 || p.made[0] != "staff" {
		t.Fatal("grant made with the caller's sign-in", p.made)
	}
	all := f.jobs(t, "staff")
	if len(all) != 1 || all[0].(map[string]any)["state"] != "waiting" {
		t.Fatal(all)
	}
	if _, ok := all[0].(map[string]any)["secret"]; ok {
		t.Fatal("the secret went to the browser")
	}
	_, chat := f.do("GET", fmt.Sprintf("/api/portal/ai/chats/%v", out["chat"]), "staff", "")
	message := chat["messages"].([]any)[0].(map[string]any)
	detail := message["detail"].(map[string]any)
	if message["state"] != "done" || detail["card"] != "job" || detail["job"] == nil {
		t.Fatal(message)
	}
}

func TestConfirmRefuses(t *testing.T) {
	f, p, _ := jobbed(t)
	for body, want := range map[string]int{
		ask("x", soon(-time.Hour)):                                                409,
		ask("", soon(time.Hour)):                                                  400,
		`{"task":"x","run_at":"tomorrow","zone":"UTC"}`:                           400,
		`{"task":"x","run_at":"` + soon(time.Hour) + `","zone":"Mars"}`:           400,
		`{"task":"x","run_at":"` + soon(time.Hour) + `","zone":"UTC","chat":999}`: 404,
	} {
		if status, out := f.confirm(t, body); status != want {
			t.Error(body, status, out)
		}
	}
	if _, err := f.a.DB.Exec(t.Context(), `UPDATE ai_settings SET model = 'light'`); err != nil {
		t.Fatal(err)
	}
	f.tags = `{"name":"qwen3.5:2b"}`
	if status, out := f.confirm(t, ask("x", soon(time.Hour))); status != 409 || out["detail"] != "too_small" {
		t.Fatal(status, out)
	}
	if len(p.made) != 0 || len(f.jobs(t, "staff")) != 0 {
		t.Fatal("something was scheduled", p.made)
	}
}

func TestStopAndDeleteEndTheGrant(t *testing.T) {
	f, p, _ := jobbed(t)
	_, first := f.confirm(t, ask("a", soon(time.Hour)))
	f.confirm(t, ask("b", soon(2*time.Hour)))
	_, third := f.confirm(t, ask("c", soon(3*time.Hour)))
	id := func(out map[string]any) int { return int(out["job"].(map[string]any)["id"].(float64)) }
	if status, _ := f.do("POST", fmt.Sprintf("/api/portal/ai/jobs/%d/stop", id(first)), "staff", ""); status != 204 {
		t.Fatal(status)
	}
	if status, _ := f.do("DELETE", fmt.Sprintf("/api/portal/ai/jobs/%d", id(first)+1), "staff", ""); status != 204 {
		t.Fatal(status)
	}
	// Deleting the chat takes its job and the job's grant.
	if status, _ := f.do("DELETE", fmt.Sprintf("/api/portal/ai/chats/%v", third["chat"]), "staff", ""); status != 204 {
		t.Fatal(status)
	}
	if strings.Join(p.ended, ",") != "1,2,3" || len(f.jobs(t, "staff")) != 1 {
		t.Fatal(p.ended, f.jobs(t, "staff"))
	}
}

func TestJobsAreStaffOnlyAndOwnerOnly(t *testing.T) {
	f, p, _ := jobbed(t)
	_, out := f.confirm(t, ask("a", soon(time.Hour)))
	id := int(out["job"].(map[string]any)["id"].(float64))
	for _, token := range []string{"", "admin"} {
		if status, _ := f.do("GET", "/api/portal/ai/jobs", token, ""); status != 401 {
			t.Error(token, status)
		}
	}
	if len(f.jobs(t, "ben")) != 0 {
		t.Error("another person's jobs")
	}
	if status, _ := f.do("DELETE", fmt.Sprintf("/api/portal/ai/jobs/%d", id), "ben", ""); status != 404 {
		t.Error(status)
	}
	if len(p.ended) != 0 {
		t.Error(p.ended)
	}
}
