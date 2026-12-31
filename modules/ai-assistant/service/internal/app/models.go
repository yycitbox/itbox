package app

import (
	"bufio"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// The models an admin can choose from. A short tested list, not a box to type
// any name in. All are Apache 2.0, so they may be shipped with a product.
type Model struct {
	ID         string  `json:"id"`
	Tag        string  `json:"tag"`
	DownloadGB float64 `json:"download_gb"`
	NeedsGB    int     `json:"needs_gb"` // memory in use while answering
	minTotal   float64 // smallest server it may be chosen on, in GiB
	bestTotal  float64 // recommended from this much memory
	bestCPUs   int     // and this many processor threads
	cardGB     float64 // recommended from a graphics card with this much memory
	cardOnly   bool    // too slow to use without such a card
}

// The light model's figures and large's are measured; the others are estimates.
var Models = []Model{
	{ID: "light", Tag: "qwen3.5:2b", DownloadGB: 2.7, NeedsGB: 4, minTotal: 6.5},
	{ID: "standard", Tag: "qwen3.5:4b", DownloadGB: 3.4, NeedsGB: 6, minTotal: 11, bestTotal: 14, bestCPUs: 8, cardGB: 7},
	{ID: "better", Tag: "qwen3.5:9b", DownloadGB: 6.6, NeedsGB: 11, minTotal: 22, bestTotal: 28, bestCPUs: 16, cardGB: 10},
	{ID: "large", Tag: "qwen3.5:27b", DownloadGB: 17, NeedsGB: 17, cardGB: 22, cardOnly: true},
}

func modelByID(id string) (Model, bool) {
	i := slices.IndexFunc(Models, func(m Model) bool { return m.ID == id })
	if i < 0 {
		return Model{}, false
	}
	return Models[i], true
}

// Hardware is what this server has. A zero figure means it couldn't be read.
type Hardware struct {
	MemoryGB   float64 `json:"memory_gb"`
	Threads    int     `json:"threads"`
	FreeDiskGB float64 `json:"free_disk_gb"`
	AVX2       bool    `json:"avx2"`    // without it a model is many times slower
	CardGB     float64 `json:"card_gb"` // memory of the graphics card in use, 0 without one
}

// With the model on a graphics card the server itself only has to run the rest.
const minOnCard = 6.5

// Why a model can't be chosen.
const (
	noMemory = "memory"
	noDisk   = "disk"
	noCard   = "card"
)

func onCardFits(m Model, h Hardware) bool { return m.cardGB > 0 && h.CardGB >= m.cardGB }

func unfit(m Model, h Hardware, downloaded bool) string {
	least := m.minTotal
	if onCardFits(m, h) {
		least = minOnCard
	} else if m.cardOnly {
		return noCard
	}
	if h.MemoryGB > 0 && h.MemoryGB < least {
		return noMemory
	}
	if !downloaded && h.FreeDiskGB > 0 && h.FreeDiskGB < m.DownloadGB+2 {
		return noDisk
	}
	return ""
}

// recommend is the biggest model this server can run comfortably, or "". With
// a graphics card that means the biggest that fits on it; a model that spills
// out of the card is slow, whatever else the server has.
func recommend(h Hardware, downloaded func(Model) bool) string {
	best, onCard := "", ""
	for _, m := range Models {
		if unfit(m, h, downloaded(m)) != "" {
			continue
		}
		if onCardFits(m, h) {
			onCard = m.ID
		}
		if !m.cardOnly && h.MemoryGB >= m.bestTotal && h.Threads >= m.bestCPUs {
			best = m.ID
		}
	}
	if onCard != "" {
		return onCard
	}
	return best
}

// ReadHardware reads the server's figures. In a container /proc shows the
// host's, and the root filesystem sits on Docker's disk.
func ReadHardware() Hardware {
	h := Hardware{Threads: runtime.NumCPU()}
	if f, err := os.Open("/proc/meminfo"); err == nil {
		defer f.Close()
		for sc := bufio.NewScanner(f); sc.Scan(); {
			if fields := strings.Fields(sc.Text()); len(fields) > 1 && fields[0] == "MemTotal:" {
				kb, _ := strconv.ParseFloat(fields[1], 64)
				h.MemoryGB = float64(int(kb/(1<<20)*10)) / 10
			}
		}
	}
	if raw, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		// Only x86 lists it; other processors aren't warned about.
		h.AVX2 = runtime.GOARCH != "amd64" || strings.Contains(string(raw), " avx2")
	}
	var st syscall.Statfs_t
	if syscall.Statfs("/", &st) == nil {
		h.FreeDiskGB = float64(uint64(st.Bavail)*uint64(st.Bsize)/(1<<27)) / 8
	}
	return h
}
