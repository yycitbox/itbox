package modules

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"it-platform/backend/internal/db"
	"it-platform/backend/internal/docker"
	"it-platform/backend/internal/proxy"
	"it-platform/backend/internal/testdb"

	"gopkg.in/yaml.v3"
)

func TestGPUOverride(t *testing.T) {
	text := gpuOverride(GPU{Service: "engine", Image: "vendor/engine:1"}, nil)
	var doc struct {
		Services map[string]struct {
			Image  string
			Build  yaml.Node
			Deploy struct {
				Resources struct {
					Reservations struct {
						Devices []struct {
							Driver, Count string
							Capabilities  []string
						}
					}
				}
			}
		}
	}
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	s := doc.Services["engine"]
	d := s.Deploy.Resources.Reservations.Devices
	if s.Image != "vendor/engine:1" || len(d) != 1 || d[0].Driver != "nvidia" || d[0].Count != "all" ||
		len(d[0].Capabilities) != 1 || d[0].Capabilities[0] != "gpu" {
		t.Errorf("override:\n%s", text)
	}
	// The normal image is built from source when it isn't published; this one never is.
	if !strings.Contains(text, "build: !reset null") {
		t.Errorf("the build stays:\n%s", text)
	}
}

func TestWantsGPU(t *testing.T) {
	with := &Manifest{GPU: &GPU{Service: "engine", Image: "x"}}
	on := map[string]string{"ITBOX_GPU": "1"}
	for _, c := range []struct {
		manifest *Manifest
		config   map[string]string
		remote   bool
		want     bool
	}{
		{with, on, false, true},
		{&Manifest{}, on, false, false},
		{with, map[string]string{}, false, false},
		{with, map[string]string{"ITBOX_GPU": "0"}, false, false},
		{with, on, true, false},
	} {
		if got := wantsGPU(c.manifest, c.config, c.remote); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestManifestGPU(t *testing.T) {
	load := func(extra string) (*Manifest, error) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte("id: demo\n"+extra), 0644); err != nil {
			t.Fatal(err)
		}
		return LoadManifest(dir)
	}
	if m, err := load(""); err != nil || m.GPU != nil {
		t.Errorf("without gpu: %v %v", m, err)
	}
	if m, err := load("gpu: {service: ai-engine, image: 'ollama/ollama:0.40.17'}\n"); err != nil || m.GPU.Service != "ai-engine" || m.GPU.Image != "ollama/ollama:0.40.17" {
		t.Errorf("with gpu: %v %v", m, err)
	}
	for _, bad := range []string{
		"gpu: {service: ai-engine}\n", "gpu: {image: x}\n",
		"gpu: {service: 'a b', image: x}\n", "gpu: {service: engine, image: \"x\\n    privileged: true\"}\n",
	} {
		if _, err := load(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// gpuModule is a running module that can use a card, with Docker stood in for
// by a script: starting fails while the card override is there and bad exists.
func gpuModule(t *testing.T) (m *Manager, usable *bool, bad string, override func() bool) {
	t.Helper()
	ctx, pool := t.Context(), testdb.New(t)
	if err := db.Migrate(ctx, pool, "", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO installed_modules(module_id,status,config) VALUES ('demo','running','{"ITBOX_GPU":"1"}')`); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("services: {}"), 0644); err != nil {
		t.Fatal(err)
	}
	manifest := &Manifest{ID: "demo", Name: "Demo", Version: "1.0.0", ComposeFile: "compose.yaml", Dir: dir, GPU: &GPU{Service: "engine", Image: "vendor/engine:1"}}
	usable = new(bool)
	*usable = true
	m = &Manager{proxy: proxy.NewManager(nil, t.TempDir(), "fixture"), db: pool, docker: &docker.Client{}, dataDir: t.TempDir(),
		registry: &Registry{byID: map[string]*Manifest{"demo": manifest}}, DetectCard: func(context.Context) Card {
			if *usable {
				return Card{State: CardReady}
			}
			return Card{State: CardNoToolkit}
		}}
	bin := t.TempDir()
	bad = filepath.Join(bin, "bad")
	stub := "#!/bin/sh\nif [ \"$1\" = compose ] && [ -f " + bad + " ] && [ -f docker-compose.override.yaml ]; then exit 1; fi\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/bin:/usr/bin")
	return m, usable, bad, func() bool {
		_, err := os.Stat(filepath.Join(m.projectDir("demo"), "docker-compose.override.yaml"))
		return err == nil
	}
}

func (m *Manager) installGPUFixture(t *testing.T) error {
	t.Helper()
	manifest, _ := m.registry.Get("demo")
	return m.doInstall(t.Context(), "demo", manifest, map[string]string{"ITBOX_GPU": "1"}, true)
}

func gpuSetting(t *testing.T, m *Manager) string {
	t.Helper()
	st, _, err := m.GetInstalled(t.Context(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	return st.Config["ITBOX_GPU"] + " " + st.Status
}

func TestCardIsUsedWhenItWorks(t *testing.T) {
	m, _, _, override := gpuModule(t)
	if err := m.installGPUFixture(t); err != nil {
		t.Fatal(err)
	}
	if !override() || gpuSetting(t, m) != "1 running" {
		t.Errorf("override %v, %s", override(), gpuSetting(t, m))
	}
}

// A card that cannot be used must not leave the module stopped.
func TestNoUsableCardRunsOnTheProcessor(t *testing.T) {
	m, usable, _, override := gpuModule(t)
	*usable = false
	if err := m.installGPUFixture(t); err != nil {
		t.Fatal(err)
	}
	if override() || gpuSetting(t, m) != "1 running" {
		t.Errorf("override %v, %s", override(), gpuSetting(t, m))
	}
}

func TestCardThatFailsToStartFallsBack(t *testing.T) {
	m, _, bad, override := gpuModule(t)
	if err := os.WriteFile(bad, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.installGPUFixture(t); err != nil {
		t.Fatal(err)
	}
	if override() || gpuSetting(t, m) != "1 running" {
		t.Errorf("override %v, %s", override(), gpuSetting(t, m))
	}
}

// After a reboot the card can be gone: the files from before no longer start.
func TestEnableFallsBackWhenTheCardBroke(t *testing.T) {
	m, usable, bad, override := gpuModule(t)
	if err := m.installGPUFixture(t); err != nil {
		t.Fatal(err)
	}
	*usable = false
	if err := os.WriteFile(bad, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.Enable(t.Context(), "demo"); err != nil {
		t.Fatal(err)
	}
	if override() || gpuSetting(t, m) != "1 running" {
		t.Errorf("override %v, %s", override(), gpuSetting(t, m))
	}
}

// A container given the card only through the driver request loses it when the
// server reloads its services; one that also lists the device files keeps it.
func TestGPUOverrideListsTheCardDevices(t *testing.T) {
	text := gpuOverride(GPU{Service: "engine", Image: "vendor/engine:1"}, []string{"/dev/nvidia0", "/dev/nvidiactl"})
	var out struct {
		Services map[string]struct {
			Devices []string `yaml:"devices"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	if got, want := out.Services["engine"].Devices, []string{"/dev/nvidia0:/dev/nvidia0", "/dev/nvidiactl:/dev/nvidiactl"}; !reflect.DeepEqual(got, want) {
		t.Errorf("devices = %q, want %q\n%s", got, want, text)
	}
	if without := gpuOverride(GPU{Service: "engine", Image: "vendor/engine:1"}, nil); strings.Contains(without, "    devices:\n      -") || strings.Contains(without, "/dev/") {
		t.Errorf("no device files known, yet some are listed:\n%s", without)
	}
}

func TestDetectCardNotesTheDeviceFiles(t *testing.T) {
	out := "NVIDIA GeForce RTX 3090, 24576\n/dev/nvidia-caps\n/dev/nvidia-modeset\n/dev/nvidia-uvm\n/dev/nvidia-uvm-tools\n/dev/nvidia0\n/dev/nvidia1\n/dev/nvidiactl\n/dev/nvidia0 # x\n"
	c := detectCard(t.Context(), true, func(context.Context) (string, error) { return out, nil })
	want := []string{"/dev/nvidia-modeset", "/dev/nvidia-uvm", "/dev/nvidia-uvm-tools", "/dev/nvidia0", "/dev/nvidia1", "/dev/nvidiactl"}
	if c.State != CardReady || !reflect.DeepEqual(c.Devices, want) {
		t.Errorf("card = %+v, want devices %q", c, want)
	}
}

func TestDetectCard(t *testing.T) {
	ran := false
	probe := func(out string, err error) func(context.Context) (string, error) {
		return func(context.Context) (string, error) { ran = true; return out, err }
	}
	if c := detectCard(t.Context(), false, probe("x, 1", nil)); c.State != CardNone || ran {
		t.Errorf("no driver: %+v, probed %v", c, ran)
	}
	for name, p := range map[string]func(context.Context) (string, error){
		"probe fails":   probe("", errors.New("could not select device driver")),
		"not that form": probe("something else\n", nil),
		"empty":         probe("", nil),
	} {
		if c := detectCard(t.Context(), true, p); c.State != CardNoToolkit {
			t.Errorf("%s: %+v", name, c)
		}
	}
	if c := detectCard(t.Context(), true, probe("NVIDIA GeForce RTX 3090, 24576\n", nil)); !reflect.DeepEqual(c, Card{State: CardReady, Name: "NVIDIA GeForce RTX 3090", MemoryGB: 24}) {
		t.Errorf("one card: %+v", c)
	}
	two := "Tesla T4, 15360\nNVIDIA GeForce RTX 4090, 24564\n"
	if c := detectCard(t.Context(), true, probe(two, nil)); c.Name != "NVIDIA GeForce RTX 4090" || c.MemoryGB != 24 {
		t.Errorf("two cards: %+v", c)
	}
}
