package modules

import "testing"

func TestVolumeUser(t *testing.T) {
	av := &Manifest{ID: "antivirus", Name: "Antivirus", UsesVolumes: []string{"fileshare-webdav"}}
	if got := volumeUser("fileshare-webdav", []*Manifest{av}); got != "Antivirus" {
		t.Errorf("got %q", got)
	}
	if got := volumeUser("wiki", []*Manifest{av}); got != "" {
		t.Errorf("got %q", got)
	}
}
