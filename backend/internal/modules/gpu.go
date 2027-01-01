package modules

// A module may have a service that can use the server's graphics card. The
// administrator switches it on; the module then runs that service with the
// image named for it, through an added Compose file. A card that can't be used
// never stops the module: it runs on the processor and the system log says so.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"it-platform/backend/internal/syslog"
)

// GPU names a module's service that can use an NVIDIA card, and the image that
// can do so.
type GPU struct {
	Service string `yaml:"service"`
	Image   string `yaml:"image"`
}

// gpuKey is set to "1" in a module's stored settings when the card is on. It is
// not a config field, so updates and reinstalls keep it.
const gpuKey = "ITBOX_GPU"

var (
	gpuService = regexp.MustCompile(`^[a-z0-9-]+$`)
	// Both values are written into a Compose file.
	gpuImage = regexp.MustCompile(`^[A-Za-z0-9._/:@-]+$`)
)

func (g GPU) check() error {
	if !gpuService.MatchString(g.Service) || !gpuImage.MatchString(g.Image) {
		return fmt.Errorf("gpu needs a service and an image, got %q and %q", g.Service, g.Image)
	}
	return nil
}

// gpuOverride gives the service the card. The build is dropped: the image named
// here is pulled, never made from the module's folder.
//
// The device files are listed as well as asking the driver for the card: with
// only the request, "systemctl daemon-reload" on the server (an Ubuntu update
// runs it) takes the card away from the running container.
func gpuOverride(g GPU, devices []string) string {
	text := fmt.Sprintf(`services:
  %s:
    image: %s
    build: !reset null
    deploy:
      resources:
        reservations:
          devices:
            - driver: nvidia
              count: all
              capabilities: [gpu]
`, g.Service, g.Image)
	if len(devices) > 0 {
		text += "    devices:\n"
		for _, d := range devices {
			text += "      - " + d + ":" + d + "\n"
		}
	}
	return text
}

// wantsGPU reports whether the card is switched on for a module that can use
// one. Second servers have no card support.
func wantsGPU(manifest *Manifest, config map[string]string, remote bool) bool {
	return manifest.GPU != nil && config[gpuKey] == "1" && !remote
}

// Card is what Docker can do with this server's graphics card.
type Card struct {
	State    string
	Name     string
	MemoryGB float64
	// Devices are the card's files under /dev that a container with it sees.
	Devices []string
}

// Only these reach the Compose file.
var cardDevice = regexp.MustCompile(`^/dev/nvidia([0-9]+|ctl|-modeset|-uvm|-uvm-tools)$`)

const (
	CardNone      = "none"       // no NVIDIA driver
	CardNoToolkit = "no_toolkit" // a driver, but Docker can't use the card
	CardReady     = "ready"
)

// The NVIDIA driver puts this under /proc, which containers see.
var gpuDriverFile = "/proc/driver/nvidia/version"

// detectCard asks only when there is a driver, so a server without a card
// downloads nothing. Of several cards the biggest is reported.
func detectCard(ctx context.Context, driver bool, probe func(context.Context) (string, error)) Card {
	if !driver {
		return Card{State: CardNone}
	}
	out, err := probe(ctx)
	if err != nil {
		log.Printf("graphics card: %v", err)
		return Card{State: CardNoToolkit}
	}
	best := Card{State: CardNoToolkit}
	var devices []string
	for _, line := range strings.Split(out, "\n") {
		if cardDevice.MatchString(line) {
			devices = append(devices, line)
			continue
		}
		name, memory, ok := strings.Cut(line, ",")
		mib, err := strconv.ParseFloat(strings.TrimSpace(memory), 64)
		if gb := math.Round(mib/1024*10) / 10; ok && err == nil && gb > best.MemoryGB {
			best = Card{State: CardReady, Name: strings.TrimSpace(name), MemoryGB: gb}
		}
	}
	if best.State == CardReady {
		best.Devices = devices
	}
	return best
}

// cardCache keeps one answer for a while: finding out runs a container.
type cardCache struct {
	mu   sync.Mutex
	at   time.Time
	card Card
}

