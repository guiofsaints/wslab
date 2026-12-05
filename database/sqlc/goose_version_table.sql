-- Schema of the goose version table, used only so sqlc can type queries
-- against it. goose creates and owns the real table (public.goose_db_version).
CREATE TABLE goose_db_version (
    id         serial PRIMARY KEY,
    version_id bigint NOT NULL,
    is_applied boolean NOT NULL,
    tstamp     timestamp NOT NULL DEFAULT now()
);
