package app

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

// asking is a fixture with a chosen model, on a made-up office where Sara's
// group may not use File Share.
func asking(t *testing.T) *fixture {
	f := newFixture(t)
	f.choose()
	state := &fakeplatform.State{
		Users: []fakeplatform.User{
			{Username: "sara.k", Name: "Sara Karimi", Groups: []string{"sales"}},
			{Username: "ali", Name: "Ali Rezaei", Disabled: true},
		},
		Off:      []fakeplatform.Off{{Group: "sales", Module: "fileshare-webdav"}},
		Governed: []string{"fileshare-webdav"},
		Modules:  []fakeplatform.Module{{ID: "fileshare-webdav", Name: "File Share (WebDAV)", Status: "running"}, {ID: "ldap-openldap", Name: "Identity", Status: "running"}},
		Schedule: "daily", Destination: "local",
	}
	server := httptest.NewServer(state.Handler())
	t.Cleanup(server.Close)
	f.a.Platform = server.URL
	return f
}

func pickReply(checkup, person, feature string) string {
	return fmt.Sprintf(`{"checkup":%q,"person":%q,"feature":%q}`, checkup, person, feature)
}

// asked is an administrator's chat with one question already in it.
func (f *fixture) asked(question string) int64 {
	f.t.Helper()
	chat, _, _, err := f.a.Chats.Start(f.t.Context(), "admin:boss@example.test", 0, "", question)
	if err != nil {
		f.t.Fatal(err)
	}
	return chat.ID
}

// check asks as the admin and returns the reply as text too.
func (f *fixture) check(body string, replies ...string) (map[string]any, string) {
	f.t.Helper()
	f.replies, f.sent = replies, nil
	status, out := f.do("POST", "/api/ai/check", "admin", body)
	if status != 200 {
		f.t.Fatalf("%s: %d %v", body, status, out)
	}
	raw, _ := json.Marshal(out)
	return out, string(raw)
}

func TestCheckIsForTheAdminOnly(t *testing.T) {
	f := newFixture(t)
	if status, _ := f.do("POST", "/api/ai/check", "ann", `{"question":"why"}`); status != 401 {
		t.Errorf("an employee: %d", status)
	}
	if status, out := f.do("POST", "/api/ai/check", "admin", `{"question":"why"}`); status != 409 || out["detail"] != "not_ready" {
		t.Errorf("no model: %d %v", status, out)
	}
	f.choose()
	if status, _ := f.do("POST", "/api/ai/check", "admin", `{"question":"  "}`); status != 400 {
		t.Errorf("empty: %d", status)
	}
}

func TestCheckExplainsWhatItFound(t *testing.T) {
	f := asking(t)
	out, raw := f.check(`{"question":"Why can't Sara open the shared files?"}`,
		pickReply("cannot_use", "Sara", "fileshare-webdav"), "Sara's group does not allow it.")
	if out["outcome"] != "checked" || out["checkup"] != "cannot_use" || out["person"] != "Sara Karimi" ||
		out["feature"] != "File Share (WebDAV)" || out["answer"] != "Sara's group does not allow it." {
		t.Fatalf("got %s", raw)
	}
	if !strings.Contains(raw, `"code":"access_refused"`) {
		t.Errorf("findings: %s", raw)
	}
	// The model words the answer from the facts.
	if len(f.sent) != 2 || !strings.Contains(f.sent[1], "[problem] Sara Karimi may not use File Share (WebDAV)") {
		t.Errorf("sent: %s", f.sent)
	}
}

func TestCheckStopsBeforeGuessing(t *testing.T) {
	f := asking(t)
	for _, c := range []struct{ question, pick, outcome string }{
		{"Sara needs access, sort it out", pickReply("change", "Sara", ""), "change"},
		{"what is the weather", pickReply("none", "", ""), "cannot"},
		{"why can't Nima log in", pickReply("sign_in", "Nima", ""), "no_person"},
		{"nobody can log in", pickReply("sign_in", "Ali", ""), "no_person"}, // invented
		{"who has the thing", pickReply("who_can", "", ""), "no_feature"},
		{"hello", "no idea", "cannot"}, // the model didn't answer in the form
	} {
		out, raw := f.check(`{"question":"`+c.question+`"}`, c.pick)
		if out["outcome"] != c.outcome || len(out["findings"].([]any)) != 0 || len(f.sent) != 1 {
			t.Errorf("%s: %d calls, %s", c.question, len(f.sent), raw)
		}
	}
}

