package app

// kickJobs has the queue looked at now.
func (a *App) kickJobs() {
	select {
	case a.queued <- struct{}{}:
	default:
	}
}

// cancelJob stops the run of a job, if it is the one running.
func (a *App) cancelJob(id int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running == id && a.stopRun != nil {
		a.stopRun()
	}
}