func (m *Manager) lookForCard(ctx context.Context) Card {
	m.seenCard.mu.Lock()
	defer m.seenCard.mu.Unlock()
	if time.Since(m.seenCard.at) < time.Minute {
		return m.seenCard.card
	}
	// A first look downloads a small image; a caller that gives up must not
	// stop that and leave a wrong answer behind.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
	defer cancel()
	_, err := os.Stat(gpuDriverFile)
	m.seenCard.card = detectCard(ctx, err == nil, m.docker.GPUProbe)
	m.seenCard.at = time.Now()
	return m.seenCard.card
}

func (m *Manager) card(ctx context.Context) Card {
	if m.DetectCard == nil {
		return Card{State: CardNone}
	}
	return m.DetectCard(ctx)
}

// GPUStatus is how a module stands with the graphics card.
type GPUStatus struct {
	Supported bool
	On        bool
	Active    bool // the module is running on the card, not just meant to
	Changing  bool // the module is being set up, so Active isn't known yet
	Card      Card
}

// GPUError is why the card could not be switched; Message is for the admin.
type GPUError struct {
	Invalid bool // the module can't use a card at all, as opposed to not now
	Message string
}

func (e *GPUError) Error() string { return e.Message }

// The card version of an engine takes over 8 GB, and the disk must not be left
// full: the database is on it too.
const gpuDiskBytes = 10 << 30

// A download of several GB, over whatever line the office has.
const cardPullTime = time.Hour

// onCard reports whether the module was last set up to run on the card. A
// start that fails on the card writes the files again without it.
func (m *Manager) onCard(moduleID string) bool {
	raw, err := os.ReadFile(filepath.Join(m.projectDir(moduleID), "docker-compose.override.yaml"))
	return err == nil && strings.Contains(string(raw), "driver: nvidia")
}

// pullCardImage fetches the card image before anything is stopped, with its own
// time: the caller's is for starting the module.
func (m *Manager) pullCardImage(ctx context.Context, image string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cardPullTime)
	defer cancel()
	if m.docker.HasImage(ctx, image) {
		return nil
	}
	return m.docker.Pull(ctx, image)
}

func (m *Manager) gpuManifest(ctx context.Context, moduleID string) (*Manifest, Status, error) {
	manifest, ok := m.registry.Get(moduleID)
	if !ok || manifest.GPU == nil {
		return nil, Status{}, &GPUError{true, "This module can't use a graphics card."}
	}
	st, installed, err := m.GetInstalled(ctx, moduleID)
	if err != nil {
		return nil, Status{}, err
	}
	_, remote, err := m.placement(ctx, moduleID)
	if err != nil {
		return nil, Status{}, err
	}
	if !installed || remote {
		return nil, Status{}, &GPUError{true, "The module must be installed on this server."}
	}
	return manifest, st, nil
}

// GPUStatus says whether the module can use a card, whether that is on, and
// what the server has.
func (m *Manager) GPUStatus(ctx context.Context, moduleID string) (GPUStatus, error) {
	_, changing := m.inFlight.Load(moduleID) // before the rest is read
	_, st, err := m.gpuManifest(ctx, moduleID)
	var refused *GPUError
	if errors.As(err, &refused) {
		return GPUStatus{Card: Card{State: CardNone}}, nil
	}
	if err != nil {
		return GPUStatus{}, err
	}
	return GPUStatus{
		Supported: true, On: st.Config[gpuKey] == "1", Card: m.card(ctx), Changing: changing,
		Active: !changing && st.Status == "running" && m.onCard(moduleID),
	}, nil
}

