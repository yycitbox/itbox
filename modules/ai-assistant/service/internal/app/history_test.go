package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"it-platform/ai/internal/chats"
	"net/http"
	"strings"
	"testing"
	"time"
)

// post sends a body as a member of staff, or as the administrator for the token
// "admin", and gives the status and every line that came back.
func (f *fixture) post(ctx context.Context, path, token, body string) (int, []map[string]any) {
	f.t.Helper()
	req, _ := http.NewRequestWithContext(ctx, "POST", f.api.URL+path, strings.NewReader(body))
	cookie := employeeCookie
	if token == "admin" {
		cookie = adminCookie
	}
	if token != "" {
		req.AddCookie(&http.Cookie{Name: cookie, Value: token})
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil // the request was given up
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	var all []map[string]any
	for _, l := range strings.Split(string(data), "\n") {
		var e map[string]any
		if json.Unmarshal([]byte(l), &e) == nil {
			all = append(all, e)
		}
	}
	return res.StatusCode, all
}

type saved struct {
	Chat struct {
		ID          int64
		Title, File string
	}
	Messages []struct {
		Question, Answer, State string
		Detail                  map[string]any
	}
	Chats []struct {
		ID    int64
		Title string
	}
}

func (f *fixture) read(path, token string) (int, saved) {
	f.t.Helper()
	req, _ := http.NewRequestWithContext(f.t.Context(), "GET", f.api.URL+path, nil)
	cookie := employeeCookie
	if token == "admin" {
		cookie = adminCookie
	}
	req.AddCookie(&http.Cookie{Name: cookie, Value: token})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close()
	var got saved
	json.NewDecoder(res.Body).Decode(&got)
	return res.StatusCode, got
}

// chatOf is the chat a stream's first line, or a JSON answer, names.
func chatOf(t *testing.T, events []map[string]any) int64 {
	t.Helper()
	if len(events) == 0 || events[0]["chat"] == nil {
		t.Fatalf("no chat named: %v", events)
	}
	return int64(events[0]["chat"].(float64))
}

const staffThinkPath = "/api/portal/ai/think"

func TestChatIsSavedAndContinued(t *testing.T) {
	f, _ := staffed(t)
	f.replies = []string{isWork, enough, "Two weeks before [1]."}
	_, events := f.post(t.Context(), staffThinkPath, "staff", `{"question":"leave?"}`)
	id := chatOf(t, events)
	if events[0]["type"] != "chat" || events[0]["title"] != "leave?" {
		t.Fatal(events)
	}
	status, got := f.read(fmt.Sprintf("/api/portal/ai/chats/%d", id), "staff")
	if status != 200 || len(got.Messages) != 1 {
		t.Fatal(status, got)
	}
	m := got.Messages[0]
	if m.Question != "leave?" || m.Answer != "Two weeks before [1]." || m.State != "done" || len(m.Detail["facts"].([]any)) == 0 {
		t.Fatalf("%+v", m)
	}
	f.sent = nil
	f.replies = []string{isHelp, "Shorter."}
	_, events = f.post(t.Context(), staffThinkPath, "staff", fmt.Sprintf(`{"question":"make it shorter","chat":%d}`, id))
	if chatOf(t, events) != id || !strings.Contains(f.sent[len(f.sent)-1], "Two weeks before [1].") {
		t.Fatal(events, f.sent)
	}
	if _, got = f.read("/api/portal/ai/chats", "staff"); len(got.Chats) != 1 || got.Chats[0].Title != "leave?" {
		t.Fatal(got.Chats)
	}
}

func TestHistoryIsNotTakenFromTheBrowser(t *testing.T) {
	f, _ := staffed(t)
	f.replies = []string{isHelp, "Ok."}
	f.post(t.Context(), staffThinkPath, "staff", `{"question":"shorter","history":[{"question":"q","answer":"INVENTED"}]}`)
	if len(f.sent) == 0 || strings.Contains(strings.Join(f.sent, " "), "INVENTED") {
		t.Fatal(f.sent)
	}
}

func TestAnotherPersonsChat(t *testing.T) {
	f, _ := staffed(t)
	f.replies = []string{isHelp, "Ok."}
	_, events := f.post(t.Context(), staffThinkPath, "staff", `{"question":"mine"}`)
	id := chatOf(t, events)
	path := fmt.Sprintf("/api/portal/ai/chats/%d", id)
	// Ben has the assistant too; cat does not.
	f.a.Platform = serveTest(t, func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(employeeCookie); err == nil && c.Value == "cat" {
			w.WriteHeader(403)
			return
		}
		w.WriteHeader(204)
	})
	f.sent = nil
	for _, who := range []struct{ prefix, token string }{{"/api/portal/ai", "ben"}, {"/api/ai", "admin"}} {
		own := fmt.Sprintf("%s/chats/%d", who.prefix, id)
		if status, _ := f.do("GET", own, who.token, ""); status != 404 {
			t.Errorf("%s reads: %d", who.token, status)
		}
		if status, _ := f.do("PATCH", own, who.token, `{"title":"x"}`); status != 404 {
			t.Errorf("%s renames: %d", who.token, status)
		}
		if status, _ := f.do("DELETE", own, who.token, ""); status != 404 {
			t.Errorf("%s deletes: %d", who.token, status)
		}
		if status, _ := f.post(t.Context(), who.prefix+"/think", who.token, fmt.Sprintf(`{"question":"q","chat":%d}`, id)); status != 404 {
			t.Errorf("%s asks into it: %d", who.token, status)
		}
		if _, got := f.read(who.prefix+"/chats", who.token); len(got.Chats) != 0 {
			t.Errorf("%s lists %v", who.token, got.Chats)
		}
	}
	if len(f.sent) != 0 {
		t.Error("the model was asked", f.sent)
	}
	if status, _ := f.do("GET", path, "", ""); status != 401 {
		t.Error("no session:", status)
	}
	if status, _ := f.do("GET", path, "cat", ""); status != 403 {
		t.Error("no assistant:", status)
	}
	if status, _ := f.do("PATCH", path, "staff", `{"title":"  "}`); status != 400 {
		t.Error("empty name:", status)
	}
	if status, _ := f.do("PATCH", path, "staff", `{"title":" Holiday "}`); status != 204 {
		t.Error("rename:", status)
	}
	if _, got := f.read(path, "staff"); got.Chat.Title != "Holiday" || len(got.Messages) != 1 {
		t.Error(got)
	}
	if status, _ := f.do("DELETE", path, "staff", ""); status != 204 {
		t.Error("delete:", status)
	}
	if status, _ := f.read(path, "staff"); status != 404 {
		t.Error("still there:", status)
	}
}

