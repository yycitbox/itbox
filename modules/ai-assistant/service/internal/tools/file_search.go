package tools

import (
	"context"
	"math"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"it-platform/ai/internal/doctext"
	"it-platform/ai/internal/platform"
)

// Looking inside the person's files. The files are the ones their own session
// lists, and each is fetched with that session, which checks access again.

var staffFileSearch = Tool{
	Name: "file_search", Role: platform.Staff, run: runFileSearch,
	About:  "looks inside your files (PDF, Word, text) for something said in them, such as a date in a contract or an amount on an invoice",
	Params: []Param{{Name: "words", About: "what to look for", Required: true}},
}

const (
	maxListed   = 500 // files looked at, the newest first
	maxOpened   = 200 // of those, how many can be read
	maxHits     = 3
	perHit      = 2   // passages of one file
	passageMax  = 500 // characters
	searchTime  = time.Minute
	keptMax     = 64 << 20 // bytes of text kept in memory
	readAtOnce  = 4
	fileListing = "/api/portal/files/recent?limit=500"
)

// File is one of the person's files.
type File struct {
	Path     string    `json:"name"` // the full path, as the Files page opens it
	Dir      bool      `json:"dir"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

func (f File) Name() string { return path.Base(f.Path) }

// Files is the person's newest files.
func Files(ctx context.Context, s platform.Session) ([]File, error) {
	if err := s.Allowed(ctx, "fileshare-webdav"); err != nil {
		return nil, err
	}
	var page struct {
		Files []File `json:"files"`
	}
	if err := s.JSON(ctx, fileListing, &page); err != nil {
		return nil, err
	}
	files := slices.DeleteFunc(page.Files, func(f File) bool { return f.Dir })
	return files[:min(len(files), maxListed)], nil
}

// ByName is the files whose path holds every word, of the kind asked for.
func ByName(files []File, words []string, ext string) []File {
	if len(words) == 0 {
		return nil
	}
	var found []File
	for _, f := range files {
		low := strings.ToLower(f.Path)
		if (ext == "" || strings.HasSuffix(low, ext)) &&
			!slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(low, strings.ToLower(w)) }) {
			found = append(found, f)
		}
	}
	return found
}

// Hit is a file that says something about what was asked.
type Hit struct {
	File     File
	Passages []string
	words    int // how many of the words asked about it holds
}

// Has reports whether the file holds every one of the words: a file that only
// has some of them is not the one asked for.
func (h Hit) Has(words []string) bool { return h.words >= len(sought(strings.Join(words, " "))) }

// Found is what looking inside came to.
type Found struct {
	Hits []Hit
	// Read of Readable files were read; fewer when there are too many or the
	// time ran out.
	Read, Readable int
}

var searchStop = func() map[string]bool {
	stop := map[string]bool{}
	for _, w := range strings.Fields(`a an and are am as at be been by can could did do does for from get got had has have how i if in into is it its may me might my no not of off on or our she he should so some than that the their them then there these they this those to too up us was we were what when where which who why will with would you your about any here just need want tell please file files document documents search find say says look show give pdf word mine`) {
		stop[w] = true
	}
	return stop
}()

// sought are the words of a question worth looking for.
func sought(question string) []string {
	var out []string
	for _, w := range platform.Words(question) {
		if len([]rune(w)) < 2 || searchStop[w] {
			continue
		}
		if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		if !slices.Contains(out, w) && len(out) < 12 {
			out = append(out, w)
		}
	}
	return out
}

// begins reports whether a word of low starts with w: "end" is in "ends" and
// not in "attend".
func begins(low []string, w string) bool {
	return slices.ContainsFunc(low, func(said string) bool { return strings.HasPrefix(said, w) })
}

// Text kept so that the next question need not fetch the files again. A path is
// the same file for everyone who can see it, and it is looked up only for paths
// the asker's own listing returned.
var kept = struct {
	sync.Mutex
	size int
	byID map[string][]string
}{byID: map[string][]string{}}

func textOf(ctx context.Context, s platform.Session, f File) ([]string, bool) {
	id := s.Base + "\x00" + f.Path + "\x00" + f.Modified.String() + "\x00" + strconv.FormatInt(f.Size, 10)
	kept.Lock()
	blocks, ok := kept.byID[id]
	kept.Unlock()
	if ok {
		// Still asked of the platform: access may have been taken away.
		return blocks, s.Allowed(ctx, "fileshare-webdav") == nil
	}
	data, err := s.Bytes(ctx, "/api/portal/files/download?path="+url.QueryEscape(f.Path), doctext.MaxFileBytes)
	if err != nil {
		return nil, false
	}
	// A scan or a damaged file has no text; that is remembered too.
	found, err := doctext.Extract(ctx, f.Name(), data)
	if err != nil && ctx.Err() != nil {
		return nil, false
	}
	size := len(id)
	for _, b := range found {
		blocks = append(blocks, b.Text)
		size += len(b.Text)
	}
	kept.Lock()
	defer kept.Unlock()
	if kept.size+size > keptMax {
		kept.size, kept.byID = 0, map[string][]string{}
	}
	kept.size += size
	kept.byID[id] = blocks
	return blocks, true
}

// SearchInside looks for the words of a question in the text of the files.
func SearchInside(ctx context.Context, s platform.Session, files []File, question string) Found {
	var readable []File
	for _, f := range files {
		if doctext.Readable(f.Name()) && f.Size <= doctext.MaxFileBytes {
			readable = append(readable, f)
		}
	}
	res := Found{Readable: len(readable)}
	words := sought(question)
	if len(words) == 0 {
		return res
	}
	ctx, cancel := context.WithTimeout(ctx, searchTime)
	defer cancel()

	type read struct {
		blocks []string
		ok     bool
	}
	texts := make([]read, min(len(readable), maxOpened))
	var wait sync.WaitGroup
	turn := make(chan struct{}, readAtOnce)
	for i := range texts {
		wait.Add(1)
		turn <- struct{}{}
		go func() {
			defer func() { <-turn; wait.Done() }()
			if ctx.Err() == nil {
				texts[i].blocks, texts[i].ok = textOf(ctx, s, readable[i])
			}
		}()
	}
	wait.Wait()

	// A word few files hold says more than one they all hold.
	said := make([][]string, len(texts))
	in := map[string]int{}
	for i, t := range texts {
		if !t.ok {
			continue
		}
		res.Read++
		said[i] = platform.Words(readable[i].Name() + " " + strings.Join(t.blocks, " "))
		for _, w := range words {
			if begins(said[i], w) {
				in[w]++
			}
		}
	}
	worth := func(low []string) (score float64, n int) {
		for _, w := range words {
			if begins(low, w) {
				score += math.Log(1 + float64(res.Read)/float64(in[w]))
				n++
			}
		}
		return score, n
	}
	type scored struct {
		Hit
		score float64
	}
	var all []scored
	best := 0.0
	for i, t := range texts {
		if !t.ok {
			continue
		}
		score, n := worth(said[i])
		name, _ := worth(platform.Words(readable[i].Name()))
		if n == 0 {
			continue
		}
		score += name
		best = max(best, score)
		all = append(all, scored{Hit{File: readable[i], words: n, Passages: passages(t.blocks, words, worth)}, score})
	}
	slices.SortStableFunc(all, func(a, b scored) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return 0
	})
	for _, h := range all {
		if len(res.Hits) < maxHits && h.score >= best/2 {
			res.Hits = append(res.Hits, h.Hit)
		}
	}
	return res
}

// passages are the paragraphs that hold most of the words, or the file's
// opening when only its name matched.
func passages(blocks, words []string, worth func([]string) (float64, int)) []string {
	type at struct {
		i     int
		score float64
	}
	var found []at
	for i, b := range blocks {
		if score, _ := worth(platform.Words(b)); score > 0 {
			found = append(found, at{i, score})
		}
	}
	slices.SortStableFunc(found, func(a, b at) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return 0
	})
	var out []string
	for _, f := range found[:min(len(found), perHit)] {
		out = append(out, around(blocks[f.i], words))
	}
	if len(out) == 0 && len(blocks) > 0 {
		out = append(out, cut(blocks[0], passageMax))
	}
	return out
}

// around is the part of a long paragraph where the first of the words is.
func around(text string, words []string) string {
	r := []rune(text)
	if len(r) <= passageMax {
		return text
	}
	low := strings.ToLower(text)
	start := 0
	for _, w := range words {
		if i := strings.Index(low, w); i >= 0 {
			start = max(0, len([]rune(low[:i]))-passageMax/2)
			break
		}
	}
	start = min(start, len(r)-passageMax)
	return "…" + string(r[start:start+passageMax]) + "…"
}

func runFileSearch(ctx context.Context, c *call) error {
	if !c.allowed(ctx, "files", "fileshare-webdav") {
		return nil
	}
	files, err := Files(ctx, c.s)
	if err != nil {
		c.failed("files", err)
		return nil
	}
	res := SearchInside(ctx, c.s, files, c.args["words"])
	for _, h := range res.Hits {
		for _, p := range h.Passages {
			c.add(platform.StatusInfo, "file_match", "path", h.File.Path, "name", h.File.Name(), "text", p)
		}
	}
	if len(res.Hits) == 0 {
		c.add(platform.StatusInfo, "no_file_match", "count", strconv.Itoa(res.Read))
	}
	if res.Read < res.Readable {
		c.add(platform.StatusUnknown, "file_search_part", "read", strconv.Itoa(res.Read), "total", strconv.Itoa(res.Readable))
	}
	return ctx.Err()
}
