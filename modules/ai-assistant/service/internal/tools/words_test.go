package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The pages word each fact themselves, so every one needs a sentence there.
func TestEveryFactIsWordedForThePage(t *testing.T) {
	raw, err := os.ReadFile("../../../../../frontend/src/locales/en.json")
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		AiThink struct {
			Find, Tool, Value map[string]string
		} `json:"aiThink"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	words := page.AiThink
	holes := regexp.MustCompile(`\{[a-z]+\}`)
	for _, code := range codes {
		text, ok := words.Find[code]
		if !ok {
			t.Errorf("no words for the fact %s", code)
			continue
		}
		// These two hold English the tool put together; a page may leave it out.
		optional := []string{"{looked}", "{filter}"}
		want, got := holes.FindAllString(sentences[code], -1), holes.FindAllString(text, -1)
		for _, h := range got {
			if !slices.Contains(want, h) {
				t.Errorf("%s: %s is never filled", code, h)
			}
		}
		for _, h := range want {
			if !slices.Contains(got, h) && !slices.Contains(optional, h) {
				t.Errorf("%s: %s is missing", code, h)
			}
		}
	}
	for _, tool := range all {
		if words.Tool[tool.Name] == "" {
			t.Errorf("no name for the tool %s", tool.Name)
		}
	}
	values := []string{"running", "stopped", "error", "installing", "not_installed", "off", "daily", "weekly", "local", "aws", "sftp", "online", "offline", "waiting", "nothing"}
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	part := regexp.MustCompile(`(?:c\.read\(ctx, |failed\()"([^"]+)"`)
	for _, name := range sources {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		for _, m := range part.FindAllStringSubmatch(string(text), -1) {
			values = append(values, strings.ReplaceAll(m[1], " ", "_"))
		}
	}
	for _, v := range values {
		if words.Value[v] == "" {
			t.Errorf("no words for the value %s", v)
		}
	}
}
