package app

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"it-platform/ai/internal/fakeplatform"
)

// thinking is the made-up office with a model that may look further.
func thinking(t *testing.T) *fixture {
	f := asking(t)
	f.tags = `{"name":"qwen3.5:2b"},{"name":"qwen3.5:4b"}`
	if _, err := f.a.DB.Exec(t.Context(), `UPDATE ai_settings SET model = 'standard'`); err != nil {
		t.Fatal(err)
	}
	return f
}

const (
	lookAtHealth = `{"next":"health","args":{},"text":""}`
	enough       = `{"next":"answer","args":{},"text":""}`
)

// stream asks and hands over each line as it arrives.
func (f *fixture) stream(ctx context.Context, token, body string) (*http.Response, chan map[string]any) {
	f.t.Helper()
	req, _ := http.NewRequestWithContext(ctx, "POST", f.api.URL+"/api/ai/think", strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: adminCookie, Value: token})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	lines := make(chan map[string]any, 100)
	go func() {
		defer res.Body.Close()
		defer close(lines)
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			var e map[string]any
			// The line naming the chat is tested with the history.
			if json.Unmarshal(sc.Bytes(), &e) == nil && e["type"] != "chat" {
				lines <- e
			}
		}
	}()
	return res, lines
}

func next(t *testing.T, lines chan map[string]any) string {
	t.Helper()
	select {
	case e := <-lines:
		kind, _ := e["type"].(string)
		return kind
	case <-time.After(5 * time.Second):
		t.Fatal("no line arrived")
		return ""
	}
}

func rest(t *testing.T, lines chan map[string]any) string {
	t.Helper()
	var all []string
	for {
		select {
		case e, ok := <-lines:
			if !ok {
				return strings.Join(all, " ")
			}
			all = append(all, e["type"].(string))
		case <-time.After(10 * time.Second):
			t.Fatalf("the stream did not end: %v", all)
		}
	}
}

// arrive waits, but not for ever. It is used from other goroutines too.
func arrive(t *testing.T, ch chan struct{}) {
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Error("it never happened")
	}
}

func TestThinkStreamsInOrder(t *testing.T) {
	f := thinking(t)
	f.replies = []string{pickReply("not_working", "", "fileshare-webdav"), lookAtHealth, enough, "All is well [1]."}
	arrived := make(chan struct{})
	calls := 0
	f.before = func(*http.Request, string) {
		if calls++; calls == 2 { // the first step of looking
			arrive(t, arrived)
		}
	}
	res, lines := f.stream(t.Context(), "admin", `{"question":"why are the files broken?"}`)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/x-ndjson") ||
		res.Header.Get("X-Accel-Buffering") != "no" || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", res.StatusCode, res.Header)
	}
	if got := next(t, lines); got != "quick" { // while the model is still working
		t.Fatalf("first: %s", got)
	}
	close(arrived)
	if got := rest(t, lines); got != "step facts opinion done" {
		t.Errorf("then: %s", got)
	}
}

func TestThinkNeedsTheAdmin(t *testing.T) {
	f := thinking(t)
	for _, token := range []string{"", "ann"} {
		if status, _ := f.do("POST", "/api/ai/think", token, `{"question":"why"}`); status != 401 {
			t.Errorf("%q: %d", token, status)
		}
	}
}

func TestThinkRefusals(t *testing.T) {
	f := thinking(t)
	f.sent = nil
	_, lines := f.stream(t.Context(), "admin", `{"question":"give Sara access to the files"}`)
	if got := rest(t, lines); got != "refused done" || len(f.sent) != 0 {
		t.Errorf("a command: %s, %d engine calls", got, len(f.sent))
	}
	if status, _ := f.do("POST", "/api/ai/think", "admin", `{"question":" "}`); status != 400 {
		t.Errorf("empty: %d", status)
	}
	f.choose()
	if status, out := f.do("POST", "/api/ai/think", "admin", `{"question":"why"}`); status != 409 || out["detail"] != "too_small" {
		t.Errorf("light: %d %v", status, out)
	}
	if _, s := f.do("GET", "/api/ai/status", "admin", ""); s["think"] != false {
		t.Errorf("status with light: %v", s["think"])
	}
	if _, err := f.a.DB.Exec(t.Context(), `UPDATE ai_settings SET model = 'standard'`); err != nil {
		t.Fatal(err)
	}
	if _, s := f.do("GET", "/api/ai/status", "admin", ""); s["think"] != true {
		t.Errorf("status with standard: %v", s["think"])
	}
}

