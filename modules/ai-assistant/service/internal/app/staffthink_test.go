package app

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

// staffed is a member of staff at a made-up company, with a model that may
// look further.
func staffed(t *testing.T) (*fixture, *fakeplatform.State) {
	f := thinking(t)
	state := &fakeplatform.State{Staff: fakeplatform.Staff{
		Username: "ann", Running: map[string]bool{"wiki": true, "contacts-radicale": true},
		Pages: []fakeplatform.Page{{Title: "Leave", Text: "Ask your manager two weeks before."}},
	}}
	server := httptest.NewServer(state.Handler())
	t.Cleanup(server.Close)
	f.a.Platform, f.a.Wiki, f.a.Tasks = server.URL, server.URL, server.URL
	if _, err := f.a.DB.Exec(t.Context(), `INSERT INTO employee_sessions VALUES ('staff', 'ann', now() + interval '1 hour')`); err != nil {
		t.Fatal(err)
	}
	return f, state
}

// staffAsk gives the status and every event.
func (f *fixture) staffAsk(token, question string) (int, []map[string]any) {
	f.t.Helper()
	body, _ := json.Marshal(map[string]any{"question": question})
	return f.staffBody(token, string(body))
}

// staffBody is staffAsk with the whole request.
func (f *fixture) staffBody(token, body string) (int, []map[string]any) {
	f.t.Helper()
	req, _ := http.NewRequestWithContext(f.t.Context(), "POST", f.api.URL+"/api/portal/ai/think", strings.NewReader(body))
	if token != "" {
		req.AddCookie(&http.Cookie{Name: employeeCookie, Value: token})
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close()
	var events []map[string]any
	lines := bufio.NewScanner(res.Body)
	for lines.Scan() {
		var e map[string]any
		// The line naming the chat is tested with the history.
		if json.Unmarshal(lines.Bytes(), &e) == nil && e["type"] != nil && e["type"] != "chat" {
			events = append(events, e)
		}
	}
	return res.StatusCode, events
}

func kinds(events []map[string]any) string {
	var all []string
	for _, e := range events {
		all = append(all, e["type"].(string))
	}
	return strings.Join(all, " ")
}

func TestStaffThinkReadsWithTheirSession(t *testing.T) {
	f, state := staffed(t)
	f.replies = []string{`{"next":"my_features","args":{},"text":""}`, enough, "Ask your manager two weeks before [1]."}
	status, events := f.staffAsk("staff", "how do I ask for leave?")
	if status != 200 || kinds(events) != "facts step facts opinion done" {
		t.Fatalf("%d %s %v", status, kinds(events), events)
	}
	for _, seen := range state.Seen {
		if !strings.HasPrefix(seen, "GET /api/portal/") && !strings.HasPrefix(seen, "GET /api/internal/access?by=session") {
			t.Errorf("asked %s", seen)
		}
	}
}

func TestStaffThinkRights(t *testing.T) {
	f, state := staffed(t)
	if status, _ := f.staffAsk("", "q"); status != 401 {
		t.Errorf("no session: %d", status)
	}
	if status, _ := f.staffAsk("admin", "q"); status != 401 {
		t.Errorf("an admin session is no employee's: %d", status)
	}
	state.Staff.Denied = []string{"ai-assistant"}
	if status, _ := f.staffAsk("staff", "q"); status != 403 {
		t.Errorf("group without the assistant: %d", status)
	}
	state.Staff.Denied = nil
	if _, err := f.a.DB.Exec(t.Context(), `UPDATE ai_settings SET model = 'light'`); err != nil {
		t.Fatal(err)
	}
	if status, _ := f.staffAsk("staff", "q"); status != 409 {
		t.Errorf("light model: %d", status)
	}
}

// Asking to save a contact still gives the card, and nothing is looked into.
func TestStaffThinkOffersTheCard(t *testing.T) {
	f, _ := staffed(t)
	f.replies = []string{`{"wants_contact":true,"name":"Sara","organization":"Acme","title":""}`}
	status, events := f.staffAsk("staff", "add Sara from Acme, 403 555 0100")
	if status != 200 || kinds(events) != "offer done" || events[0]["contact"] == nil {
		t.Fatalf("%d %v", status, events)
	}
}

// The wiki is read first, as the plain chat always did, and its page comes
// with its address.
func TestStaffThinkStartsAtTheWiki(t *testing.T) {
	f, _ := staffed(t)
	f.replies = []string{isWork, enough, "Two weeks before [1]."}
	status, events := f.staffAsk("staff", "leave?")
	if status != 200 || kinds(events) != "facts opinion done" {
		t.Fatalf("%d %s %v", status, kinds(events), events)
	}
}

// "Tomorrow" means the asker's tomorrow.
func TestStaffThinkKnowsTheDay(t *testing.T) {
	f, _ := staffed(t)
	f.replies = []string{isWork, enough, "Yes [1]."}
	var sent []string
	f.before = func(_ *http.Request, body string) { sent = append(sent, body) }
	body := `{"question":"leave tomorrow?","today":"2027-01-02"}`
	req, _ := http.NewRequestWithContext(t.Context(), "POST", f.api.URL+"/api/portal/ai/think", strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: employeeCookie, Value: "staff"})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.ReadAll(res.Body)
	res.Body.Close()
	for _, s := range sent[1:] {
		if !strings.Contains(s, "Today is Saturday, 2027-01-02") {
			t.Errorf("not told: %s", s)
		}
	}
	if len(sent) != 3 {
		t.Errorf("%d calls", len(sent))
	}
}

