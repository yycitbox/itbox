-- The AI assistant's scheduled jobs. A grant records that a person asked for
-- one; when it is due the assistant exchanges the grant's secret for a short
-- pass, which only the reading pages that opt in accept (see api/jobs_read.go
-- and each module's auth/jobpass.go). Only hashes are kept.
CREATE TABLE job_grants (
    id BIGSERIAL PRIMARY KEY,
    username TEXT NOT NULL,
    secret_hash TEXT NOT NULL,
    next_run TIMESTAMPTZ, -- NULL once a one-time grant has been used
    zone TEXT NOT NULL,
    daily BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE job_passes (
    token_hash TEXT PRIMARY KEY,
    grant_id BIGINT NOT NULL REFERENCES job_grants(id) ON DELETE CASCADE,
    username TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

-- The employee behind a job pass (not disabled), or no row. A plain-string body
-- for the same reason as the functions in 0038.
CREATE OR REPLACE FUNCTION itp_job_username(t TEXT) RETURNS SETOF TEXT
LANGUAGE sql STABLE SECURITY DEFINER SET search_path FROM CURRENT AS $$
    SELECT lower(p.username) FROM job_passes p
    WHERE p.token_hash = encode(sha256(convert_to(t, 'UTF8')), 'hex') AND p.expires_at > now()
    AND NOT EXISTS (SELECT FROM disabled_users d WHERE lower(d.username) = lower(p.username))
$$;
