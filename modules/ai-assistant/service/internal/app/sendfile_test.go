package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func TestAskingForAFile(t *testing.T) {
	for question, want := range map[string]struct {
		words []string
		ext   string
	}{
		"send me Majid contact pdf file":          {[]string{"majid", "contact"}, ".pdf"},
		"Can you send me the majid contract PDF?": {[]string{"majid", "contract"}, ".pdf"},
		"give me Ben's contract file":             {[]string{"ben", "contract"}, ""},
		"find the budget 2027 document":           {[]string{"budget", "2027"}, ""},
		"please send me the file budget.xlsx":     {[]string{"budget"}, ".xlsx"},
		"show me the office lease agreement":      {[]string{"office", "lease", "agreement"}, ""},
	} {
		words, ext, ok := fileAsked(question)
		if !ok || !slices.Equal(words, want.words) || ext != want.ext {
			t.Errorf("%q: %v %q %v", question, words, ext, ok)
		}
	}
	for _, question := range []string{
		"how do I send a file?", "send Ben a message about the file", "send me a summary of the contract file",
		"show me my files", "find the file about parking", "send me today's documents", "summarize the contract file",
		"what does my contract say?", "show me the calendar", "give me the list of files",
	} {
		if words, ext, ok := fileAsked(question); ok {
			t.Errorf("%q taken as a file request: %v %q", question, words, ext)
		}
	}
}

func filed(t *testing.T) (*fixture, *fakeplatform.State) {
	f, state := staffed(t)
	state.Staff.Running["fileshare-webdav"] = true
	state.Staff.Files = []string{"ann/Majid-contract.txt", "ann/scan-7.txt", "ann/notes.txt"}
	state.Staff.Content = map[string]string{
		"ann/Majid-contract.txt": "Majid starts on 1 May.",
		"ann/scan-7.txt":         "Parking permit number 55 for the yard.",
		"ann/notes.txt":          "Buy paper.",
	}
	return f, state
}

// named are the files of the one "files" event.
func named(t *testing.T, events []map[string]any) []string {
	t.Helper()
	for _, e := range events {
		if e["type"] == "files" {
			var out []string
			list, _ := e["files"].([]any)
			for _, x := range list {
				out = append(out, fmt.Sprint(x.(map[string]any)["path"]))
			}
			return out
		}
	}
	t.Fatalf("no files event in %v", events)
	return nil
}

func TestSendingAFileByName(t *testing.T) {
	f, _ := filed(t)
	status, events := f.staffAsk("staff", "send me the majid contract file")
	if status != 200 || kinds(events) != "files done" || !slices.Equal(named(t, events), []string{"ann/Majid-contract.txt"}) {
		t.Fatalf("%d %s %v", status, kinds(events), events)
	}
}

// No name matches: the text inside is searched.
func TestSendingAFileByWhatIsInIt(t *testing.T) {
	f, _ := filed(t)
	_, events := f.staffAsk("staff", "send me the parking permit file")
	if !slices.Equal(named(t, events), []string{"ann/scan-7.txt"}) {
		t.Fatalf("%v", events)
	}
}

func TestSendingAFileThatIsNotTheirs(t *testing.T) {
	f, state := filed(t)
	state.Staff.Files = []string{"ann/notes.txt"}
	_, events := f.staffAsk("staff", "send me the majid contract file")
	if got := named(t, events); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

// When no file says it, the answer is told so rather than left to guess.
func TestAQuestionNoFileAnswersSaysSo(t *testing.T) {
	f, _ := filed(t)
	f.replies = []string{`{"next":"answer","args":{},"text":""}`, "I don't know [1]."}
	_, events := f.staffAsk("staff", "what is the notice period of my lease?")
	if !strings.Contains(fmt.Sprint(events), "no_file_match") {
		t.Fatalf("%s %v", kinds(events), events)
	}
}

// Asking for something to be written is no search of the files.
func TestWritingIsNoFileQuestion(t *testing.T) {
	for _, q := range []string{"help me write my resume", "draft a contract for a cleaner", "write an invoice reminder email", "give me a sample lease agreement", "how do I sign a contract?"} {
		if aboutAFile(q) {
			t.Errorf("%q taken as a file question", q)
		}
		if words, _, ok := fileAsked(q); ok {
			t.Errorf("%q taken as a file request: %v", q, words)
		}
	}
	for _, q := range []string{"when does my contract end?", "what is on the last invoice?", "search my files for the parking permit"} {
		if !aboutAFile(q) {
			t.Errorf("%q not taken as a file question", q)
		}
	}
}
