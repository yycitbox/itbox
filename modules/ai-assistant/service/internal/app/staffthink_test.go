package app

import (
	"bufio"
	"encoding/json"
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
	req, _ := http.NewRequestWithContext(f.t.Context(), "POST", f.api.URL+"/api/portal/ai/think", strings.NewReader(string(body)))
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
		if json.Unmarshal(lines.Bytes(), &e) == nil && e["type"] != nil {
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
	f.replies = []string{`{"next":"wiki","args":{"words":"leave"},"text":""}`, enough, "Ask your manager two weeks before [1]."}
	status, events := f.staffAsk("staff", "how do I ask for leave?")
	if status != 200 || kinds(events) != "step facts opinion done" {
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
