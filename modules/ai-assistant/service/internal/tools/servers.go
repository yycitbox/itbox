package tools

import (
	"context"
	"math"
	"strconv"
	"strings"

	"it-platform/ai/internal/platform"
)

var servers = Tool{
	Name: "servers", Role: platform.Admin, run: runServers,
	About: "the second servers: reachable or not, free disk, what runs on them",
}

func runServers(ctx context.Context, c *call) error {
	var page struct {
		Servers []struct {
			Name       string   `json:"name"`
			Status     string   `json:"status"` // waiting, online, offline
			Modules    []string `json:"modules"`
			FreeDiskGB float64  `json:"free_disk_gb"`
		} `json:"servers"`
	}
	if !c.read(ctx, "servers", "/api/servers", &page) {
		return nil
	}
	for _, s := range page.Servers {
		runs := strings.Join(s.Modules, ", ")
		if runs == "" {
			runs = "nothing"
		}
		switch s.Status {
		case "online":
			c.add(platform.StatusOK, "server_online", "server", s.Name, "free", strconv.Itoa(int(math.Round(s.FreeDiskGB))), "names", runs)
		case "waiting":
			c.add(platform.StatusInfo, "server_waiting", "server", s.Name)
		default:
			c.add(platform.StatusProblem, "server_offline", "server", s.Name, "status", s.Status, "names", runs)
		}
	}
	if len(page.Servers) == 0 {
		c.add(platform.StatusInfo, "no_servers")
	}
	return nil
}
