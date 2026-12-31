package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"it-platform/backend/internal/audit"
	"it-platform/backend/internal/docker"
	"it-platform/backend/internal/modules"
	"it-platform/backend/internal/proxy"
)

type gpuFixture struct {
	*adminFixture
	card    modules.Card
	free    int64
	project string // the module's rendered files
}

func newGPUFixture(t *testing.T) *gpuFixture {
	t.Helper()
	f := &gpuFixture{adminFixture: newAdminFixture(t), card: modules.Card{State: modules.CardReady, Name: "RTX", MemoryGB: 24}, free: 100 << 30}
	root := t.TempDir()
	for id, manifest := range map[string]string{
		"ai":    "id: ai\nname: AI\ncompose_file: compose.yaml\ngpu: {service: engine, image: 'vendor/engine:1'}\n",
		"plain": "id: plain\nname: Plain\ncompose_file: compose.yaml\n",
	} {
		dir := filepath.Join(root, id)
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{"manifest.yaml": manifest, "compose.yaml": "services: {}"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	reg, err := modules.NewRegistry(root)
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	m, err := modules.NewManager(t.Context(), reg, &docker.Client{}, proxy.NewManager(nil, t.TempDir(), "fixture"), f.s.DB, data, "localhost", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	m.DetectCard = func(context.Context) modules.Card { return f.card }
	m.FreeDisk = func() (int64, bool) { return f.free, true }
	f.s.Modules, f.s.Registry = m, reg
	f.router = NewRouter(f.s)
	f.project = filepath.Join(data, "ai")
	bin := t.TempDir() // the only docker these tests run does nothing
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, id := range []string{"ai", "plain"} {
		if _, err := f.s.DB.Exec(t.Context(), `INSERT INTO installed_modules(module_id,status) VALUES ($1,'running')`, id); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *gpuFixture) setting(t *testing.T) string {
	t.Helper()
	var s string
	if err := f.s.DB.QueryRow(t.Context(), `SELECT coalesce(config->>'ITBOX_GPU','') || ' ' || status FROM installed_modules WHERE module_id='ai'`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// wait for the background work to write the files.
func (f *gpuFixture) wait(t *testing.T, override bool) {
	t.Helper()
	for range 200 {
		_, errCompose := os.Stat(filepath.Join(f.project, "docker-compose.yaml"))
		_, errCard := os.Stat(filepath.Join(f.project, "docker-compose.override.yaml"))
		if errCompose == nil && (errCard == nil) == override {
			time.Sleep(200 * time.Millisecond) // the status is written after
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the module was not set up again")
}

func TestGPUEndpoints(t *testing.T) {
	f := newGPUFixture(t)
	on, off := `{"on":true}`, `{"on":false}`
	for _, who := range []string{"", "sam"} {
		for _, method := range []string{"GET", "PUT"} {
			body := ""
			if method == "PUT" {
				body = on
			}
			if code, _ := f.call(method, "/api/modules/ai/gpu", f.token[who], body); code != http.StatusUnauthorized {
				t.Errorf("%s as %q: %d", method, who, code)
			}
		}
	}
	if code, body := f.call("GET", "/api/modules/plain/gpu", f.admin, ""); code != 200 || !strings.Contains(body, `"supported":false`) {
		t.Errorf("plain: %d %s", code, body)
	}
	if code, _ := f.call("PUT", "/api/modules/plain/gpu", f.admin, on); code != http.StatusBadRequest {
		t.Errorf("plain on: %d", code)
	}
	code, body := f.call("GET", "/api/modules/ai/gpu", f.admin, "")
	for _, want := range []string{`"supported":true`, `"on":false`, `"active":false`, `"changing":false`, `"state":"ready"`, `"name":"RTX"`, `"memory_gb":24`} {
		if code != 200 || !strings.Contains(body, want) {
			t.Errorf("get: %d %s lacks %s", code, body, want)
		}
	}
	for state, want := range map[string]string{modules.CardNone: "NVIDIA driver", modules.CardNoToolkit: "Container Toolkit"} {
		f.card = modules.Card{State: state}
		if code, body := f.call("PUT", "/api/modules/ai/gpu", f.admin, on); code != http.StatusConflict || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s", state, code, body)
		}
	}
	// The image takes about 8 GB, and the disk must not be left full.
	f.card, f.free = modules.Card{State: modules.CardReady}, 9<<30
	if code, body := f.call("PUT", "/api/modules/ai/gpu", f.admin, on); code != http.StatusConflict || !strings.Contains(body, "10.0 GB") || f.setting(t) != " running" {
		t.Errorf("little disk: %d %s, stored %q", code, body, f.setting(t))
	}
	f.free = 100 << 30

	if code, body := f.call("PUT", "/api/modules/ai/gpu", f.admin, on); code != 200 {
		t.Fatalf("on: %d %s", code, body)
	}
	f.wait(t, true)
	if f.setting(t) != "1 running" {
		t.Errorf("stored %q", f.setting(t))
	}
	// Turning it off needs neither a card nor disk.
	f.card, f.free = modules.Card{State: modules.CardNone}, 0
	if code, body := f.call("PUT", "/api/modules/ai/gpu", f.admin, off); code != 200 {
		t.Fatalf("off: %d %s", code, body)
	}
	f.wait(t, false)
	if f.setting(t) != "0 running" {
		t.Errorf("stored %q", f.setting(t))
	}

	entries, _, err := f.s.Audit.List(t.Context(), auditFilter("set-module-gpu"))
	if err != nil || len(entries) == 0 || entries[0].Target != "ai" {
		t.Errorf("audit: %v %v", entries, err)
	}
}

func TestGPUOnADisabledModuleStaysDisabled(t *testing.T) {
	f := newGPUFixture(t)
	if _, err := f.s.DB.Exec(t.Context(), `UPDATE installed_modules SET status='stopped' WHERE module_id='ai'`); err != nil {
		t.Fatal(err)
	}
	if code, body := f.call("PUT", "/api/modules/ai/gpu", f.admin, `{"on":true}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	f.wait(t, true)
	if f.setting(t) != "1 stopped" {
		t.Errorf("stored %q", f.setting(t))
	}
}

func TestGPUWhileTheModuleIsBusy(t *testing.T) {
	f := newGPUFixture(t)
	// A slow docker keeps the first change going.
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\n/bin/sleep 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if code, body := f.call("PUT", "/api/modules/ai/gpu", f.admin, `{"on":true}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if code, body := f.call("PUT", "/api/modules/ai/gpu", f.admin, `{"on":false}`); code != http.StatusConflict || !strings.Contains(body, "already being changed") {
		t.Errorf("second: %d %s", code, body)
	}
	if f.setting(t) != "1 running" {
		t.Errorf("stored %q", f.setting(t))
	}
	time.Sleep(1500 * time.Millisecond) // let it finish before the database goes
}

func auditFilter(action string) audit.Filter { return audit.Filter{Action: action} }
