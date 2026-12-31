package think

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"it-platform/ai/internal/platform"
)

// What the model is sent each time. Its memory is small, so old results are
// shortened; the rules and the question are never cut.

type step struct {
	call  string   // the model's reply
	lines []string // what it was told
}

// near says in words which of the facts' dates are about today: a small model
// cannot tell that 1 January is the day after 31 December.
func (l *looking) near(text string) string {
	today, err := time.Parse(time.DateOnly, l.in.Today)
	if err != nil {
		return text
	}
	for days, word := range map[int]string{-1: "yesterday", 0: "today", 1: "tomorrow"} {
		date := today.AddDate(0, 0, days).Format(time.DateOnly)
		text = strings.ReplaceAll(text, date, date+" ("+word+")")
	}
	return text
}

func line(f Fact, english string) string {
	return fmt.Sprintf("[%d] [%s] %s", f.N, f.Status, english)
}

// size is a safe guess at tokens: three bytes each.
func size(messages []Message) int {
	n := 0
	for _, m := range messages {
		n += len(m.Content) + 16
	}
	return n / 3
}

func problem(line string) bool { return strings.Contains(line, "] [problem] ") }

const shortened = "(other facts shortened)"

func problems(lines []string) []string {
	var kept []string
	for _, l := range lines {
		if problem(l) {
			kept = append(kept, l)
		}
	}
	if len(kept) < len(lines) {
		kept = append(kept, shortened)
	}
	return kept
}

func (l *looking) history() []Message {
	var messages []Message
	turns := l.in.History
	if len(turns) > maxTurns {
		turns = turns[len(turns)-maxTurns:]
	}
	for _, t := range turns {
		answer := []rune(t.Answer)
		if len(answer) > maxSaid {
			answer = answer[:maxSaid]
		}
		messages = append(messages, Message{"user", t.Question}, Message{"assistant", string(answer)})
	}
	return messages
}

// fit builds the messages with less and less of the old until they are small
// enough: old results to their problems, then earlier turns, then everything
// but the problems, then nothing of the old.
func (l *looking) fit(limit int, build func(history []Message, cut func(i int, lines []string) []string) []Message) []Message {
	history, old := l.history(), 0
	level := func(int) int { return 0 }
	cut := func(i int, lines []string) []string {
		switch level(i) {
		case 1:
			return problems(lines)
		case 2:
			return []string{shortened}
		}
		return lines
	}
	messages := build(history, cut)
	// One result at a time, oldest first, down to its problems.
	for ; size(messages) > limit && old <= len(l.steps); old++ {
		done := old
		level = func(i int) int {
			if i <= done {
				return 1
			}
			return 0
		}
		messages = build(history, cut)
	}
	for size(messages) > limit && len(history) > 0 {
		history = history[2:]
		messages = build(history, cut)
	}
	// Still too big: drop whole results, keeping the first ones' problems
	// longest, since they are what the question led to.
	for drop := len(l.steps); size(messages) > limit && drop >= 0; drop-- {
		from := drop
		level = func(i int) int {
			if i >= from {
				return 2
			}
			return 1
		}
		messages = build(history, cut)
	}
	return messages
}

// quickLines are the facts found before the looking.
func (l *looking) quickLines() []string {
	return l.said[:len(l.in.Quick)]
}

func (l *looking) question() string {
	return "QUESTION: " + l.in.Question
}

func (l *looking) stepMessages(system string) []Message {
	return l.fit(l.in.Tokens-stepTokens, func(history []Message, cut func(int, []string) []string) []Message {
		messages := append([]Message{{"system", system}}, history...)
		asked := l.question()
		if persian(l.in.Question) {
			asked += "\n(If you ask something, ask it in Persian.)"
		}
		if quick := cut(-1, l.quickLines()); len(quick) > 0 {
			asked += "\n\nFACTS:\n" + strings.Join(quick, "\n")
		}
		messages = append(messages, Message{"user", asked})
		for i, s := range l.steps {
			messages = append(messages, Message{"assistant", s.call}, Message{"user", strings.Join(cut(i, s.lines), "\n")})
		}
		return messages
	})
}

func (l *looking) opinionMessages() []Message {
	return l.fit(l.in.Tokens-opinionTokens, func(history []Message, cut func(int, []string) []string) []Message {
		lines := cut(-1, l.quickLines())
		for i, s := range l.steps {
			var facts []string
			for _, line := range s.lines {
				if strings.HasPrefix(line, "[") {
					facts = append(facts, line)
				}
			}
			lines = append(lines[:len(lines):len(lines)], cut(i, facts)...)
		}
		prompt := opinionPrompt
		if l.in.Session.Role == platform.Staff {
			prompt = staffOpinionPrompt
		}
		messages := append([]Message{{"system", l.dated(prompt)}}, history...)
		asked := l.question() + "\n\nFACTS:\n" + strings.Join(lines, "\n")
		if persian(l.in.Question) {
			asked += "\n\nWrite your answer in Persian (فارسی)."
		}
		return append(messages, Message{"user", asked})
	})
}

// persian reports whether the question is written in Persian letters.
func persian(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Arabic, r) })
}
