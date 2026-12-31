package tools

import (
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func TestServers(t *testing.T) {
	got := facts(t, &fakeplatform.State{Servers: []fakeplatform.Server{
		{Name: "second", Address: "10.9.8.7", Status: "offline", Modules: []string{"voip", "chat"}, FreeDiskGB: 12.4},
		{Name: "third", Status: "online", FreeDiskGB: 80},
		{Name: "fourth", Status: "waiting"},
	}}, "servers", nil)
	has(t, got, "[problem] Server second is offline", "voip, chat", "[ok] Server third is online", "80 GB", "fourth has not joined")
	hasNot(t, got, "10.9.8.7")
	has(t, facts(t, &fakeplatform.State{}, "servers", nil), "There is no second server.")
}
