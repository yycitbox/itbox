package app

import (
	"slices"
	"testing"
)

func TestMatchPerson(t *testing.T) {
	users := []user{{Username: "sara.k", Name: "Sara Karimi"}, {Username: "sara.m", Name: "Sara Moradi"}, {Username: "ali", Name: "Ali Rezaei"}}
	for _, c := range []struct {
		said, question string
		want           []string
	}{
		{"Sara", "why can't Sara open files", []string{"sara.k", "sara.m"}},
		{"Sara Karimi", "why can't Sara Karimi open files", []string{"sara.k"}},
		{"Sara", "why can't Sara Karimi open files", []string{"sara.k"}}, // the model kept the first name only
		{"sara.m", "what can sara.m use", []string{"sara.m"}},
		{"ali", "Ali can't log in", []string{"ali"}},
		{"Ali", "Ali's password", []string{"ali"}},
		{"Ali", "nobody can log in", nil}, // the model invented the name
		{"Al", "Al can't log in", nil},    // part of a word is not a name
		{"", "why can't Sara log in", nil},
	} {
		if got := matchPerson(users, c.said, c.question); !slices.Equal(got, c.want) {
			t.Errorf("%q in %q: got %q want %q", c.said, c.question, got, c.want)
		}
	}
}
