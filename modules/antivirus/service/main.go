package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"it-platform/antivirus/internal/api"
	"it-platform/antivirus/internal/clamd"
	"it-platform/antivirus/internal/dbx"
	"it-platform/antivirus/internal/scan"
	"it-platform/antivirus/internal/store"
	"it-platform/antivirus/internal/sweep"
	"it-platform/antivirus/internal/watch"
)

// The largest file scanned; the engine's limits and the file share's agree.
const limit = 200 << 20

func main() {
	ctx := context.Background()
	pool, err := dbx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()
	if err := dbx.Migrate(ctx, pool); err != nil {
		log.Fatalf("db migrate: %v", err)
	}
	dbx.EnableSystemLog(pool, "antivirus")
	share, err := os.OpenRoot("/share")
	if err != nil {
		log.Fatal(err)
	}
	// Copies left by a stop in the middle of a scan.
	left, _ := filepath.Glob("/quarantine/spool-*")
	for _, f := range left {
		os.Remove(f)
	}
	alert := watch.Webhook(pool)
	st := &store.Store{DB: pool, Dir: "/quarantine", Notify: func(text string) {
		dbx.SystemLog("warn", "%s", text)
		go alert(text) // an upload is waiting for its answer
	}}
	engine := clamd.New("engine:3310")
	scanner := &scan.Scanner{Engine: engine, Store: st, Spool: "/quarantine", Limit: limit}
	watcher := &watch.Watcher{Engine: engine, Store: st, Now: time.Now, Alert: func(text string) {
		dbx.SystemLog("warn", "%s", text)
		alert(text)
	}}
	go (&sweep.Sweeper{Share: share, Scanner: scanner, Store: st}).Run(ctx)
	go func() {
		for {
			watcher.Tick(ctx)
			time.Sleep(time.Minute)
		}
	}()
	a := &api.App{DB: pool, Store: st, Watcher: watcher, Share: share, Scanner: scanner}
	dbx.SystemLog("info", "Started")
	// Long timeouts: a large upload is read while it is being scanned.
	s := &http.Server{Addr: ":8080", Handler: http.NewCrossOriginProtection().Handler(a.Handler()), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 5 * time.Minute, IdleTimeout: 2 * time.Minute}
	log.Fatal(s.ListenAndServe())
}
