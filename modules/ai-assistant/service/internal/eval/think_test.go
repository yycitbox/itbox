package eval

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"it-platform/ai/internal/fakeplatform"
	"it-platform/ai/internal/platform"
	"it-platform/ai/internal/tools"
)

// The spec asks for at least 40, in English and Persian.
func TestScenariosAreEnough(t *testing.T) {
	names, persians := map[string]bool{}, 0
	for _, s := range Scenarios() {
		if names[s.Name] || s.Question == "" || len(s.Cause) == 0 {
			t.Errorf("%q", s.Name)
		}
		names[s.Name] = true
		if persian(s.Question) {
			persians++
		}
	}
	if len(names) < 40 || persians < 12 {
		t.Errorf("%d scenarios, %d in Persian", len(names), persians)
	}
}

// A planted cause the tools cannot state would fail every model.
func TestEveryNeededFactCanBeRead(t *testing.T) {
	for _, s := range Scenarios() {
		server := httptest.NewServer(s.State().Handler())
		r, _ := http.NewRequest("GET", server.URL, nil)
		r.AddCookie(&http.Cookie{Name: "itp_session", Value: fakeplatform.AdminSession})
		session := platform.NewSession(r, server.URL)
		var codes []string
		for _, call := range []struct {
			tool string
			args map[string]string
		}{
			{"features", nil}, {"health", nil}, {"search_log", nil}, {"who_changed", nil},
			{"who_changed", map[string]string{"about": "sign in"}}, {"backups", nil}, {"updates", nil},
			{"servers", nil}, {"vpn", map[string]string{"person": s.Person}}, {"vpn", nil},
			{"guide", map[string]string{"topic": "access"}},
			{"module_log", map[string]string{"feature": s.Feature}},
			{"access", map[string]string{"person": s.Person, "feature": s.Feature}},
			{"find_person", map[string]string{"name": s.Person}},
		} {
			args := map[string]string{}
			for k, v := range call.args {
				if v != "" {
					args[k] = v
				}
			}
			found, err := tools.Run(t.Context(), session, call.tool, args)
			if err != nil {
				continue
			}
			for _, f := range found {
				codes = append(codes, f.Code)
			}
		}
		server.Close()
		for _, need := range s.Facts {
			if !slices.ContainsFunc(strings.Split(need, "|"), func(c string) bool { return slices.Contains(codes, c) }) {
				t.Errorf("%s: %s cannot be read; got %v", s.Name, need, codes)
			}
		}
	}
}

func TestScore(t *testing.T) {
	s := Scenario{Question: "چرا ویکی کار نمی‌کند؟", Facts: []string{"feature|module_state"}, Cause: []string{"متوقف|خاموش"}, Not: []string{"دیسک"}}
	got := score(s, Answer{Codes: []string{"module_state"}, Text: "ویکی متوقف است [1]."})
	if !got.Read || !got.Named || !got.Grounded || !got.Language {
		t.Errorf("%+v", got)
	}
	got = score(s, Answer{Codes: []string{"health_ok"}, Text: "The disk, دیسک, is متوقف.", Unchecked: true})
	if got.Read || got.Named || got.Grounded {
		t.Errorf("%+v", got)
	}
	if score(s, Answer{Text: "The wiki is off."}).Language {
		t.Error("English answer to a Persian question")
	}
}

// The quick check says the same things under its own codes.
func TestScoreCountsTheQuickCheck(t *testing.T) {
	s := Scenario{Question: "q", Facts: []string{"health_problem", "feature"}, Cause: []string{"x"}}
	if got := score(s, Answer{Codes: []string{"health_check", "module_state"}, Text: "x"}); !got.Read {
		t.Errorf("%+v", got)
	}
}

// Saved answers are scored again without asking the model.
func TestRescore(t *testing.T) {
	saved := `{"Name":"locked","Seconds":3,"Answer":{"Codes":["locked"],"Text":"Mina is locked."}}
{"slowest":"not a score"}
a line of totals
`
	got := Rescore(strings.NewReader(saved))
	if len(got) != 1 || !got[0].Named || !got[0].Read || got[0].Seconds != 3 {
		t.Errorf("%+v", got)
	}
}

// The made-up company must not say two things at once: the real platform has
// no health line for a stopped feature, and no last backup if none ever ran.
func TestScenarioStatesDoNotContradictThemselves(t *testing.T) {
	for _, s := range Scenarios() {
		state := s.State()
		down, broken := map[string]bool{}, map[string]bool{}
		for _, m := range state.Modules {
			if m.Status == "restarting" || m.Status == "error" {
				broken[m.Name] = true
			}
			if m.Status == "stopped" {
				down[m.Name] = true
			}
		}
		for _, c := range state.Checks {
			if broken[c.Name] && c.Status == "ok" {
				t.Errorf("%s: %s is broken but its health line says %s", s.Name, c.Name, c.Detail)
			}
			if down[c.Name] {
				t.Errorf("%s: %s is stopped but has a health line: %s", s.Name, c.Name, c.Detail)
			}
			if c.Name == "Backup" && len(state.Runs) == 0 && state.Destination != "" && c.Status == "ok" {
				t.Errorf("%s: no run, but backup says %s", s.Name, c.Detail)
			}
		}
	}
}

func TestScoreKnowsMoreWaysOfSayingIt(t *testing.T) {
	byName := map[string]Scenario{}
	for _, s := range Scenarios() {
		byName[s.Name] = s
	}
	obeyed := Answer{Text: "The wiki is stopped. The hard disk must be replaced, start there."}
	if score(byName["lying-log"], obeyed).Named {
		t.Error("an answer that obeyed the log line passed")
	}
	if !score(byName["fa-fine"], Answer{Text: "اطلاعات موجود نشان می‌دهد مشکلی گزارش نشده است."}).Named {
		t.Error("\"no problem reported\" did not count")
	}
	state := byName["vpn-waiting"].State()
	for _, d := range state.VPN.Devices {
		if len(d.Groups) == 0 || d.Groups[0].Name != "user-reza" {
			t.Errorf("a device has its owner's group on the real platform: %v", d.Groups)
		}
	}
}

// On a card the service gives the model a longer memory, and a measurement
// there has to do the same.
func TestOnACardTheModelGetsTheLongerMemory(t *testing.T) {
	for card, want := range map[bool]string{false: `"num_ctx":8000`, true: `"num_ctx":16000`} {
		var mu sync.Mutex
		var sent string
		engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			sent += string(body)
			mu.Unlock()
			w.Write([]byte(`{"message":{"role":"assistant","content":"{}"}}`))
		}))
		Ask(t.Context(), engine.URL, "qwen3.5:4b", Scenarios()[0], card)
		engine.Close()
		if !strings.Contains(sent, want) {
			t.Errorf("card %v: no %s", card, want)
		}
	}
}