func TestCheckAsksWhichPerson(t *testing.T) {
	f := asking(t)
	state := &fakeplatform.State{Users: []fakeplatform.User{{Username: "sara.k", Name: "Sara Karimi"}, {Username: "sara.m", Name: "Sara Moradi"}}}
	server := httptest.NewServer(state.Handler())
	t.Cleanup(server.Close)
	f.a.Platform = server.URL
	out, raw := f.check(`{"question":"why can't Sara log in"}`, pickReply("sign_in", "Sara", ""))
	if out["outcome"] != "which_person" || !strings.Contains(raw, `"choices":["Sara Karimi","Sara Moradi"]`) || len(f.sent) != 1 {
		t.Errorf("got %s", raw)
	}
}

func TestCheckRemembersTheEarlierQuestion(t *testing.T) {
	f := asking(t)
	out, raw := f.check(fmt.Sprintf(`{"question":"and what can he use?","chat":%d}`, f.asked("why can't Ali log in")), pickReply("person_access", "Ali", ""))
	if out["person"] != "Ali Rezaei" {
		t.Errorf("got %s", raw)
	}
	if !strings.Contains(f.sent[0], "Earlier question: why can't Ali log in") {
		t.Errorf("sent: %s", f.sent[0])
	}
}

func TestCheckStillShowsFindingsWithoutWording(t *testing.T) {
	f := asking(t)
	for _, second := range []string{"!", "  "} {
		out, raw := f.check(`{"question":"why can't Ali log in"}`, pickReply("sign_in", "Ali", ""), second)
		if out["outcome"] != "checked" || out["answer"] != "" || !strings.Contains(raw, `"code":"disabled"`) {
			t.Errorf("%q: %s", second, raw)
		}
	}
}

func TestCheckWritesOneLogLineWithoutTheQuestion(t *testing.T) {
	f := asking(t)
	f.check(`{"question":"did last night's SECRETWORD backup run?"}`, pickReply("backup", "", ""), "Yes.")
	var lines, message string
	err := f.a.DB.QueryRow(t.Context(), `SELECT count(*)::text, max(message) FROM system_log`).Scan(&lines, &message)
	if err != nil || lines != "1" || !strings.HasPrefix(message, "Checked backup in ") || strings.Contains(message, "SECRETWORD") {
		t.Errorf("log: %v lines=%s %q", err, lines, message)
	}
}

// A request to do something is recognised without asking the model, which
// takes it for a question too often.
func TestCommandsAreNeverChecked(t *testing.T) {
	f := asking(t)
	for _, q := range []string{"Give Sara access to the shared files", "please reset Ali's password", "restart the phone system", "can you add a user called Nima?"} {
		out, raw := f.check(`{"question":"` + q + `"}`)
		if out["outcome"] != "change" || len(f.sent) != 0 {
			t.Errorf("%s: %d calls, %s", q, len(f.sent), raw)
		}
	}
	for _, q := range []string{"Is the disk full?", "why does adding a file fail for Sara", "Updates?", "did the restart work"} {
		if isCommand(q) {
			t.Errorf("%q is a question", q)
		}
	}
}

// A word in the instructions that is also a module's name is picked as the
// feature: "their office system" made "is everything ok?" a check of Office.
func TestThePickPromptNamesNoModuleInPassing(t *testing.T) {
	intro, _, _ := strings.Cut(pickPrompt, "\n")
	if strings.Contains(strings.ToLower(intro), "office") {
		t.Errorf("got %q", intro)
	}
}

// An earlier question's name counts only when this one points back at it.
func TestCheckDoesNotCarryAPersonOverToAnotherQuestion(t *testing.T) {
	f := asking(t)
	for _, q := range []string{"why can't Nima log in", "nobody can log in"} {
		out, raw := f.check(fmt.Sprintf(`{"question":%q,"chat":%d}`, q, f.asked("why can't Ali log in")), pickReply("sign_in", "Ali", ""))
		if out["outcome"] != "no_person" {
			t.Errorf("%s: %s", q, raw)
		}
	}
}

// Questions that begin like a command are still questions.
func TestQuestionsAreNotCommands(t *testing.T) {
	for _, q := range []string{"Give me a list of recent errors", "Can you give me the list of people who have VPN?", "Update available?", "Change in disk space lately?"} {
		if isCommand(q) {
			t.Errorf("%q is a question", q)
		}
	}
	for _, q := range []string{"can you add a user called Nima?", "Could you please restart the wiki?", "disable Reza"} {
		if !isCommand(q) {
			t.Errorf("%q is a command", q)
		}
	}
}
