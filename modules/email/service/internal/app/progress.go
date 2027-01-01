package app

import "time"

// A large copy of old mail, such as when a mailbox is connected, takes long
// enough that people are told how far it is. It is kept in memory: after a
// restart the next pass counts again.

type copying struct {
	have, done, total int // have: already there when this run started
	started           time.Time
	paused            bool
}

type copyState struct {
	Done        int  `json:"done"`
	Total       int  `json:"total"`
	LeftSeconds int  `json:"left_seconds"` // 0: too early to say
	Paused      bool `json:"paused"`
}

func secondsLeft(elapsed time.Duration, copied, remaining int) int {
	if elapsed < time.Minute || copied <= 0 {
		return 0
	}
	return int(elapsed.Seconds() * float64(remaining) / float64(copied))
}

func (a *App) startCopy(id int64, have, fresh int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.copies == nil {
		a.copies = map[int64]*copying{}
	}
	a.copies[id] = &copying{have: have, done: have, total: have + fresh, started: time.Now()}
}

func (a *App) countCopied(id int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c := a.copies[id]; c != nil {
		c.done = min(c.done+1, c.total)
	}
}

func (a *App) pauseCopy(id int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c := a.copies[id]; c != nil {
		c.paused = true
	}
}

func (a *App) endCopy(id int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.copies, id)
}

func (a *App) copyState(id int64) *copyState {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.copies[id]
	if c == nil {
		return nil
	}
	out := &copyState{Done: c.done, Total: c.total, Paused: c.paused}
	if !c.paused {
		out.LeftSeconds = secondsLeft(time.Since(c.started), c.done-c.have, c.total-c.done)
	}
	return out
}
