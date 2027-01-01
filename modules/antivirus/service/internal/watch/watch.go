// Package watch notices when the scanner stops working and says so.
package watch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"it-platform/antivirus/internal/clamd"
	"it-platform/antivirus/internal/store"
)

const (
	downAfter = 15 * time.Minute
	staleAt   = 72 * time.Hour
	// A new install runs on the definitions in the engine's image until the
	// first update is loaded, so old ones are only reported if they stay old.
	staleFor = time.Hour
	daily    = 24 * time.Hour
)

type Status struct {
	State       string    `json:"state"` // working, starting or down
	Engine      string    `json:"engine"`
	Definitions time.Time `json:"definitions"`
}

type Watcher struct {
	Engine clamd.Engine
	Store  *store.Store
	Now    func() time.Time
	Alert  func(text string)

	mu                 sync.Mutex
	status             Status
	since              time.Time // when the engine stopped answering
	answered, reported bool
	toldStale, purged  time.Time
	staleSince         time.Time // when old definitions were first seen
}

func (w *Watcher) Status() Status {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.status.State == "" {
		return Status{State: "starting"}
	}
	return w.status
}

func (w *Watcher) record(ctx context.Context, kind, detail string) {
	if err := w.Store.Record(ctx, store.Event{Kind: kind, Detail: detail}); err != nil {
		log.Printf("watch: record %s: %v", kind, err)
	}
}

// Tick looks at the engine once. It is meant to be called every minute.
func (w *Watcher) Tick(ctx context.Context) {
	v, err := w.Engine.Version(ctx)
	now := w.Now()
	var alerts []string
	var events [][2]string

	w.mu.Lock()
	// An engine without definitions answers but can't scan.
	if err != nil || v.Definitions.IsZero() {
		if w.since.IsZero() {
			w.since = now
		}
		down := now.Sub(w.since) >= downAfter
		if w.answered || down {
			w.status.State = "down"
		} else {
			w.status.State = "starting"
		}
		if down && !w.reported {
			w.reported = true
			events = append(events, [2]string{"engine_down", ""})
			alerts = append(alerts, "The scanner has not been working for 15 minutes. Files are being saved without a virus check.")
		}
	} else {
		if w.reported {
			events = append(events, [2]string{"engine_up", ""})
		}
		w.answered, w.reported, w.since = true, false, time.Time{}
		w.status = Status{State: "working", Engine: v.Engine, Definitions: v.Definitions}
		if now.Sub(v.Definitions) <= staleAt {
			w.staleSince = time.Time{}
		} else if w.staleSince.IsZero() {
			w.staleSince = now
		}
		if !w.staleSince.IsZero() && now.Sub(w.staleSince) >= staleFor && now.Sub(w.toldStale) >= daily {
			w.toldStale = now
			date := v.Definitions.Format("2 Jan 2006")
			events = append(events, [2]string{"definitions_old", date})
			alerts = append(alerts, fmt.Sprintf("The virus definitions are old (%s). Check this server's internet connection or the definition mirror.", date))
		}
	}
	purge := now.Sub(w.purged) >= daily
	if purge {
		w.purged = now
	}
	w.mu.Unlock()

	for _, e := range events {
		w.record(ctx, e[0], e[1])
	}
	for _, a := range alerts {
		w.Alert(a)
	}
	if purge {
		if err := w.Store.Purge(ctx, now); err != nil {
			log.Printf("watch: purge: %v", err)
		}
	}
}

// Webhook posts to the alert address set in Settings, if there is one. A
// failure is only logged: alerting must never break what it reports on.
func Webhook(db *pgxpool.Pool) func(text string) {
	client := &http.Client{Timeout: 10 * time.Second}
	return func(text string) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var hook string
		if err := db.QueryRow(ctx, `SELECT alert_webhook FROM platform_settings WHERE id = true`).Scan(&hook); err != nil || strings.TrimSpace(hook) == "" {
			return
		}
		text = "[antivirus] " + text
		body, _ := json.Marshal(map[string]string{"text": text, "content": text})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(hook), bytes.NewReader(body))
		if err != nil {
			log.Printf("alert: %v", err)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			log.Printf("alert: %v", err)
			return
		}
		resp.Body.Close()
		if resp.StatusCode >= 300 {
			log.Printf("alert: the webhook answered %s", resp.Status)
		}
	}
}
