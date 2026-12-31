package modules

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func stubDocker(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\n"+script+"\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/bin:/usr/bin")
}

func gpuState(t *testing.T, m *Manager) GPUStatus {
	t.Helper()
	st, err := m.GPUStatus(t.Context(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// The switch being on says nothing about where the engine runs.
func TestStatusSaysWhetherTheCardIsInUse(t *testing.T) {
	m, _, bad, _ := gpuModule(t)
	if err := m.installGPUFixture(t); err != nil {
		t.Fatal(err)
	}
	if st := gpuState(t, m); !st.Active || st.Changing {
		t.Errorf("working card: %+v", st)
	}
	done, err := m.beginOp("demo")
	if err != nil {
		t.Fatal(err)
	}
	if st := gpuState(t, m); st.Active || !st.Changing {
		t.Errorf("while being set up: %+v", st)
	}
	done()
	if err := os.WriteFile(bad, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.installGPUFixture(t); err != nil {
		t.Fatal(err)
	}
	if st := gpuState(t, m); st.Active || !st.On || st.Card.State != CardReady {
		t.Errorf("after falling back: %+v", st)
	}
}

// The card image is several GB; fetching it must not use up the time there is
// to start the module.
func TestSlowDownloadKeepsTheModuleRunning(t *testing.T) {
	m, _, _, override := gpuModule(t)
	stubDocker(t, `[ "$1 $2" = "image inspect" ] && exit 1
[ "$1" = pull ] && sleep 1`)
	manifest, _ := m.registry.Get("demo")
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	if err := m.doInstall(ctx, "demo", manifest, map[string]string{"ITBOX_GPU": "1"}, true); err != nil {
		t.Fatal(err)
	}
	if !override() || gpuSetting(t, m) != "1 running" {
		t.Errorf("override %v, %s", override(), gpuSetting(t, m))
	}
}

func TestFailedDownloadRunsOnTheProcessor(t *testing.T) {
	m, _, _, override := gpuModule(t)
	stubDocker(t, `[ "$1 $2" = "image inspect" ] && exit 1
[ "$1" = pull ] && exit 1`)
	if err := m.installGPUFixture(t); err != nil {
		t.Fatal(err)
	}
	if override() || gpuSetting(t, m) != "1 running" {
		t.Errorf("override %v, %s", override(), gpuSetting(t, m))
	}
}

// One bad start must not keep the module off the card for good.
func TestEnableReturnsToTheCard(t *testing.T) {
	m, _, bad, override := gpuModule(t)
	if err := os.WriteFile(bad, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.installGPUFixture(t); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	if err := m.Enable(t.Context(), "demo"); err != nil {
		t.Fatal(err)
	}
	if !override() || gpuSetting(t, m) != "1 running" {
		t.Errorf("override %v, %s", override(), gpuSetting(t, m))
	}
}

func TestNoCardMessageSaysWhy(t *testing.T) {
	got := noCardMessage("Demo", "compose up: unknown tag !reset")
	if !strings.Contains(got, "Demo runs on the processor") || !strings.Contains(got, "unknown tag !reset") {
		t.Error(got)
	}
}
