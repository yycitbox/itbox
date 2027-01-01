package tools

import (
	"encoding/json"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
)

func TestHowToForEveryMailTask(t *testing.T) {
	// A question about files or the account is not one about mail.
	for topic, not := range map[string]string{
		"how do I use the Shared folder?":         "shared mailbox",
		"how do I change my password?":            "Mail password",
		"how do I get back a deleted file?":       "Empty Trash",
		"how do I delete a folder?":               "New folder",
		"how can I attach a file to a wiki page?": "Attach from Files",
	} {
		hasNot(t, staffRun(t, busy(), "howto", asked(topic)), not)
	}
	for topic, want := range map[string]string{
		"how can I add a new account in mail?":             "Add mailbox",
		"how do I connect another mailbox?":                "Add mailbox",
		"how do I write a new email?":                      "Add Cc or Bcc",
		"how do I save a draft email and continue later?":  "Continue writing",
		"how do I forward an email?":                       "Forward",
		"how do I reply to everyone in an email?":          "Reply all",
		"how do I attach a file to an email?":              "Attach from Files",
		"how do I save an email attachment?":               "Save to Files",
		"how do I add a signature?":                        "Signature",
		"how do I make text bold in an email?":             "Bulleted list",
		"how do I search my mail?":                         "Search mail",
		"how do I delete many emails at once?":             "Select all",
		"how do I get back a deleted email?":               "Trash",
		"how do I empty the spam in my mailbox?":           "Empty Junk",
		"how do I mark an email as unread?":                "Mark unread",
		"how do I move an email to another folder?":        "Move to…",
		"how do I make a folder in my email?":              "New folder",
		"how do I remove a folder in my email?":            "Delete folder",
		"how do I use the shared mailbox?":                 "Answered by",
		"how do I see the whole conversation of an email?": "In this conversation",
		"how do I disconnect my mailbox?":                  "Disconnect",
		"my email password changed, what can I do?":        "Mail password",
		"how do I check for new mail?":                     "Check now",
		"how can AI help me with an email?":                "Fix mistakes",
		"¿cómo añado otro buzón de correo?":                "Add mailbox",
		"comment ajouter une signature à mes courriels ?":  "Signature",
		"چطور یک صندوق ایمیل دیگر اضافه کنم؟":              "Add mailbox",
	} {
		t.Run(topic, func(t *testing.T) {
			got := staffRun(t, busy(), "howto", asked(topic))
			has(t, got, want)
		})
	}
}

// A name in quotes in a mail note is a button or label people look for, so it
// has to be one the pages really show.
func TestMailNotesNameRealButtons(t *testing.T) {
	raw, err := os.ReadFile("../../../../../frontend/src/locales/en.json")
	if err != nil {
		t.Fatal(err)
	}
	var tree map[string]any
	if err := json.Unmarshal(raw, &tree); err != nil {
		t.Fatal(err)
	}
	shown := map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			shown[v] = true
			// "Answered by {name}" is quoted without the name.
			before, _, _ := strings.Cut(v, " {")
			shown[before] = true
		case map[string]any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(tree)
	files, err := howtos.ReadDir("howto")
	if err != nil {
		t.Fatal(err)
	}
	quoted := regexp.MustCompile(`"([^"]+)"`)
	checked := 0
	for _, f := range files {
		if !strings.HasPrefix(f.Name(), "mail-") && f.Name() != "email.md" {
			continue
		}
		text, err := howtos.ReadFile(path.Join("howto", f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range quoted.FindAllStringSubmatch(string(text), -1) {
			checked++
			if !shown[m[1]] {
				t.Errorf("%s names %q, which no page shows", f.Name(), m[1])
			}
		}
	}
	if checked < 30 {
		t.Fatalf("only %d names checked", checked)
	}
}
