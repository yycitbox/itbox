package version

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// A release must say what it changed, and report its own version: the panel
// compares both against the newest tag.
func TestChangelogMatchesVersion(t *testing.T) {
	log, err := os.ReadFile("../../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	first := regexp.MustCompile(`(?m)^## (.+?)\s*$`).FindSubmatch(log)
	if first == nil || string(first[1]) != Version {
		t.Errorf("the newest section of CHANGELOG.md is %q, Version is %q", first, Version)
	}

	titles := map[string]bool{"Core": true}
	manifests, _ := filepath.Glob("../../../modules/*/manifest.yaml")
	if len(manifests) == 0 {
		t.Fatal("no module manifests found")
	}
	for _, path := range manifests {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if m := regexp.MustCompile(`(?m)^name: (.+?)\s*$`).FindSubmatch(data); m != nil {
			titles[string(m[1])] = true
		}
	}
	for _, m := range regexp.MustCompile(`(?m)^### (.+?)\s*$`).FindAllSubmatch(log, -1) {
		if !titles[string(m[1])] {
			t.Errorf("### %s is neither Core nor a module's name", m[1])
		}
	}
}
