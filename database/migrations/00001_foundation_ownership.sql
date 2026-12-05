-- Foundation metadata: the immutable environment ownership record used by the
-- migration runner (target validation) and by API readiness. No customer or
-- tenant data belongs to this schema.

-- +goose Up
CREATE SCHEMA rdv2_foundation;

CREATE TABLE rdv2_foundation.environment_ownership (
    singleton              boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    environment_id         text        NOT NULL CHECK (environment_id ~ '^[a-z][a-z0-9-]{1,61}[a-z0-9]$'),
    environment_kind       text        NOT NULL CHECK (environment_kind IN ('main', 'preview', 'staging', 'local')),
    repository_key         text        NOT NULL,
    created_by_event       text        NOT NULL,
    initialized_by_release text        NOT NULL,
    created_at             timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE rdv2_foundation.environment_ownership IS
    'Singleton, immutable ownership record. Written once by the serialized migration runner.';

-- +goose StatementBegin
CREATE FUNCTION rdv2_foundation.reject_ownership_update() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'environment ownership is immutable';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER environment_ownership_immutable
    BEFORE UPDATE ON rdv2_foundation.environment_ownership
    FOR EACH ROW EXECUTE FUNCTION rdv2_foundation.reject_ownership_update();

-- Least-privilege runtime access for readiness only.
GRANT USAGE ON SCHEMA rdv2_foundation TO rdv2_app_runtime;
GRANT SELECT ON rdv2_foundation.environment_ownership TO rdv2_app_runtime;
GRANT SELECT ON public.goose_db_version TO rdv2_app_runtime;

-- +goose Down
REVOKE SELECT ON public.goose_db_version FROM rdv2_app_runtime;
DROP SCHEMA rdv2_foundation CASCADE;