// "How can I …" is about OfficeMarmot itself: the how-to is read before the model is
// asked, so it does not depend on the model thinking of it.
func TestStaffHowQuestionReadsTheHowTo(t *testing.T) {
	for question, wanted := range map[string]bool{
		"how can I share a file with Ben?":         true,
		"Can I share a file with Ben?":             true,
		"can you delete my contract file?":         true,
		"می‌توانی فایل قرارداد من را حذف کنی؟":     true,
		"¿Puedes borrar mi archivo?":               true,
		"Peux-tu supprimer mon fichier ?":          true,
		"¿Cómo comparto un archivo con Ben?":       true,
		"Comment partager un fichier avec Ben ?":   true,
		"چطور یک فایل را با Ben به اشتراک بگذارم؟": true,
		"How many days of leave do I get?":         false,
	} {
		f, state := staffed(t)
		state.Staff.Running["fileshare-webdav"] = true
		f.replies = []string{enough, "Put it in Shared [1]."}
		if !wanted {
			f.replies = append([]string{isWork}, f.replies...)
		}
		_, events := f.staffAsk("staff", question)
		read := false
		for _, e := range events {
			if e["type"] == "facts" && e["tool"] == "howto" {
				read = true
			}
		}
		if read != wanted {
			t.Errorf("%q: how-to read = %v, want %v", question, read, wanted)
		}
	}
}

func (f *fixture) staffPost(body string) {
	f.t.Helper()
	req, _ := http.NewRequestWithContext(f.t.Context(), "POST", f.api.URL+"/api/portal/ai/think", strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: employeeCookie, Value: "staff"})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	io.ReadAll(res.Body)
	res.Body.Close()
}

// A question about days gone by reads the past calendar before the model is
// asked: left to itself it looks ahead.
func TestStaffPastQuestionReadsThePast(t *testing.T) {
	for question, wanted := range map[string]bool{
		"what did I have last week in my calendar?":   true,
		"Which meetings did I have yesterday?":        true,
		"what is in my calendar this week?":           false,
		"how many days of leave did I get last year?": false,
	} {
		f, state := staffed(t)
		state.Staff.Running["calendar-radicale"] = true
		f.replies = []string{isWork, enough, "Nothing [1]."}
		_, events := f.staffAsk("staff", question)
		read := false
		for _, e := range events {
			read = read || e["type"] == "facts" && e["tool"] == "calendar"
		}
		if read != wanted {
			t.Errorf("%q: past calendar read = %v, want %v", question, read, wanted)
		}
	}
}

// A statement after a how-to question carries on with it: "I already have one,
// I need another" names nothing on its own.
func TestStaffFollowUpKeepsTheHowTo(t *testing.T) {
	f, state := staffed(t)
	state.Staff.Running["email"] = true
	f.replies = []string{enough, "Open Email [1]."}
	f.staffAsk("staff", "how can I add a new account in mail?")
	var chat int64
	if err := f.a.DB.QueryRow(t.Context(), `SELECT id FROM ai_chats`).Scan(&chat); err != nil {
		t.Fatal(err)
	}
	read := func(question string) string {
		t.Helper()
		f.replies = []string{isWork, enough, "Use Add mailbox [1]."}
		body, _ := json.Marshal(map[string]any{"question": question, "chat": chat})
		_, events := f.staffBody("staff", string(body))
		all, _ := json.Marshal(events)
		return string(all)
	}
	if got := read("I already have one account, I need to add one more mailbox"); !strings.Contains(got, "Add mailbox") {
		t.Errorf("the topic was lost: %s", got)
	}
}