func TestQuickCheckMissGoesOn(t *testing.T) {
	f := thinking(t)
	f.replies = []string{pickReply("none", "", ""), enough}
	_, lines := f.stream(t.Context(), "admin", `{"question":"who changed something this week?"}`)
	if got := rest(t, lines); got != "no_facts done" {
		t.Errorf("%s", got)
	}
}

func TestQuestionsQueue(t *testing.T) {
	f := thinking(t)
	if _, err := f.a.DB.Exec(t.Context(), `INSERT INTO sessions VALUES ('admin2', 1, now() + interval '1 hour')`); err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}, 10), make(chan struct{})
	f.before = func(*http.Request, string) {
		started <- struct{}{}
		arrive(t, release)
	}
	_, first := f.stream(t.Context(), "admin", `{"question":"first?"}`)
	arrive(t, started)
	_, second := f.stream(t.Context(), "admin2", `{"question":"second?"}`)
	if got := next(t, second); got != "waiting" {
		t.Errorf("second: %s", got)
	}
	if status, out := f.do("POST", "/api/ai/think", "admin", `{"question":"again?"}`); status != 429 || out["detail"] != "busy" {
		t.Errorf("the same person twice: %d %v", status, out)
	}
	close(release)
	for _, lines := range []chan map[string]any{first, second} {
		if got := rest(t, lines); !strings.HasSuffix(got, "done") {
			t.Errorf("%s", got)
		}
	}
}

func TestStopCancelsTheEngine(t *testing.T) {
	f := thinking(t)
	started, cancelled := make(chan struct{}), make(chan struct{})
	f.before = func(r *http.Request, _ string) {
		close(started)
		<-r.Context().Done()
		close(cancelled)
	}
	ctx, stop := context.WithCancel(t.Context())
	f.stream(ctx, "admin", `{"question":"why?"}`)
	arrive(t, started)
	stop()
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the model went on")
	}
	f.mu.Lock()
	f.before = nil
	f.mu.Unlock()
	f.replies = []string{pickReply("none", "", ""), enough}
	var got string
	for range 100 { // the stopped question lets go a moment later
		res, lines := f.stream(t.Context(), "admin", `{"question":"and now?"}`)
		if res.StatusCode == 200 {
			got = rest(t, lines)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got != "no_facts done" {
		t.Errorf("the next question: %q", got)
	}
}

func TestContextSize(t *testing.T) {
	f := thinking(t)
	office := f.a.Platform
	var card bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/modules/ai-assistant/gpu" {
			if card {
				io.WriteString(w, cardOn)
			} else {
				w.WriteHeader(http.StatusNotFound)
			}
			return
		}
		req, _ := http.NewRequest(r.Method, office+r.URL.RequestURI(), nil)
		req.Header = r.Header
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return
		}
		defer res.Body.Close()
		w.WriteHeader(res.StatusCode)
		io.Copy(w, res.Body)
	}))
	t.Cleanup(server.Close)
	f.a.Platform = server.URL

	sizes := func() map[int]bool {
		found := map[int]bool{}
		for _, body := range f.sent {
			var sent struct {
				Options struct {
					NumCtx int `json:"num_ctx"`
				}
			}
			json.Unmarshal([]byte(body), &sent)
			found[sent.Options.NumCtx] = true
		}
		f.sent = nil
		return found
	}
	ask := func(want int) {
		t.Helper()
		f.sent = nil
		f.replies = []string{pickReply("backup", "", ""), enough, "Fine [1]."}
		_, lines := f.stream(t.Context(), "admin", `{"question":"did the backup run?"}`)
		rest(t, lines)
		if got := sizes(); len(got) != 1 || !got[want] {
			t.Errorf("sizes %v, want %d", got, want)
		}
	}
	ask(8000)
	card = true
	ask(16000)
	f.choose() // the light model keeps its small memory
	f.replies = []string{pickReply("backup", "", ""), "Fine."}
	f.check(`{"question":"did the backup run?"}`, f.replies...)
	if got := sizes(); len(got) != 1 || !got[4096] {
		t.Errorf("light: %v", got)
	}
}

