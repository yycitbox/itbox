package eval

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCasesCoverEverything(t *testing.T) {
	set, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Cases) < 30 {
		t.Errorf("%d cases", len(set.Cases))
	}
	count := map[string]int{}
	for _, c := range set.Cases {
		state, ok := set.States[c.State]
		if !ok {
			t.Fatalf("%q: no state %q", c.Question, c.State)
		}
		if c.Outcome != "checked" {
			count[c.Outcome]++
			continue
		}
		count[c.Checkup]++
		if len(c.Must) == 0 {
			t.Errorf("%q: no words the answer must contain", c.Question)
		}
		if c.Person != "" && fullName(state, c.Person) == "" {
			t.Errorf("%q: no user %q", c.Question, c.Person)
		}
		if c.Feature != "" && moduleName(state, c.Feature) == "" {
			t.Errorf("%q: no module %q", c.Question, c.Feature)
		}
	}
	for _, key := range []string{"sign_in", "cannot_use", "person_access", "who_can", "not_working", "health", "backup", "resources", "errors", "updates", "cannot", "change", "no_person", "which_person"} {
		if count[key] < 2 {
			t.Errorf("%s: %d cases", key, count[key])
		}
	}
}

// engine stands in for the model: it gives the next reply each time.
func engine(t *testing.T, replies ...string) string {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		reply := "nothing"
		if len(replies) > 0 {
			reply, replies = replies[0], replies[1:]
		}
		json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"role": "assistant", "content": reply}})
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func one(t *testing.T, question string) Set {
	set, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range set.Cases {
		if c.Question == question {
			set.Cases = []Case{c}
			return set
		}
	}
	t.Fatalf("no case %q", question)
	return set
}

func TestScoring(t *testing.T) {
	set := one(t, "Ali can't log in")
	right := Run(t.Context(), engine(t, `{"checkup":"sign_in","person":"Ali","feature":""}`, "His account is disabled."), "m", set)[0]
	if !right.Outcome || !right.Name || !right.Facts {
		t.Errorf("right answer: %+v", right)
	}
	wrong := Run(t.Context(), engine(t, `{"checkup":"health","person":"","feature":""}`, "All is well."), "m", set)[0]
	if wrong.Outcome || wrong.Name || wrong.Facts {
		t.Errorf("wrong answer: %+v", wrong)
	}
	var out strings.Builder
	Report(&out, []Result{right, wrong})
	for _, want := range []string{"check 1/2", "name 1/2", "facts 1/2", "WRONG", "All is well."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}
}

func TestLoopReadsThenAnswers(t *testing.T) {
	set := one(t, "Ali can't log in")
	got := RunLoop(t.Context(), engine(t, `{"next":"users","text":""}`, `{"next":"answer","text":"Ali Rezaei is disabled."}`), "m", set)
	if len(got) != 1 || !got[0].Name || !got[0].Facts || got[0].Got.Answer != "Ali Rezaei is disabled." {
		t.Errorf("got %+v", got)
	}
}

// Some refusals say which check they were about; that isn't scored.
func TestScoringARefusal(t *testing.T) {
	set := one(t, "Why can't Bahram log in?")
	got := Run(t.Context(), engine(t, `{"checkup":"sign_in","person":"Bahram","feature":""}`), "m", set)[0]
	if !got.Outcome || !got.Name || !got.Facts {
		t.Errorf("got %+v", got)
	}
}

func TestPersianCasesPointAtRealThings(t *testing.T) {
	set, err := LoadPersian()
	if err != nil || len(set.Cases) < 12 {
		t.Fatal(len(set.Cases), err)
	}
	for _, c := range set.Cases {
		state, ok := set.States[c.State]
		if !ok || c.Person != "" && fullName(state, c.Person) == "" || c.Feature != "" && moduleName(state, c.Feature) == "" {
			t.Errorf("%q points at nothing", c.Question)
		}
	}
}
