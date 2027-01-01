package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"it-platform/ai/internal/platform"
)

type onDisk struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
	text     string
}

// drive is a platform holding the files.
func drive(t *testing.T, files ...onDisk) (platform.Session, *[]string) {
	t.Helper()
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		switch r.URL.Path {
		case "/api/internal/access":
			w.WriteHeader(204)
		case "/api/portal/files/recent":
			json.NewEncoder(w).Encode(map[string]any{"files": files})
		case "/api/portal/files/search":
			found := []onDisk{}
			for _, f := range files {
				if strings.Contains(f.Name, r.URL.Query().Get("q")) {
					found = append(found, f)
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"results": found})
		case "/api/portal/files/download":
			for _, f := range files {
				if f.Name == r.URL.Query().Get("path") {
					fmt.Fprint(w, f.text)
					return
				}
			}
			w.WriteHeader(404)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: platform.JobCookie, Value: "job_x"})
	return platform.NewSession(r, server.URL), &asked
}

func file(name, text string, age time.Duration) onDisk {
	return onDisk{Name: name, Size: int64(len(text)), Modified: time.Now().Add(-age).UTC().Format(time.RFC3339), text: text}
}

func read(t *testing.T, s platform.Session, args map[string]string) (codes string, found []platform.Finding) {
	t.Helper()
	found, err := Run(context.Background(), s, "documents", args)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, f := range found {
		all = append(all, f.Code+":"+f.Params["name"])
	}
	return strings.Join(all, " "), found
}

func TestDocumentsChangedToday(t *testing.T) {
	s, _ := drive(t, file("alice/new.txt", "The fee is 500.", 0), file("alice/old.txt", "Old.", 30*time.Hour))
	codes, found := read(t, s, map[string]string{"changed": "today"})
	if codes != "document_today:new.txt" || found[0].Params["text"] != "The fee is 500." {
		t.Fatal(codes, found)
	}
	if codes, _ := read(t, s, map[string]string{"changed": "week"}); codes != "document:new.txt document:old.txt" {
		t.Fatal(codes)
	}
	s, _ = drive(t, file("alice/old.txt", "Old.", 30*time.Hour))
	if codes, _ := read(t, s, map[string]string{"changed": "today"}); codes != "no_documents:" {
		t.Fatal(codes)
	}
}

func TestAtMostFiveFilesAndSaysSo(t *testing.T) {
	var files []onDisk
	for i := range 7 {
		files = append(files, file(fmt.Sprintf("alice/%d.txt", i), "Text.", 0))
	}
	s, asked := drive(t, files...)
	codes, found := read(t, s, nil)
	if strings.Count(codes, "document:") != 5 || found[len(found)-1].Code != "document_more" || found[len(found)-1].Params["count"] != "2" {
		t.Fatal(codes)
	}
	if n := strings.Count(strings.Join(*asked, " "), "download"); n != 5 {
		t.Fatal("downloaded", n)
	}
}

func TestFilesThatCannotBeReadAreNamed(t *testing.T) {
	big := file("alice/huge.txt", "x", 0)
	big.Size = 21 << 20
	s, asked := drive(t, file("alice/photo.jpg", "x", 0), big, file("alice/broken.docx", "not a zip", 0), file("alice/empty.txt", "  ", 0))
	codes, _ := read(t, s, nil)
	if codes != "document_kind:photo.jpg document_big:huge.txt document_damaged:broken.docx document_scan:empty.txt" {
		t.Fatal(codes)
	}
	if strings.Contains(strings.Join(*asked, " "), "huge") || strings.Contains(strings.Join(*asked, " "), "photo") {
		t.Fatal("downloaded what it would not read", *asked)
	}
}

func TestEachFileIsDigestedOnItsOwn(t *testing.T) {
	s, _ := drive(t, file("alice/a.txt", strings.Repeat("Alpha says something long. ", 400), 0), file("alice/b.txt", "Beta.", 0))
	var given []string
	s.Digest = func(_ context.Context, name, text string) (string, error) {
		given = append(given, name)
		if len([]rune(text)) > 5000 {
			t.Error("too much at once", len(text))
		}
		return "about " + name, nil
	}
	codes, found := read(t, s, nil)
	if strings.Join(given, ",") != "a.txt,b.txt" || codes != "document_part:a.txt document:b.txt" || found[1].Params["text"] != "about b.txt" {
		t.Fatal(given, codes, found)
	}
}

func TestNamedDocument(t *testing.T) {
	s, _ := drive(t, file("alice/contract.txt", "Ninety days.", 40*24*time.Hour), file("alice/other.txt", "No.", 0))
	if codes, _ := read(t, s, map[string]string{"name": "contract"}); codes != "document:contract.txt" {
		t.Fatal(codes)
	}
}

func TestOneUnreadableFileDoesNotLoseTheRest(t *testing.T) {
	s, _ := drive(t, file("alice/a.txt", "First.", 0), file("alice/b.txt", "Second.", 0))
	s.Digest = func(_ context.Context, name, text string) (string, error) {
		if name == "a.txt" {
			return "", errors.New("the model returned nothing")
		}
		return text, nil
	}
	if codes, _ := read(t, s, nil); codes != "document_unread:a.txt document:b.txt" {
		t.Fatal(codes)
	}
}

// A file changed this evening is changed today, though it is already tomorrow
// in world time.
func TestFileTimesAreInThePersonsZone(t *testing.T) {
	at := time.Now().UTC().Truncate(time.Minute)
	zone := time.FixedZone("far west", -11*3600)
	s, _ := drive(t, onDisk{Name: "alice/a.txt", Size: 1, Modified: at.Format(time.RFC3339), text: "A."})
	s.Zone = zone
	_, found := read(t, s, nil)
	if want := at.In(zone).Format("2006-01-02 15:04"); found[0].Params["at"] != want {
		t.Fatal(found[0].Params["at"], "want", want)
	}
}

// A model given only a time has answered that nothing was changed today.
func TestTodaysFilesAreSaidToBeTodays(t *testing.T) {
	s, _ := drive(t, file("alice/new.txt", "The fee is 500.", 0))
	_, found := read(t, s, map[string]string{"changed": "today"})
	if said := English(found[0]); !strings.Contains(said, "was changed today") {
		t.Fatal(said)
	}
}

// Only the first five unreadable files are named; the rest are still counted.
func TestUnreadableFilesBeyondFiveAreCounted(t *testing.T) {
	var files []onDisk
	for i := range 8 {
		files = append(files, file(fmt.Sprintf("alice/%d.zip", i), "x", 0))
	}
	s, _ := drive(t, files...)
	codes, found := read(t, s, nil)
	last := found[len(found)-1]
	if strings.Count(codes, "document_kind:") != 5 || last.Code != "document_more" || last.Params["count"] != "3" {
		t.Fatal(codes, last)
	}
}
