package watch

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"it-platform/antivirus/internal/clamd"
	"it-platform/antivirus/internal/dbtest"
	"it-platform/antivirus/internal/store"
)

var ctx = context.Background()

type stub struct {
	clamd.Engine
	v   clamd.Version
	err error
}

func (s *stub) Version(context.Context) (clamd.Version, error) { return s.v, s.err }

type fixture struct {
	w      *Watcher
	engine *stub
	now    time.Time
	told   []string
}

func setup(t *testing.T) *fixture {
	f := &fixture{now: time.Now()}
	f.engine = &stub{v: clamd.Version{Engine: "1.5.5", Definitions: f.now}}
	f.w = &Watcher{Engine: f.engine, Store: &store.Store{DB: dbtest.New(t), Dir: t.TempDir()},
		Now: func() time.Time { return f.now }, Alert: func(s string) { f.told = append(f.told, s) }}
	return f
}

func (f *fixture) after(d time.Duration) {
	f.now = f.now.Add(d)
	f.w.Tick(ctx)
}

func (f *fixture) events(kind string) (n int) {
	events, _ := f.w.Store.Events(ctx)
	for _, e := range events {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

func TestStartingThenDown(t *testing.T) {
	f := setup(t)
	f.engine.err = clamd.ErrUnavailable
	f.after(0)
	if s := f.w.Status(); s.State != "starting" {
		t.Errorf("at first: %+v", s)
	}
	f.after(14 * time.Minute)
	if len(f.told) != 0 {
		t.Errorf("at 14 minutes: %v", f.told)
	}
	f.after(time.Minute)
	if len(f.told) != 1 || f.w.Status().State != "down" || f.events("engine_down") != 1 {
		t.Errorf("at 15: %v %+v", f.told, f.w.Status())
	}
	f.after(15 * time.Minute)
	if len(f.told) != 1 {
		t.Errorf("at 30: %v", f.told)
	}
	f.engine.err = nil
	f.after(time.Minute)
	if f.events("engine_up") != 1 || f.w.Status().State != "working" {
		t.Errorf("recovery: %+v", f.w.Status())
	}
}

func TestStoppingAfterItWorked(t *testing.T) {
	f := setup(t)
	f.after(0)
	f.engine.err = clamd.ErrUnavailable
	f.after(time.Minute)
	if s := f.w.Status(); s.State != "down" || s.Engine != "1.5.5" {
		t.Errorf("got %+v", s)
	}
	if len(f.told) != 0 {
		t.Errorf("told at once: %v", f.told)
	}
	f.after(15 * time.Minute)
	if len(f.told) != 1 {
		t.Errorf("told: %v", f.told)
	}
}

func TestOldDefinitionsOncePerDay(t *testing.T) {
	f := setup(t)
	f.engine.v.Definitions = f.now.Add(-71 * time.Hour)
	f.after(0)
	if len(f.told) != 0 {
		t.Errorf("71 hours: %v", f.told)
	}
	f.after(2 * time.Hour)
	f.after(time.Hour)
	if len(f.told) != 1 || !strings.Contains(f.told[0], "definitions") {
		t.Errorf("73 hours: %v", f.told)
	}
	f.after(24 * time.Hour)
	if len(f.told) != 2 {
		t.Errorf("next day: %v", f.told)
	}
}

func TestWebhook(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, string(b))
	}))
	defer srv.Close()
	db := dbtest.New(t)
	send := Webhook(db)
	send("nobody listens")
	if _, err := db.Exec(ctx, `UPDATE platform_settings SET alert_webhook = $1`, srv.URL); err != nil {
		t.Fatal(err)
	}
	send("hello")
	if len(got) != 1 || !strings.Contains(got[0], `"text":"[antivirus] hello"`) || !strings.Contains(got[0], `"content":"[antivirus] hello"`) {
		t.Errorf("got %v", got)
	}
}

// A new install scans with the definitions in the engine's image until the
// first update is loaded.
func TestNoAlertBeforeTheFirstUpdateIsLoaded(t *testing.T) {
	f := setup(t)
	f.engine.v.Definitions = f.now.Add(-100 * time.Hour)
	f.after(0)
	f.after(30 * time.Minute)
	f.engine.v.Definitions = f.now
	f.after(time.Minute)
	f.after(2 * time.Hour)
	if len(f.told) != 0 || f.events("definitions_old") != 0 {
		t.Errorf("told: %v", f.told)
	}
}

func TestDefinitionsThatStayOldAreReportedAfterAnHour(t *testing.T) {
	f := setup(t)
	f.engine.v.Definitions = f.now.Add(-100 * time.Hour)
	f.after(0)
	f.after(59 * time.Minute)
	if len(f.told) != 0 {
		t.Errorf("at 59 minutes: %v", f.told)
	}
	f.after(time.Minute)
	if len(f.told) != 1 || f.events("definitions_old") != 1 {
		t.Errorf("at an hour: %v", f.told)
	}
}
