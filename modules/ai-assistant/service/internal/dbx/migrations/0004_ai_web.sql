-- Web search, off until the administrator switches it on.
ALTER TABLE ai_settings ADD COLUMN IF NOT EXISTS web BOOLEAN NOT NULL DEFAULT false;
