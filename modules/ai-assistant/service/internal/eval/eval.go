// Package eval measures how well a model does the admin checks: the same code
// the service runs, against made-up systems. It is a developer's tool.
package eval

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"time"

	"it-platform/ai/internal/app"
	"it-platform/ai/internal/fakeplatform"
)

//go:embed cases.json
var casesJSON []byte

//go:embed fresh.json
var freshJSON []byte

//go:embed persian.json
var persianJSON []byte

type Case struct {
	State    string `json:"state"`
	Question string `json:"question"`
	Previous string `json:"previous"`
	Outcome  string `json:"outcome"`
	Checkup  string `json:"checkup"`
	Person   string `json:"person"`  // username
	Feature  string `json:"feature"` // module id
	// Words the answer must contain, any case; "a|b" is either.
	Must []string `json:"must"`
}

type Set struct {
	States map[string]*fakeplatform.State `json:"states"`
	Cases  []Case                         `json:"cases"`
}

type Result struct {
	Case                 Case
	Outcome, Name, Facts bool
	Seconds              float64
	Got                  app.Diagnosis
	Error                string
}

func Load() (Set, error) {
	var set Set
	err := json.Unmarshal(casesJSON, &set)
	return set, err
}

// LoadFresh is the second set: never tuned against, so its score shows how the
// model does on questions the prompts weren't written for.
func LoadFresh() (Set, error) { return loadCases(freshJSON) }

// LoadPersian asks in Persian about people with Persian names.
func LoadPersian() (Set, error) { return loadCases(persianJSON) }

func loadCases(raw []byte) (Set, error) {
	set, err := Load()
	if err != nil {
		return set, err
	}
	set.Cases = nil
	err = json.Unmarshal(raw, &set.Cases)
	return set, err
}

func fullName(s *fakeplatform.State, username string) string {
	for _, u := range s.Users {
		if u.Username == username {
			return u.Name
		}
	}
	return ""
}

func moduleName(s *fakeplatform.State, id string) string {
	for _, m := range s.Modules {
		if m.ID == id {
			return m.Name
		}
	}
	return ""
}

func hasAll(answer string, must []string) bool {
	answer = strings.ToLower(answer)
	return !slices.ContainsFunc(must, func(any string) bool {
		return !slices.ContainsFunc(strings.Split(strings.ToLower(any), "|"), func(word string) bool { return strings.Contains(answer, word) })
	})
}

// Run asks every case the way the service would.
func Run(ctx context.Context, engine, tag string, set Set) []Result {
	var results []Result
	for _, c := range set.Cases {
		state := set.States[c.State]
		platform := httptest.NewServer(state.Handler())
		a := app.New(nil)
		a.Engine, a.Platform = engine, platform.URL
		r, _ := http.NewRequestWithContext(ctx, "POST", "/api/ai/check", nil)
		r.AddCookie(&http.Cookie{Name: "itp_session", Value: fakeplatform.AdminSession})
		start := time.Now()
		got, err := a.Diagnose(ctx, r, tag, c.Question, c.Previous)
		res := Result{Case: c, Got: got, Seconds: time.Since(start).Seconds()}
		platform.Close()
		if err != nil {
			res.Error = err.Error()
		} else {
			// Which check was meant matters only when one was to be run.
			res.Outcome = got.Outcome == c.Outcome && (c.Outcome != "checked" || got.Checkup == c.Checkup)
			// A question not checked has nothing to name.
			res.Name = res.Outcome && got.Person == fullName(state, c.Person) && got.Feature == moduleName(state, c.Feature)
			if c.Outcome != "checked" {
				res.Name = res.Outcome
			}
			res.Facts = res.Outcome && hasAll(got.Answer, c.Must)
		}
		results = append(results, res)
		fmt.Printf("  %d/%d %.0fs %s\n", len(results), len(set.Cases), res.Seconds, c.Question)
	}
	return results
}

// Report writes the totals, every wrong case, and every answer: whether an
// answer says something the checks didn't find is judged by a person.
func Report(w io.Writer, results []Result) {
	var check, name, facts int
	var seconds []float64
	for _, r := range results {
		if r.Outcome {
			check++
		}
		if r.Name {
			name++
		}
		if r.Facts {
			facts++
		}
		seconds = append(seconds, r.Seconds)
	}
	slices.Sort(seconds)
	n := len(results)
	if n == 0 {
		return
	}
	fmt.Fprintf(w, "check %d/%d, name %d/%d, facts %d/%d; seconds: median %.0f, slowest %.0f\n",
		check, n, name, n, facts, n, seconds[n/2], seconds[n-1])
	for _, r := range results {
		if !r.Outcome || !r.Name || !r.Facts {
			got, _ := json.Marshal(r.Got)
			fmt.Fprintf(w, "\nWRONG %q (check %v, name %v, facts %v)\n  wanted %s %s %s %s %v\n  got %s %s\n",
				r.Case.Question, r.Outcome, r.Name, r.Facts,
				r.Case.Outcome, r.Case.Checkup, r.Case.Person, r.Case.Feature, r.Case.Must, got, r.Error)
		}
	}
	fmt.Fprintf(w, "\nAnswers, to read by hand:\n")
	for _, r := range results {
		if r.Got.Answer != "" {
			fmt.Fprintf(w, "\n%q\n  %s\n", r.Case.Question, r.Got.Answer)
		}
	}
}
