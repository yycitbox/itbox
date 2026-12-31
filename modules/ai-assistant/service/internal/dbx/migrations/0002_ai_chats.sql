-- Chats with the assistant, kept until their owner deletes them.
-- owner is 'staff:<username>' or 'admin:<email>'.
CREATE TABLE IF NOT EXISTS ai_chats (
    id BIGSERIAL PRIMARY KEY,
    owner TEXT NOT NULL,
    title TEXT NOT NULL,
    file TEXT NOT NULL DEFAULT '', -- the file the chat is about, if one
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ai_chats_owner ON ai_chats (owner, updated_at DESC);

CREATE TABLE IF NOT EXISTS ai_messages (
    id BIGSERIAL PRIMARY KEY,
    chat_id BIGINT NOT NULL REFERENCES ai_chats(id) ON DELETE CASCADE,
    question TEXT NOT NULL,
    answer TEXT NOT NULL DEFAULT '',
    detail JSONB NOT NULL DEFAULT '{}', -- what was looked at and shown with the answer
    state TEXT NOT NULL DEFAULT 'working', -- working, done, stopped, error
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ai_messages_chat ON ai_messages (chat_id);