func TestLogNamesToolsNotTheQuestion(t *testing.T) {
	f := thinking(t)
	// A tool no other test uses: the log drops a line it has just written.
	f.replies = []string{pickReply("none", "", ""), `{"next":"updates","args":{},"text":""}`, enough, "Fine [1]."}
	_, lines := f.stream(t.Context(), "admin", `{"question":"is the zebra printer happy?"}`)
	rest(t, lines)
	var message string
	if err := f.a.DB.QueryRow(t.Context(), `SELECT message FROM system_log WHERE message LIKE 'Looked into%'`).Scan(&message); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(message, "updates") || strings.Contains(message, "zebra") {
		t.Errorf("logged %q", message)
	}
}

// The check found its subject, so the model is not offered a question back.
func TestThinkOffersNoQuestionAfterACheck(t *testing.T) {
	f := thinking(t)
	f.replies = []string{pickReply("backup", "", ""), enough, "Yes [1]."}
	var sent []string
	f.before = func(_ *http.Request, body string) { sent = append(sent, body) }
	_, lines := f.stream(t.Context(), "admin", `{"question":"why do they keep failing?"}`)
	rest(t, lines)
	if len(sent) < 2 || strings.Contains(sent[1], `"ask"`) {
		t.Errorf("asking offered: %v", sent)
	}
}

// What the question plainly names is read before the model is asked anything.
func TestThinkReadsWhatIsNamed(t *testing.T) {
	for _, c := range []struct{ question, feature, tool string }{
		{"why can't Sara use the VPN?", "", "vpn"},
		{"چرا سارا با وی‌پی‌ان وصل نمی‌شود؟", "", "vpn"},
		{"I added a second server, why can't I use it?", "", "servers"},
		{"why are the files broken?", "fileshare-webdav", "module_log who_changed"},
		{"did anyone try to get into the admin account?", "", "who_changed"},
		{"آیا کسی سعی کرده وارد حساب مدیر شود؟", "", "who_changed"},
		{"has somebody hacked us?", "", "who_changed"},
		{"how do I stop the sales group from opening files?", "", "guide"},
		{"who is in the sales group?", "", ""},
		{"is anything wrong with the server?", "", ""},
	} {
		f := thinking(t)
		state := &fakeplatform.State{
			Users:      []fakeplatform.User{{Username: "sara.k", Name: "Sara Karimi"}},
			Modules:    []fakeplatform.Module{{ID: "fileshare-webdav", Name: "File Share (WebDAV)", Status: "restarting"}},
			VPN:        fakeplatform.VPN{Available: true, Users: []fakeplatform.VPNUser{{Username: "sara.k", Name: "Sara Karimi"}}},
			Servers:    []fakeplatform.Server{{Name: "hall", Status: "waiting"}},
			ModuleLogs: map[string]string{"fileshare-webdav": "no space left on device\n"},
		}
		server := httptest.NewServer(state.Handler())
		t.Cleanup(server.Close)
		f.a.Platform = server.URL
		pick := pickReply("health", "", "")
		if c.feature != "" {
			pick = pickReply("not_working", "", c.feature)
		}
		f.replies = []string{pick, enough, "Yes [1]."}
		body, _ := json.Marshal(map[string]any{"question": c.question})
		_, lines := f.stream(t.Context(), "admin", string(body))
		var read []string
		for e := range lines {
			if e["type"] == "facts" {
				read = append(read, e["tool"].(string))
			}
		}
		if got := strings.Join(read, " "); got != c.tool {
			t.Errorf("%s: read %q, want %q", c.question, got, c.tool)
		}
	}
}
