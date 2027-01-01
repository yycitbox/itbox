// Package app is the AI assistant: it holds the chosen model, answers
// questions from the wiki and writes draft summaries of meeting transcripts.
//
// It never reads wiki pages or transcripts from the database. It asks those
// modules with the person's own session cookie, so who may read what is decided
// where it always was.
package app

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"it-platform/ai/internal/chats"
	"it-platform/ai/internal/jobs"
	"it-platform/ai/internal/web"
)

type App struct {
	DB    *pgxpool.Pool
	Chats chats.Store
	Jobs  jobs.Store
	// Base URLs of the model engine, the platform, and the modules it reads.
	Engine, Platform, Wiki, Transcripts, Mail, Tasks, Chat, Phone string
	Hardware                                                      func() Hardware
	Web                                                           *web.Client

	turn chan struct{} // held while the model is working
	wake chan struct{} // the chosen model changed

	mu       sync.Mutex
	progress int             // download, 0 to 100
	failed   bool            // the last download failed
	asking   map[string]bool // who has a question waiting
	looking  map[string]bool // admin sessions with a question being looked into

	one  chan struct{} // held while one question is looked into
	card atomic.Bool   // a card was in use the last time the platform was asked

	queued  chan struct{} // a job may be due
	running int64         // the job being run, under mu
	stopRun context.CancelFunc
	// JobLimit is how long one run may take; zero means the usual.
	JobLimit time.Duration
	JobRetry time.Duration       // jobRetry unless set
	held     map[int64]time.Time // jobs set aside, under mu
}

// New makes an App; the caller fills in the addresses.
func New(db *pgxpool.Pool) *App {
	return &App{
		DB: db, Chats: chats.Store{DB: db}, Jobs: jobs.Store{DB: db}, queued: make(chan struct{}, 1), Hardware: ReadHardware, Web: web.New("http://search:8080"),
		turn: make(chan struct{}, 1), wake: make(chan struct{}, 1),
		asking: map[string]bool{}, looking: map[string]bool{}, one: make(chan struct{}, 1),
	}
}

func (a *App) chosen(ctx context.Context) (Model, bool, error) {
	var id string
	if err := a.DB.QueryRow(ctx, `SELECT model FROM ai_settings`).Scan(&id); err != nil {
		return Model{}, false, err
	}
	m, ok := modelByID(id)
	return m, ok, nil
}

// ready is the model to use, if one is chosen and downloaded.
func (a *App) ready(ctx context.Context) (Model, bool, error) {
	m, ok, err := a.chosen(ctx)
	if err != nil || !ok {
		return m, false, err
	}
	have, err := a.downloaded(ctx)
	if err != nil {
		return m, false, err
	}
	return m, have[m.Tag], nil
}

func (a *App) download(ctx context.Context) {
	m, ok, err := a.chosen(ctx)
	if err != nil || !ok {
		return
	}
	have, err := a.downloaded(ctx)
	if err != nil || have[m.Tag] {
		return
	}
	a.setDownload(0, false)
	// A different choice stops this download.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
				if now, _, err := a.chosen(ctx); err == nil && now.ID != m.ID {
					cancel()
				}
			}
		}
	}()
	if err := a.pull(ctx, m.Tag, func(p int) { a.setDownload(p, false) }); err != nil {
		if ctx.Err() == nil {
			log.Printf("download %s: %v", m.Tag, err)
			a.setDownload(0, true)
		}
		return
	}
	a.setDownload(100, false)
}

func (a *App) setDownload(progress int, failed bool) {
	a.mu.Lock()
	a.progress, a.failed = progress, failed
	a.mu.Unlock()
}

// Download keeps the chosen model present, until ctx ends. A download cut off
// by a restart or a lost connection carries on from here.
func (a *App) Download(ctx context.Context) {
	for ctx.Err() == nil {
		a.download(ctx)
		select {
		case <-ctx.Done():
		case <-a.wake:
		case <-time.After(30 * time.Second):
		}
	}
}
