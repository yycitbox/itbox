package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"it-platform/antivirus/internal/clamd"
	"it-platform/antivirus/internal/dbtest"
	"it-platform/antivirus/internal/scan"
	"it-platform/antivirus/internal/store"
	"it-platform/antivirus/internal/watch"
)

var ctx = context.Background()

type fixture struct {
	t     *testing.T
	api   *httptest.Server
	store *store.Store
	dir   string // the share
}

func setup(t *testing.T) *fixture {
	db := dbtest.New(t)
	if _, err := db.Exec(ctx, `INSERT INTO sessions VALUES ('good', 'boss@example.com')`); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	share, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { share.Close() })
	st := &store.Store{DB: db, Dir: t.TempDir()}
	engine := clamd.New(clamd.Fake(t))
	w := &watch.Watcher{Engine: engine, Store: st, Now: time.Now, Alert: func(string) {}}
	w.Tick(ctx)
	a := &App{DB: db, Store: st, Watcher: w, Share: share,
		Scanner: &scan.Scanner{Engine: engine, Store: st, Spool: st.Dir, Limit: 1 << 20}}
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	return &fixture{t: t, api: srv, store: st, dir: dir}
}

func (f *fixture) call(method, path, session string) (int, map[string]any) {
	f.t.Helper()
	req, _ := http.NewRequest(method, f.api.URL+path, nil)
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "itp_session", Value: session})
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return resp.StatusCode, body
}

func (f *fixture) infect(path string) string {
	f.t.Helper()
	resp, err := http.Post(f.api.URL+"/scan", "application/octet-stream", strings.NewReader("TEST-VIRUS "+path))
	if err != nil {
		f.t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if _, err := f.store.DB.Exec(ctx, `UPDATE av_quarantine SET path = $1`, path); err != nil {
		f.t.Fatal(err)
	}
	items, err := f.store.List(ctx)
	if err != nil || len(items) == 0 {
		f.t.Fatalf("list: %v %v", items, err)
	}
	return "/api/antivirus/quarantine/" + strconv.FormatInt(items[0].ID, 10)
}

func TestAdminOnly(t *testing.T) {
	f := setup(t)
	for _, r := range [][2]string{{"GET", "/api/antivirus/status"}, {"GET", "/api/antivirus/quarantine"},
		{"GET", "/api/antivirus/events"}, {"POST", "/api/antivirus/quarantine/1/restore"}, {"DELETE", "/api/antivirus/quarantine/1"}} {
		for _, session := range []string{"", "wrong"} {
			if code, _ := f.call(r[0], r[1], session); code != http.StatusUnauthorized {
				t.Errorf("%s %s as %q: %d", r[0], r[1], session, code)
			}
		}
	}
	req, _ := http.NewRequest("POST", f.api.URL+"/api/antivirus/quarantine/1/restore", strings.NewReader("a=b"))
	req.AddCookie(&http.Cookie{Name: "itp_session", Value: "good"})
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("form post: %v %v", resp.StatusCode, err)
	}
}

func TestLists(t *testing.T) {
	f := setup(t)
	if code, body := f.call("GET", "/api/antivirus/status", "good"); code != 200 || body["state"] != "working" || body["engine"] != "1.5.5" {
		t.Errorf("status: %d %v", code, body)
	}
	if _, body := f.call("GET", "/api/antivirus/quarantine", "good"); len(body["items"].([]any)) != 0 {
		t.Errorf("empty list: %v", body)
	}
	f.infect("/alice/a.exe")
	_, body := f.call("GET", "/api/antivirus/quarantine", "good")
	it := body["items"].([]any)[0].(map[string]any)
	if it["path"] != "/alice/a.exe" || it["threat"] != "Test.Virus" || it["source"] != "upload" {
		t.Errorf("item: %v", it)
	}
	_, body = f.call("GET", "/api/antivirus/events", "good")
	if len(body["events"].([]any)) != 1 {
		t.Errorf("events: %v", body)
	}
}

func TestRestoreAndDelete(t *testing.T) {
	f := setup(t)
	item := f.infect("/a.txt")
	os.WriteFile(filepath.Join(f.dir, "a.txt"), []byte("newer"), 0o644)
	if code, body := f.call("POST", item+"/restore", "good"); code != 200 || body["path"] != "/a (2).txt" {
		t.Errorf("exists: %d %v", code, body)
	}
	item = f.infect("/c.txt")
	files, _ := f.store.List(ctx)
	os.Remove(filepath.Join(f.store.Dir, files[0].File))
	if code, body := f.call("POST", item+"/restore", "good"); code != 410 || body["detail"] != "The quarantined copy is no longer on this server." {
		t.Errorf("gone: %d %v", code, body)
	}
	if code, _ := f.call("DELETE", item, "good"); code != 204 {
		t.Errorf("delete: %d", code)
	}
	item = f.infect("/b.txt")
	if code, body := f.call("POST", item+"/restore", "good"); code != 200 || body["path"] != "/b.txt" {
		t.Errorf("restore: %d", code)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "b.txt")); err != nil {
		t.Error(err)
	}
}
