CREATE TABLE av_quarantine (
	id BIGSERIAL PRIMARY KEY,
	sha256 TEXT NOT NULL,
	threat TEXT NOT NULL,
	source TEXT NOT NULL CHECK (source IN ('upload', 'sweep')),
	path TEXT NOT NULL,
	username TEXT NOT NULL DEFAULT '',
	size BIGINT NOT NULL,
	file TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE av_events (
	id BIGSERIAL PRIMARY KEY,
	at TIMESTAMPTZ NOT NULL DEFAULT now(),
	kind TEXT NOT NULL,
	path TEXT NOT NULL DEFAULT '',
	username TEXT NOT NULL DEFAULT '',
	threat TEXT NOT NULL DEFAULT '',
	detail TEXT NOT NULL DEFAULT ''
);
CREATE INDEX av_events_at ON av_events (at);

CREATE TABLE av_allowed (
	sha256 TEXT PRIMARY KEY,
	added_by TEXT NOT NULL,
	added_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE av_settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