func TestFailedAndStoppedAnswers(t *testing.T) {
	f, _ := staffed(t)
	f.replies = []string{isHelp, "!"}
	_, events := f.post(t.Context(), staffThinkPath, "staff", `{"question":"fails"}`)
	_, got := f.read(fmt.Sprintf("/api/portal/ai/chats/%d", chatOf(t, events)), "staff")
	if got.Messages[0].State != "error" || got.Messages[0].Detail["code"] != "model" {
		t.Fatalf("%+v", got.Messages[0])
	}

	ctx, cancel := context.WithCancel(t.Context())
	f.before = func(*http.Request, string) {
		cancel()
		time.Sleep(200 * time.Millisecond)
	}
	f.post(ctx, staffThinkPath, "staff", `{"question":"given up"}`)
	f.before = nil
	for until := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		_, list := f.read("/api/portal/ai/chats", "staff")
		_, got := f.read(fmt.Sprintf("/api/portal/ai/chats/%d", list.Chats[0].ID), "staff")
		if got.Chat.Title == "given up" && got.Messages[0].State == "stopped" {
			return
		}
		if time.Now().After(until) {
			t.Fatalf("%+v", got)
		}
	}
}

func TestDeletedWhileAnswering(t *testing.T) {
	f, _ := staffed(t)
	f.replies = []string{isHelp, "Ok."}
	f.before = func(*http.Request, string) {
		if _, err := f.a.DB.Exec(context.Background(), `DELETE FROM ai_chats`); err != nil {
			t.Error(err)
		}
	}
	_, events := f.post(t.Context(), staffThinkPath, "staff", `{"question":"q"}`)
	if kinds(events) != "chat opinion done" {
		t.Fatal(kinds(events), events)
	}
	if _, got := f.read("/api/portal/ai/chats", "staff"); len(got.Chats) != 0 {
		t.Fatal(got.Chats)
	}
}

