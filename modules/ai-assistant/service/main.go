package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"it-platform/ai/internal/app"
	"it-platform/ai/internal/dbx"
)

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
	dbx.EnableSystemLog(pool, "ai-assistant")

	a := app.New(pool)
	a.Engine = "http://ai-engine:11434"
	a.Platform = "http://backend:8080"
	a.Wiki = "http://itp-wiki-wiki-1:8080"
	a.Transcripts = "http://itp-meeting-transcripts-app-1:8080"
	a.Mail = "http://itp-email-app-1:8080"
	a.Tasks = "http://itp-tasks-app-1:8080"
	a.Chat = "http://itp-chat-chat-1:8080"
	a.Phone = "http://itp-voip-voip-1:8080"
	a.Recover(ctx)
	go a.Download(ctx)
	go a.Run(ctx)
	if err := a.Jobs.Recover(ctx); err != nil {
		log.Printf("jobs: %v", err)
	}
	go a.RunJobs(ctx)
	dbx.SystemLog("info", "Started")

	s := &http.Server{Addr: ":8080", Handler: http.NewCrossOriginProtection().Handler(a.Handler()), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(s.ListenAndServe())
}
