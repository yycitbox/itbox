package tools

import (
	"slices"
	"strings"
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func drawer() *fakeplatform.State {
	state := desk()
	state.Staff.Files = []string{"sara.k/budget 2027.txt", "sara.k/scan-7.txt", "shared/holidays.txt"}
	state.Staff.Content = map[string]string{
		"sara.k/budget 2027.txt": "Paper and toner come to 400 dollars.",
		"sara.k/scan-7.txt":      strings.Repeat("General terms and conditions apply to both sides.\n\n", 200) + "The employment contract of Sara ends on 2028-03-31.",
		"shared/holidays.txt":    "The office is closed on 1 January. Please attend the meeting.",
	}
	return state
}

func TestFileSearchReadsInsideFiles(t *testing.T) {
	got := staffRun(t, drawer(), "file_search", map[string]string{"words": "when does my contract end?"})
	has(t, got, "scan-7.txt", "2028-03-31")
	// "end" is not found in "attend", so the holidays are not offered.
	hasNot(t, got, "holidays.txt", "budget")
}

func TestFileSearchSaysWhenNothingMatches(t *testing.T) {
	has(t, staffRun(t, drawer(), "file_search", map[string]string{"words": "parking permit"}), "none of your files")
}

func TestFileSearchNeedsTheFilesFeature(t *testing.T) {
	state := drawer()
	state.Staff.Denied = []string{"fileshare-webdav"}
	hasNot(t, staffRun(t, state, "file_search", map[string]string{"words": "contract"}), "2028-03-31", "scan-7")
}

// What was read for one person is not given to another who has no such file.
func TestFileSearchKeepsNothingForOthers(t *testing.T) {
	staffRun(t, drawer(), "file_search", map[string]string{"words": "contract"})
	other := drawer()
	other.Staff.Files = []string{"shared/holidays.txt"}
	hasNot(t, staffRun(t, other, "file_search", map[string]string{"words": "contract"}), "2028-03-31")
}

func TestFilesByName(t *testing.T) {
	files := []File{{Path: "sara.k/Majid-contract-2026.pdf"}, {Path: "shared/contract template.docx"}, {Path: "sara.k/majid cv.pdf"}}
	names := func(found []File) (out []string) {
		for _, f := range found {
			out = append(out, f.Name())
		}
		return out
	}
	if got := names(ByName(files, []string{"majid", "contract"}, ".pdf")); !slices.Equal(got, []string{"Majid-contract-2026.pdf"}) {
		t.Fatal(got)
	}
	if got := ByName(files, []string{"contract"}, ""); len(got) != 2 {
		t.Fatal(names(got))
	}
	if got := ByName(files, nil, ".pdf"); got != nil {
		t.Fatal("no words must match nothing", names(got))
	}
}