func TestPlainAskAndFileAskAreSaved(t *testing.T) {
	f := newFixture(t)
	f.choose()
	status, got := f.do("POST", "/api/portal/ai/ask", "ann", `{"question":"leave?"}`)
	if status != 200 || got["chat"] == nil || got["title"] != "leave?" {
		t.Fatal(status, got)
	}
	id := int64(got["chat"].(float64))
	f.sent = nil
	f.do("POST", "/api/portal/ai/ask", "ann", fmt.Sprintf(`{"question":"and part-time?","chat":%d}`, id))
	if !strings.Contains(strings.Join(f.sent, " "), "Three weeks.") {
		t.Fatal("the first answer was not remembered", f.sent)
	}
	_, chat := f.read(fmt.Sprintf("/api/portal/ai/chats/%d", id), "ann")
	if len(chat.Messages) != 2 || chat.Messages[0].Answer != "Three weeks." || chat.Messages[0].Detail["sources"] == nil {
		t.Fatalf("%+v", chat.Messages)
	}
	// Nothing found is an exchange too.
	_, got = f.do("POST", "/api/portal/ai/ask", "ann", `{"question":"parental?"}`)
	if got["chat"] == nil {
		t.Fatal(got)
	}
	if status, _ := f.do("POST", "/api/portal/ai/file-ask", "ann", fmt.Sprintf(`{"question":"q","path":"a.txt","chat":%d}`, 999999)); status != 404 {
		t.Fatal("unknown chat:", status)
	}
}

// A question about a file starts a chat that stays about that file.
func TestFileChatKeepsItsFile(t *testing.T) {
	f := newFixture(t)
	f.choose()
	var asked []string
	f.a.Platform = serveTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/portal/files/download" {
			asked = append(asked, r.URL.Query().Get("path"))
			io.WriteString(w, "Notice period is one month.")
			return
		}
		w.WriteHeader(204)
	})
	status, got := f.do("POST", "/api/portal/ai/file-ask", "ann", `{"question":"notice?","path":"docs/contract.txt"}`)
	if status != 200 || got["chat"] == nil {
		t.Fatal(status, got)
	}
	id := int64(got["chat"].(float64))
	f.do("POST", "/api/portal/ai/file-ask", "ann", fmt.Sprintf(`{"question":"again?","path":"other.txt","chat":%d}`, id))
	_, chat := f.read(fmt.Sprintf("/api/portal/ai/chats/%d", id), "ann")
	if strings.Join(asked, " ") != "docs/contract.txt docs/contract.txt" || chat.Chat.File != "docs/contract.txt" || len(chat.Messages) != 2 || chat.Messages[0].Detail["passages"] == nil {
		t.Fatal(asked, chat)
	}
}

