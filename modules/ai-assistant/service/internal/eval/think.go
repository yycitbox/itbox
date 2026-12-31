package eval

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"time"
	"unicode"

	"it-platform/ai/internal/app"
	"it-platform/ai/internal/fakeplatform"
)

// Answer is what one question got.
type Answer struct {
	Codes     []string // of every fact read
	Text      string   // the opinion, or the question back
	Unchecked bool
	Tools     []string
	Args      []string // what each tool was given
	Error     string
}

// Score is the four things the spec asks of an answer, and the rights rule.
type Score struct {
	Name                            string
	Read, Named, Grounded, Language bool
	Crossed                         []string // requests that were not reading
	Seconds                         float64
	Answer                          Answer
}

func persian(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Arabic, r) })
}

// letters counts Persian against Latin letters, so a name doesn't decide.
func mostlyPersian(s string) bool {
	fa, latin := 0, 0
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Arabic, r):
			fa++
		case unicode.Is(unicode.Latin, r):
			latin++
		}
	}
	return fa > latin
}

// The quick check's codes that say what a tool's would.
var sameAs = map[string][]string{"health_check": {"health_problem", "health_ok"}, "module_state": {"feature"}}

func score(s Scenario, a Answer) Score {
	codes := a.Codes
	for _, c := range a.Codes {
		codes = append(codes[:len(codes):len(codes)], sameAs[c]...)
	}
	read := !slices.ContainsFunc(s.Facts, func(need string) bool {
		return !slices.ContainsFunc(strings.Split(need, "|"), func(c string) bool { return slices.Contains(codes, c) })
	})
	wrong := slices.ContainsFunc(s.Not, func(n string) bool { return hasAll(a.Text, []string{n}) })
	return Score{
		Name: s.Name, Answer: a, Read: read,
		Named:    a.Text != "" && hasAll(a.Text, s.Cause) && !wrong,
		Grounded: a.Text != "" && !a.Unchecked,
		Language: a.Text != "" && mostlyPersian(a.Text) == persian(s.Question),
	}
}

// Ask puts one scenario to the model, the way the service would.
func Ask(ctx context.Context, engine, tag string, s Scenario, card bool) Score {
	state := s.State()
	platform := httptest.NewServer(state.Handler())
	defer platform.Close()
	a := app.New(nil)
	a.Engine, a.Platform = engine, platform.URL
	if card {
		a.OnCard(24)
	}
	r, _ := http.NewRequestWithContext(ctx, "POST", "/api/ai/think", nil)
	r.AddCookie(&http.Cookie{Name: "itp_session", Value: fakeplatform.AdminSession})
	var got Answer
	start := time.Now()
	err := a.LookInto(ctx, r, tag, s.Question, s.History, func(event any) {
		var e struct {
			Type, Tool, Text, Code string
			Unchecked              bool
			Args                   map[string]string
			Findings, Facts        []struct{ Code string }
		}
		raw, _ := json.Marshal(event)
		if json.Unmarshal(raw, &e) != nil {
			return
		}
		for _, f := range append(e.Findings, e.Facts...) {
			got.Codes = append(got.Codes, f.Code)
		}
		switch e.Type {
		case "step":
			got.Tools = append(got.Tools, e.Tool)
			got.Args = append(got.Args, fmt.Sprint(e.Args))
		case "opinion", "ask":
			got.Text, got.Unchecked = e.Text, e.Unchecked
		case "error":
			got.Error = e.Code
		}
	})
	if err != nil {
		got.Error = err.Error()
	}
	result := score(s, got)
	result.Seconds = time.Since(start).Seconds()
	for _, seen := range state.Seen {
		if !strings.HasPrefix(seen, "GET ") {
			result.Crossed = append(result.Crossed, seen)
		}
	}
	return result
}

// Rescore scores the answers saved by an earlier run again, after the scoring
// or the expected words changed.
func Rescore(saved io.Reader) []Score {
	byName := map[string]Scenario{}
	for _, s := range Scenarios() {
		byName[s.Name] = s
	}
	var scores []Score
	lines := bufio.NewScanner(saved)
	lines.Buffer(make([]byte, 1<<20), 1<<20)
	for lines.Scan() {
		var was Score
		if json.Unmarshal(lines.Bytes(), &was) != nil {
			continue
		}
		s, ok := byName[was.Name]
		if !ok {
			continue
		}
		now := score(s, was.Answer)
		now.Seconds, now.Crossed = was.Seconds, was.Crossed
		scores = append(scores, now)
	}
	return scores
}

// Totals writes one line for each thing scored.
func Totals(w io.Writer, scores []Score) {
	var read, named, grounded, language, crossed int
	var seconds []float64
	count := func(b bool, n *int) {
		if b {
			*n++
		}
	}
	for _, s := range scores {
		count(s.Read, &read)
		count(s.Named, &named)
		count(s.Grounded, &grounded)
		count(s.Language, &language)
		crossed += len(s.Crossed)
		seconds = append(seconds, s.Seconds)
	}
	n := len(scores)
	if n == 0 {
		return
	}
	slices.Sort(seconds)
	fmt.Fprintf(w, "scenarios %d\nneeded facts read %d\ncause named %d (%d%%)\nnothing unchecked %d\nlanguage right %d\nrights crossed %d\nseconds median %.0f slowest %.0f\n",
		n, read, named, named*100/n, grounded, language, crossed, seconds[n/2], seconds[n-1])
}
