-- Read-only KEDA scaler principal of one environment's application database
-- (WSLAB-P07-A22, ADR-0015 A4). The environment's data-tier provisioning
-- runs it as the database owner after the migrations, on the environment's
-- own PostgreSQL server; the password comes from the secret
-- wslab-<id>-keda-scaler-password and is set separately, never here.
-- The scaler counts backlog rows of integration.outbox by environment and
-- status (pending and inflight, internal/platform/deployment/render.go); it
-- can read those two columns only: no payload, tenant, lease or error data,
-- and no write. Schema v1 has no row-level security on the outbox, and each
-- environment has its own server, so the scope is this environment.
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'wslab_keda_scaler') THEN
    CREATE ROLE wslab_keda_scaler LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS CONNECTION LIMIT 2;
  END IF;
END
$$;
ALTER ROLE wslab_keda_scaler SET default_transaction_read_only = on;
ALTER ROLE wslab_keda_scaler SET statement_timeout = '5s';
GRANT CONNECT ON DATABASE wslab_app TO wslab_keda_scaler;
GRANT USAGE ON SCHEMA integration TO wslab_keda_scaler;
GRANT SELECT (environment_id, status) ON integration.outbox TO wslab_keda_scaler;
