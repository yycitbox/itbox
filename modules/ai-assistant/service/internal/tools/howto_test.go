package tools

import "testing"

func asked(topic string) map[string]string { return map[string]string{"topic": topic} }

func TestHowToShareAFile(t *testing.T) {
	without := staffRun(t, desk(), "howto", asked("how can I share a file with Ben?"))
	has(t, without, "Share a file", "Shared", "cannot be shared with one person", "Upload files")
	hasNot(t, without, "Direct Messages")

	chatting := desk()
	chatting.Staff.Running["chat"] = true
	with := staffRun(t, chatting, "howto", asked("how can I share a file with Ben?"))
	has(t, with, "Shared", "Direct Messages")
}

// A way through a feature the person does not have is not offered.
func TestHowToWithoutTheFeature(t *testing.T) {
	denied := desk()
	denied.Staff.Denied = []string{"fileshare-webdav"}
	got := staffRun(t, denied, "howto", asked("share a file"))
	has(t, got, "Files is not available to you")
	hasNot(t, got, "Upload files")
}

func TestHowToFindsTheSubject(t *testing.T) {
	for topic, want := range map[string]string{
		"how do I connect the drive on my computer?": "Connect as a drive",
		"can you delete my contract file?":           "cannot delete",
		"how do I delete a folder?":                  "Trash",
		"how can I get back a deleted file?":         "Restore",
		"how do I change my password?":               "Your account and password",
		"how do I add the calendar to my phone?":     "Subscribe from phone/computer",
		"how do I add contacts to my phone?":         "Add to phone/computer",
		"how can I create a task for someone?":       "New board",
		"how do I write a new wiki page?":            "New page",
		"¿cómo puedo compartir un archivo con Ben?":  "Shared",
		"comment partager un fichier avec Ben ?":     "Shared",
		"چطور یک فایل را با Ben به اشتراک بگذارم؟":   "Shared",
	} {
		has(t, staffRun(t, desk(), "howto", asked(topic)), want)
	}
	has(t, staffRun(t, desk(), "howto", asked("how do I bake bread?")), "no how-to")
}

// Every note's sections fit the limits of one tool, so nothing is cut off.
func TestHowToNotesAreNotCut(t *testing.T) {
	all := desk()
	all.Staff.Running["chat"] = true
	notes, err := howNotes()
	if err != nil || len(notes) == 0 {
		t.Fatal(len(notes), err)
	}
	for _, n := range notes {
		got := staffRun(t, all, "howto", asked(n.title))
		has(t, got, n.title)
		hasNot(t, got, "…", "left out")
	}
}

func TestHowToCoversTheOtherPages(t *testing.T) {
	for topic, want := range map[string]string{
		"how do I send a chat message?":          "Direct Messages",
		"how do I connect my email?":             "Add mailbox",
		"how do I forward my phone calls?":       "Do not disturb",
		"how do I get a meeting transcript?":     "Closed captions",
		"how do I change the language?":          "Your account and password",
		"how do I add contacts to my phone?":     "Add to phone/computer",
		"how do I add the calendar to my phone?": "Subscribe from phone/computer",
	} {
		has(t, staffRun(t, busy(), "howto", asked(topic)), want)
	}
}
