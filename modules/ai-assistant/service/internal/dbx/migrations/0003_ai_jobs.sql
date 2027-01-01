-- Jobs a member of staff asked the assistant to do later. grant_id and secret
-- are what the platform gave for reading as them when the job is due.
CREATE TABLE IF NOT EXISTS ai_jobs (
    id BIGSERIAL PRIMARY KEY,
    owner TEXT NOT NULL,
    chat_id BIGINT NOT NULL REFERENCES ai_chats(id) ON DELETE CASCADE,
    task TEXT NOT NULL,
    next_run TIMESTAMPTZ NOT NULL,
    zone TEXT NOT NULL,
    daily BOOLEAN NOT NULL,
    grant_id BIGINT NOT NULL,
    secret TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'waiting', -- waiting, working, done, stopped, error
    passed BOOLEAN NOT NULL DEFAULT false, -- this run has had its pass
    error TEXT NOT NULL DEFAULT '', -- why the last run failed, as a code
    last_run TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ai_jobs_due ON ai_jobs (next_run) WHERE state = 'waiting';
CREATE INDEX IF NOT EXISTS ai_jobs_chat ON ai_jobs (chat_id);

-- An answer has arrived that its owner has not opened.
ALTER TABLE ai_chats ADD COLUMN IF NOT EXISTS unseen BOOLEAN NOT NULL DEFAULT false;
