package app

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"it-platform/ai/internal/doctext"
)

// Picking the parts of a file that bear on a question. A small model on an
// ordinary processor reads slowly, so it can't be given a whole contract.

const (
	documentBudget = doctext.Budget
	maxFileBytes   = doctext.MaxFileBytes
)

type block = doctext.Block

var (
	extract       = doctext.Extract
	blocksOf      = doctext.BlocksOf
	readable      = doctext.Readable
	errNoText     = doctext.ErrNoText
	errUnreadable = doctext.ErrUnreadable
)

var stopWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and are am as at be been being but by can could did do does for from get got had has have he her him his how i if in into is it its may me might must my no not of off on or our out over she should so some than that the their them then there these they this those to too up us was we were what when where which who why will with would you your about any here just need want tell please file document say says`) {
		stopWords[w] = true
	}
}

// terms are the words of a question worth looking for, shortened so that
// "payments" also finds "payment".
func terms(question string) []string {
	words := strings.FieldsFunc(strings.ToLower(question), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
	var out []string
	for _, w := range words {
		if len([]rune(w)) < 2 || stopWords[w] {
			continue
		}
		if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		if !slices.Contains(out, w) && len(out) < 20 {
			out = append(out, w)
		}
	}
	return out
}

// pick returns what the model is given, best matches first, and whether parts
// of the file were left out. A word found in few paragraphs counts for more.
func pick(blocks []block, question string) ([]block, bool) {
	found := terms(question)
	low := make([]string, len(blocks))
	total := 0
	for i, b := range blocks {
		low[i] = strings.ToLower(b.Text)
		total += len([]rune(b.Text))
	}
	score := make([]float64, len(blocks))
	for _, t := range found {
		var in []int
		for i := range low {
			if strings.Contains(low[i], t) {
				in = append(in, i)
			}
		}
		for _, i := range in {
			score[i] += math.Log(1 + float64(len(blocks))/float64(len(in)))
		}
	}
	order := make([]int, len(blocks))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case score[a] > score[b]:
			return -1
		case score[a] < score[b]:
			return 1
		}
		return 0
	})
	// A short file goes whole. Otherwise: the matches, each with the paragraph
	// after it, then the file in order. Room is always kept for its opening,
	// where the parties and the date are and which matching words rarely find.
	want := order
	if total > documentBudget {
		want = nil
		for _, i := range order {
			if score[i] > 0 {
				want = append(want, i)
			}
		}
		for _, i := range slices.Clone(want) {
			if i+1 < len(blocks) {
				want = append(want, i+1)
			}
		}
		for i := range blocks {
			want = append(want, i)
		}
	}
	left := documentBudget
	taken := map[int]bool{}
	var out []block
	opening := total > documentBudget
	if opening {
		left -= len([]rune(blocks[0].Text))
		taken[0] = true
	}
	for _, i := range want {
		n := len([]rune(blocks[i].Text))
		if taken[i] {
			continue
		}
		if n > left {
			break
		}
		taken[i] = true
		left -= n
		out = append(out, blocks[i])
	}
	if opening { // last, so what matched is shown first
		out = append(out, blocks[0])
	}
	return out, len(out) < len(blocks)
}