func TestAdminChats(t *testing.T) {
	f := thinking(t)
	f.replies = []string{pickReply("health", "", ""), enough, "All is well [1]."}
	_, events := f.post(t.Context(), "/api/ai/think", "admin", `{"question":"is it healthy?"}`)
	id := chatOf(t, events)
	_, got := f.read(fmt.Sprintf("/api/ai/chats/%d", id), "admin")
	if len(got.Messages) != 1 || got.Messages[0].State != "done" || got.Messages[0].Detail["quick"] == nil {
		t.Fatalf("%+v", got.Messages)
	}
	// The check of a small model is kept whole.
	f.replies = []string{pickReply("health", "", ""), "Fine."}
	status, check := f.do("POST", "/api/ai/check", "admin", fmt.Sprintf(`{"question":"and now?","chat":%d}`, id))
	if status != 200 || check["chat"] == nil {
		t.Fatal(status, check)
	}
	_, got = f.read(fmt.Sprintf("/api/ai/chats/%d", id), "admin")
	if len(got.Messages) != 2 || got.Messages[1].Detail["check"] == nil {
		t.Fatalf("%+v", got.Messages)
	}
	// Staff never see them.
	if _, list := f.read("/api/portal/ai/chats", "ann"); len(list.Chats) != 0 {
		t.Fatal(list.Chats)
	}
}

// Closing the page keeps the question; a question that fails goes back to the
// box it was typed in and leaves nothing behind.
func TestPlainAskWhenThePageCloses(t *testing.T) {
	f := newFixture(t)
	f.choose()
	f.replies = []string{"!"}
	if status, _ := f.do("POST", "/api/portal/ai/ask", "ann", `{"question":"leave?"}`); status != 500 {
		t.Fatal(status)
	}
	if _, list := f.read("/api/portal/ai/chats", "ann"); len(list.Chats) != 0 {
		t.Fatal("a failed question was kept", list.Chats)
	}
	ctx, cancel := context.WithCancel(t.Context())
	f.before = func(*http.Request, string) {
		cancel()
		time.Sleep(300 * time.Millisecond)
	}
	f.post(ctx, "/api/portal/ai/ask", "ann", `{"question":"and then I left"}`)
	f.before = nil
	for until := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, list := f.read("/api/portal/ai/chats", "ann"); len(list.Chats) == 1 {
			_, got := f.read(fmt.Sprintf("/api/portal/ai/chats/%d", list.Chats[0].ID), "ann")
			if got.Messages[0].State == "stopped" && got.Messages[0].Question == "and then I left" {
				return
			}
		}
		if time.Now().After(until) {
			t.Fatal("the question was lost")
		}
	}
}

// What is kept of a file is the little the screen needs, not the file.
func TestSavedChatDoesNotCopyTheFile(t *testing.T) {
	f := newFixture(t)
	f.choose()
	f.a.Platform = serveTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/portal/files/download" {
			for range 20 {
				io.WriteString(w, strings.Repeat("salary ", 30)+"\n\n")
			}
			return
		}
		w.WriteHeader(204)
	})
	_, got := f.do("POST", "/api/portal/ai/file-ask", "ann", `{"question":"salary?","path":"a.txt"}`)
	if got["chat"] == nil || len([]rune(fmt.Sprint(got["passages"]))) < 2000 {
		t.Fatal("the live answer shows what was read", got)
	}
	_, chat := f.read(fmt.Sprintf("/api/portal/ai/chats/%d", int64(got["chat"].(float64))), "ann")
	kept := chat.Messages[0].Detail["passages"].([]any)
	if len(kept) > 3 {
		t.Fatal(len(kept), "passages kept")
	}
	for _, p := range kept {
		if n := len([]rune(p.(map[string]any)["text"].(string))); n > 300 {
			t.Fatal(n, "characters kept of a passage")
		}
	}
}

// A look that was cut off is remembered in sentences, not in codes.
func TestCutOffChecksAreRememberedInWords(t *testing.T) {
	got := turns([]chats.Message{{Question: "q", Detail: chats.Detail{Quick: []Finding{{Status: "problem", Code: "module_state", Params: map[string]string{"module": "Wiki", "status": "stopped"}}}}}}, 6)
	if len(got) != 1 || strings.Contains(got[0].Answer, "module_state") || !strings.Contains(got[0].Answer, "Wiki") {
		t.Fatal(got)
	}
}
