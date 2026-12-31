package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"testing"
)

// A big enough server, with a card of the given size.
func carded(gb float64) Hardware {
	return Hardware{MemoryGB: 16, Threads: 8, FreeDiskGB: 100, CardGB: gb}
}

func TestRecommendWithCard(t *testing.T) {
	none := func(Model) bool { return false }
	for _, c := range []struct {
		h    Hardware
		want string
	}{
		{carded(0), "standard"},
		{carded(4), "standard"}, // too small a card to choose by
		{carded(8), "standard"},
		{carded(12), "better"},
		{carded(24), "large"},
		{Hardware{MemoryGB: 8, Threads: 4, FreeDiskGB: 100, CardGB: 12}, "better"},    // the card carries it
		{Hardware{MemoryGB: 64, Threads: 32, FreeDiskGB: 100, CardGB: 8}, "standard"}, // not one that spills out of the card
		{Hardware{MemoryGB: 4, Threads: 4, FreeDiskGB: 100, CardGB: 24}, ""},
	} {
		if got := recommend(c.h, none); got != c.want {
			t.Errorf("%+v: %q, want %q", c.h, got, c.want)
		}
	}
}

func TestLargeNeedsCard(t *testing.T) {
	large, ok := modelByID("large")
	if !ok || large.Tag != "qwen3.5:27b" {
		t.Fatalf("large: %+v", large)
	}
	for card, want := range map[float64]string{0: noCard, 12: noCard, 24: ""} {
		if got := unfit(large, carded(card), false); got != want {
			t.Errorf("card %v: %q, want %q", card, got, want)
		}
	}
	h := carded(24)
	h.FreeDiskGB = 10
	if got := unfit(large, h, false); got != noDisk {
		t.Errorf("little disk: %q", got)
	}
}

// onCard is a platform that answers the card question this way.
func onCard(t *testing.T, f *fixture, status int, answer string) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(adminCookie); r.URL.Path != "/api/modules/ai-assistant/gpu" || err != nil || c.Value != "admin" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(status)
		w.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)
	f.a.Platform = server.URL
}

const cardOn = `{"supported":true,"on":true,"active":true,"state":"ready","name":"RTX","memory_gb":24}`

func TestStatusReadsCard(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		status int
		answer string
		want   string
	}{
		{200, cardOn, "large"},
		{200, `{"supported":true,"on":false,"state":"ready","memory_gb":24}`, "standard"},
		{200, `{"supported":true,"on":true,"state":"no_toolkit","memory_gb":0}`, "standard"},
		// Switched on, but the engine fell back to the processor.
		{200, `{"supported":true,"on":true,"active":false,"state":"ready","memory_gb":24}`, "standard"},
		{404, `not found`, "standard"}, // an older platform
		{200, `nonsense`, "standard"},
	} {
		onCard(t, f, c.status, c.answer)
		if _, s := f.do("GET", "/api/ai/status", "admin", ""); s["recommended"] != c.want {
			t.Errorf("%d %s: recommended %v, want %s", c.status, c.answer, s["recommended"], c.want)
		}
	}
}

func TestChosenModelNoLongerFits(t *testing.T) {
	f := newFixture(t)
	onCard(t, f, 200, cardOn)
	if status, _ := f.do("PUT", "/api/ai/model", "admin", `{"model":"large"}`); status != 204 {
		t.Fatalf("choose large: %d", status)
	}
	onCard(t, f, 200, `{"supported":true,"on":false,"state":"ready","memory_gb":24}`)
	_, s := f.do("GET", "/api/ai/status", "admin", "")
	if s["chosen"] != "large" {
		t.Errorf("chosen: %v", s["chosen"])
	}
	for _, m := range s["models"].([]any) {
		if m := m.(map[string]any); m["id"] == "large" && m["unfit"] != noCard {
			t.Errorf("large: %v", m)
		}
	}
	if status, _ := f.do("PUT", "/api/ai/model", "admin", `{"model":"large"}`); status != 409 {
		t.Errorf("choosing it again: %d", status)
	}
}

// The card image must be the same Ollama as the normal engine.
func TestCardImageMatchesTheEngine(t *testing.T) {
	read := func(path, pattern string) string {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		found := regexp.MustCompile(pattern).FindSubmatch(text)
		if found == nil {
			t.Fatalf("%s: no %s", path, pattern)
		}
		return string(found[1])
	}
	built := read("../../../engine/Dockerfile", `FROM (ollama/ollama:\S+)`)
	card := read("../../../manifest.yaml", `(?m)^  image: "?(ollama/ollama:[^"\s]+)`)
	if built != card {
		t.Errorf("engine %s, card %s", built, card)
	}
}
