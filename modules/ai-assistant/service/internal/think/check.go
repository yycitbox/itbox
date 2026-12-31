package think

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"it-platform/ai/internal/platform"
)

// The opinion is the model's own words. Code can't judge them, but it can see
// when they cite or name something that was never looked at.

var (
	citation   = regexp.MustCompile(`\[\s*\d+(\s*[,،–-]\s*\d+)*\s*\]`)
	listMarker = regexp.MustCompile(`(?m)^\s*\d+[.)]\s`)
	number     = regexp.MustCompile(`\d+(\.\d+)?`)
	comma      = regexp.MustCompile(`(\d)[,٫](\d)`)
	bracketed  = regexp.MustCompile(`^(.*?) \((.*)\)$`)
)

// digits writes Persian and Arabic digits one way.
func digits(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '۰' && r <= '۹':
			return '0' + r - '۰'
		case r >= '٠' && r <= '٩':
			return '0' + r - '٠'
		}
		return r
	}, s)
}

// decimals writes a decimal comma as a point.
func decimals(s string) string { return comma.ReplaceAllString(s, "$1.$2") }

func numbers(s string) []string {
	found := number.FindAllString(s, -1)
	for i, n := range found {
		if v, err := strconv.ParseFloat(n, 64); err == nil {
			found[i] = strconv.FormatFloat(v, 'f', -1, 64)
		}
	}
	return found
}

// whole reports whether part is in s as words of its own, letter for letter.
func whole(s, part string) bool {
	letter := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	for from := 0; ; {
		i := strings.Index(s[from:], part)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(part)
		before, after := []rune(s[:start]), []rune(s[end:])
		if (len(before) == 0 || !letter(before[len(before)-1])) && (len(after) == 0 || !letter(after[0])) {
			return true
		}
		from = start + 1
	}
}

// unchecked reports whether the opinion cites a fact that isn't there, or has
// a number, a person or a feature that is in no fact and not in the question.
func unchecked(opinion, question string, facts []string, people, features []string) bool {
	text, known := digits(opinion), decimals(digits(strings.Join(facts, "\n")+"\n"+question))

	for _, c := range citation.FindAllString(text, -1) {
		for _, n := range numbers(c) {
			if i, err := strconv.Atoi(n); err != nil || i < 1 || i > len(facts) {
				return true
			}
		}
	}
	// Citations go first: the comma in [1,2] is not a decimal one.
	said := decimals(listMarker.ReplaceAllString(citation.ReplaceAllString(text, " "), " "))
	have := numbers(known)
	for _, n := range numbers(said) {
		if !slices.Contains(have, n) {
			return true
		}
	}

	// A person by full or first name, in any case.
	words, seen := " "+strings.Join(platform.Words(text), " ")+" ", " "+strings.Join(platform.Words(known), " ")+" "
	for _, name := range people {
		parts := platform.Words(name)
		if len(parts) == 0 {
			continue
		}
		for _, p := range []string{strings.Join(parts, " "), parts[0]} {
			if strings.Contains(words, " "+p+" ") && !strings.Contains(seen, " "+p+" ") {
				return true
			}
		}
	}
	// A feature only as it is written: "check your email" is not Email.
	lower := strings.ToLower(known)
	for _, name := range features {
		forms := []string{name}
		if m := bracketed.FindStringSubmatch(name); m != nil {
			forms = append(forms, m[1], m[2])
		}
		for _, f := range forms {
			if whole(opinion, f) && !whole(lower, strings.ToLower(f)) {
				return true
			}
		}
	}
	return false
}