// SetGPU switches the card on or off for a module and sets it up again in the
// background. A disabled module stays disabled.
func (m *Manager) SetGPU(ctx context.Context, moduleID string, on bool) error {
	manifest, _, err := m.gpuManifest(ctx, moduleID)
	if err != nil {
		return err
	}
	done, err := m.beginOp(moduleID)
	if err != nil {
		return &GPUError{false, manifest.Name + " is already being changed. Try again in a moment."}
	}
	started := false
	defer func() {
		if !started {
			done()
		}
	}()
	value := "0"
	if on {
		value = "1"
		switch m.card(ctx).State {
		case CardNone:
			return &GPUError{false, "No NVIDIA graphics card or driver was found. Install the NVIDIA driver on the server."}
		case CardNoToolkit:
			return &GPUError{false, "Docker can't use the graphics card. Install the NVIDIA Container Toolkit on the server."}
		}
		freeSpace := m.FreeDisk
		if freeSpace == nil {
			freeSpace = freeDisk
		}
		if free, ok := freeSpace(); ok && free < gpuDiskBytes {
			return &GPUError{false, fmt.Sprintf("The graphics card version needs about %s of free disk space; this server has %s free.", humanMB(gpuDiskBytes), humanMB(free))}
		}
	}
	// Read again: we hold the module now.
	st, _, err := m.GetInstalled(ctx, moduleID)
	if err != nil {
		return err
	}
	var raw []byte
	if err := m.db.QueryRow(ctx, `UPDATE installed_modules SET config = config || jsonb_build_object($2::text, $3::text), updated_at = now() WHERE module_id = $1 RETURNING config`,
		moduleID, gpuKey, value).Scan(&raw); err != nil {
		return fmt.Errorf("save the graphics card setting: %w", err)
	}
	config := map[string]string{}
	if err := json.Unmarshal(raw, &config); err != nil {
		return err
	}
	started = true
	go func() {
		defer done()
		ctx, cancel := longOp()
		defer cancel()
		if err := m.doInstall(ctx, moduleID, manifest, config, st.Status != "stopped"); err != nil {
			m.markError(moduleID, err)
		}
	}()
	return nil
}

const noCardFormat = "The graphics card can't be used, so %s runs on the processor. Reason: %s"

func noCardMessage(name, reason string) string { return fmt.Sprintf(noCardFormat, name, reason) }

func warnNoCard(manifest *Manifest, reason string) {
	log.Print(noCardMessage(manifest.Name, reason))
	syslog.Warn(manifest.ID, noCardFormat, manifest.Name, reason)
}

// whyNot words a card that isn't ready.
func whyNot(c Card) string {
	if c.State == CardNone {
		return "no NVIDIA driver was found"
	}
	return "Docker can't give a container the card"
}

// storedSwitch is a module's saved settings, if the card is wanted for it.
func (m *Manager) storedSwitch(ctx context.Context, manifest *Manifest) (map[string]string, bool) {
	if manifest.GPU == nil {
		return nil, false
	}
	var raw []byte
	if err := m.db.QueryRow(ctx, `SELECT config FROM installed_modules WHERE module_id = $1`, manifest.ID).Scan(&raw); err != nil {
		return nil, false
	}
	config := map[string]string{}
	_, remote, err := m.placement(ctx, manifest.ID)
	if err != nil || json.Unmarshal(raw, &config) != nil || !wantsGPU(manifest, config, remote) {
		return nil, false
	}
	return config, true
}

// canReturnToCard reports whether a module that fell back to the processor can
// go back now, without a long download.
func (m *Manager) canReturnToCard(ctx context.Context, manifest *Manifest) (map[string]string, bool) {
	config, wanted := m.storedSwitch(ctx, manifest)
	if !wanted || m.onCard(manifest.ID) || m.card(ctx).State != CardReady || !m.docker.HasImage(ctx, manifest.GPU.Image) {
		return nil, false
	}
	return config, true
}

// startWithoutCard starts a module that was set up to use the card, without it.
// The setting stays on. It does nothing, and says so, for any other module.
func (m *Manager) startWithoutCard(ctx context.Context, manifest *Manifest, cause error) (bool, error) {
	// The failed start may have used up the time.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
	defer cancel()
	config, wanted := m.storedSwitch(ctx, manifest)
	if !wanted {
		return false, nil
	}
	delete(config, gpuKey) // for this start only
	warnNoCard(manifest, cause.Error())
	return true, m.doInstall(ctx, manifest.ID, manifest, config, true)
}
