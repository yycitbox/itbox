package modules

// A module may have a service that can use the server's graphics card. The
// administrator switches it on; the module then runs that service with the
// image named for it, through an added Compose file. A card that can't be used
// never stops the module: it runs on the processor and the system log says so.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"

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
func gpuOverride(g GPU) string {
	return fmt.Sprintf(`services:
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
}

// wantsGPU reports whether the card is switched on for a module that can use
// one. Second servers have no card support.
func wantsGPU(manifest *Manifest, config map[string]string, remote bool) bool {
	return manifest.GPU != nil && config[gpuKey] == "1" && !remote
}

func warnNoCard(manifest *Manifest) {
	syslog.Warn(manifest.ID, "The graphics card can't be used, so %s runs on the processor.", manifest.Name)
}

// startWithoutCard starts a module that was set up to use the card, without it.
// The setting stays on. It does nothing, and says so, for any other module.
func (m *Manager) startWithoutCard(ctx context.Context, manifest *Manifest) (bool, error) {
	if manifest.GPU == nil {
		return false, nil
	}
	var raw []byte
	if err := m.db.QueryRow(ctx, `SELECT config FROM installed_modules WHERE module_id = $1`, manifest.ID).Scan(&raw); err != nil {
		return false, nil
	}
	config := map[string]string{}
	if err := json.Unmarshal(raw, &config); err != nil || !wantsGPU(manifest, config, false) {
		return false, nil
	}
	delete(config, gpuKey) // for this start only
	warnNoCard(manifest)
	return true, m.doInstall(ctx, manifest.ID, manifest, config, true)
}
