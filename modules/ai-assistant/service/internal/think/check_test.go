package think

import "testing"

func TestUnchecked(t *testing.T) {
	facts := []string{
		"Disk space has a problem: 94% used, 4.1 GB free.",
		"The account of Sara Karimi is locked.",
		"File Share (WebDAV) is running, version 1.0.0.",
	}
	people := []string{"Sara Karimi", "Ben Ode", "بن کریمی"}
	features := []string{"Wiki", "Email", "File Share (WebDAV)", "Chat"}
	for _, c := range []struct {
		opinion, question string
		want              bool
	}{
		{"The disk is almost full [1].", "", false},
		{"See [1][3] and [2, 3].", "", false},
		{"See [1,2] and [1-3] and [۱،۲].", "", false},
		{"See [2,9].", "", true},
		{"Restart it [9].", "", true},
		{"The disk is 94% used [1].", "", false},
		{"The disk is 80% used.", "", true},
		{"دیسک ۹۴٪ پر است.", "", false},
		{"Il reste 4,1 Go.", "", false},
		{"Nothing happened in 30 days.", "what happened in 30 days?", false},
		{"Nothing happened in 30 days.", "", true},
		{"1. Free space.\n2. Start it again.", "", false},
		{"Sara's account is locked.", "", false},
		{"Ben's account is locked.", "", true},
		{"Ben is fine.", "is ben locked?", false},
		{"Sarah should try again.", "", false},
		{"The Wiki is down.", "", true},
		{"The File Share works.", "", false},
		{"WebDAV works.", "", false},
		{"Check your email and chat later.", "", false},
	} {
		if got := unchecked(c.opinion, c.question, facts, people, features); got != c.want {
			t.Errorf("%q (%q): %v", c.opinion, c.question, got)
		}
	}
}
