package scan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"it-platform/antivirus/internal/clamd"
	"it-platform/antivirus/internal/dbtest"
	"it-platform/antivirus/internal/store"
)

var ctx = context.Background()

func setup(t *testing.T) *Scanner {
	dir := t.TempDir()
	return &Scanner{
		Engine: clamd.New(clamd.Fake(t)),
		Store:  &store.Store{DB: dbtest.New(t), Dir: dir},
		Spool:  dir,
		Limit:  200 << 20,
	}
}

func check(s *Scanner, body string) Verdict {
	return s.Check(ctx, Source{Kind: "upload", Path: "/alice/a", User: "alice"}, strings.NewReader(body))
}

func left(t *testing.T, s *Scanner) int {
	t.Helper()
	files, err := os.ReadDir(s.Spool)
	if err != nil {
		t.Fatal(err)
	}
	return len(files)
}

func TestCleanLeavesNothing(t *testing.T) {
	s := setup(t)
	if v := check(s, "hello"); v.Verdict != "clean" {
		t.Errorf("got %+v", v)
	}
	if n := left(t, s); n != 0 {
		t.Errorf("%d files left", n)
	}
}

func TestInfectedIsKept(t *testing.T) {
	s := setup(t)
	body := strings.Repeat("x", 100<<10) + "TEST-VIRUS" + strings.Repeat("y", 100<<10)
	if v := check(s, body); v.Verdict != "infected" || v.Threat != "Test.Virus" || !v.Kept {
		t.Fatalf("got %+v", v)
	}
	items, _ := s.Store.List(ctx)
	sum := sha256.Sum256([]byte(body))
	if len(items) != 1 || items[0].SHA256 != hex.EncodeToString(sum[:]) || items[0].Size != int64(len(body)) {
		t.Fatalf("items: %+v", items)
	}
	if got, _ := os.ReadFile(filepath.Join(s.Store.Dir, items[0].File)); string(got) != body {
		t.Error("the copy differs")
	}
}

func TestAllowedHashIsClean(t *testing.T) {
	s := setup(t)
	sum := sha256.Sum256([]byte("TEST-VIRUS"))
	if _, err := s.Store.DB.Exec(ctx, `INSERT INTO av_allowed (sha256, added_by) VALUES ($1, 'admin')`, hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	if v := check(s, "TEST-VIRUS"); v.Verdict != "clean" {
		t.Errorf("got %+v", v)
	}
}

func TestFaultsAreUnscanned(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	s := setup(t)
	s.Engine = clamd.New(addr)
	if v := check(s, "TEST-VIRUS"); v.Verdict != "unscanned" || v.Reason != "unavailable" {
		t.Errorf("engine down: %+v", v)
	}
	s = setup(t)
	if v := check(s, "TEST-REJECT"); v.Verdict != "unscanned" || v.Reason != "rejected" {
		t.Errorf("refused: %+v", v)
	}
}

// A full disk must not turn a known virus into an accepted upload.
func TestNoSpaceForACopyStillBlocks(t *testing.T) {
	s := setup(t)
	s.Spool = "/does/not/exist"
	if v := check(s, "hello"); v.Verdict != "clean" {
		t.Errorf("clean: %+v", v)
	}
	if v := check(s, "TEST-VIRUS"); v.Verdict != "infected" || v.Kept {
		t.Errorf("infected: %+v", v)
	}
	events, _ := s.Store.Events(ctx)
	if len(events) != 1 || events[0].Kind != "infected" || !strings.Contains(events[0].Detail, "no copy") {
		t.Errorf("events: %+v", events)
	}
}

func TestOverLimitIsUnscanned(t *testing.T) {
	s := setup(t)
	s.Limit = 8
	if v := check(s, "123456789 TEST-VIRUS"); v.Verdict != "unscanned" || v.Reason != "too_big" {
		t.Errorf("got %+v", v)
	}
	if v := check(s, "12345678"); v.Verdict != "clean" {
		t.Errorf("exactly the limit: %+v", v)
	}
	if n := left(t, s); n != 0 {
		t.Errorf("%d files left", n)
	}
}

func TestHandlerAndHeaders(t *testing.T) {
	s := setup(t)
	path := "/alice/گزارش 100% #2.txt"
	r := httptest.NewRequest(http.MethodPost, "/scan", strings.NewReader("TEST-VIRUS"))
	r.Header.Set("X-Scan-Source", "upload")
	r.Header.Set("X-Scan-Path", url.PathEscape(path))
	r.Header.Set("X-Scan-User", url.PathEscape("sara karimi"))
	w := httptest.NewRecorder()
	s.Handler()(w, r)
	var v Verdict
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || v.Verdict != "infected" {
		t.Fatalf("%s %v", w.Body, err)
	}
	items, _ := s.Store.List(ctx)
	if len(items) != 1 || items[0].Path != path || items[0].User != "sara karimi" || items[0].Source != "upload" {
		t.Errorf("items: %+v", items)
	}
}
