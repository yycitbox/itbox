package tools

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"it-platform/ai/internal/platform"
)

// A list is one fact, cut with its size said, so that a long one is never
// dropped whole.
const listChars = 320

func joined(items []string) string {
	var kept []string
	length := 0
	for i, item := range items {
		length += utf8.RuneCountInString(item) + 2
		if i > 0 && length > listChars {
			return fmt.Sprintf("%s (and %d more)", strings.Join(kept, ", "), len(items)-i)
		}
		kept = append(kept, item)
	}
	return strings.Join(kept, ", ")
}

// Words that say a file is meant, and not which one; and the kinds of file,
// which narrow a name but are none.
var (
	anyFile = []string{"a", "all", "my", "the", "file", "files", "folder", "folders", "document", "documents", "list"}
	kinds   = []string{"pdf", "doc", "docx", "xlsx", "txt"}
)

// near is whether two words differ by a slip of typing: one letter, or two in
// a long word.
func near(a, b string) bool {
	x, y := []rune(a), []rune(b)
	allowed := 1
	if len(x) >= 7 {
		allowed = 2
	}
	if len(x) < 4 || len(y) < 3 || len(x)-len(y) > allowed || len(y)-len(x) > allowed {
		return false
	}
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(x); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			diagonal, row[j] = row[j], min(row[j]+1, row[j-1]+1, diagonal+cost)
		}
	}
	return row[len(y)] <= allowed
}

// closeTo is whether any wanted word is nearly a word of the name.
func closeTo(wanted []string, name string) bool {
	have := platform.Words(name)
	return slices.ContainsFunc(wanted, func(w string) bool {
		return slices.ContainsFunc(have, func(h string) bool { return near(w, h) })
	})
}

// clock says a time as the server's own, as the calendar does.
func (c *call) clock(at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	// The zone of whoever asks, as "today" is theirs too.
	zone := c.s.Zone
	if zone == nil {
		zone = time.Local
	}
	return t.In(zone).Format("2006-01-02 15:04")
}
