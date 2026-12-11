-- WSLAB-P02: server-owned tenancy/authority and the first reference
-- capability's data (synthetic contacts). Keycloak authenticates subjects;
-- these tables decide product tenant membership, actions and record scope.
-- Every contact query is tenant-scoped by an explicit predicate; no RLS and
-- no session-level tenant state.

-- +goose Up
CREATE SCHEMA wslab_tenancy;

CREATE TABLE wslab_tenancy.tenants (
    tenant_id    uuid PRIMARY KEY,
    display_name text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 200)
);

-- subject_id is the stable Keycloak subject (`sub`) of the environment
-- realm; usernames, emails and display names are never authorization keys.
CREATE TABLE wslab_tenancy.memberships (
    tenant_id    uuid NOT NULL REFERENCES wslab_tenancy.tenants (tenant_id),
    subject_id   text NOT NULL CHECK (length(subject_id) BETWEEN 1 AND 255),
    status       text NOT NULL CHECK (status IN ('active', 'suspended')),
    record_scope text NOT NULL CHECK (record_scope IN ('all', 'assigned')),
    PRIMARY KEY (tenant_id, subject_id)
);
CREATE INDEX memberships_subject_idx ON wslab_tenancy.memberships (subject_id);

CREATE TABLE wslab_tenancy.membership_actions (
    tenant_id  uuid NOT NULL,
    subject_id text NOT NULL,
    action     text NOT NULL CHECK (action IN ('contacts:read', 'contacts:read-sensitive')),
    PRIMARY KEY (tenant_id, subject_id, action),
    FOREIGN KEY (tenant_id, subject_id) REFERENCES wslab_tenancy.memberships (tenant_id, subject_id) ON DELETE CASCADE
);

CREATE SCHEMA wslab_customer_service;

-- The assignee must be a member of the same tenant (composite foreign key),
-- so a fixture cannot assign a contact across tenants.
CREATE TABLE wslab_customer_service.contacts (
    tenant_id           uuid NOT NULL REFERENCES wslab_tenancy.tenants (tenant_id),
    contact_id          uuid NOT NULL UNIQUE,
    display_name        text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 200),
    email               text NOT NULL CHECK (length(email) BETWEEN 3 AND 320),
    assigned_subject_id text NOT NULL,
    PRIMARY KEY (tenant_id, contact_id),
    FOREIGN KEY (tenant_id, assigned_subject_id) REFERENCES wslab_tenancy.memberships (tenant_id, subject_id)
);

-- Read-only runtime access for exactly this slice; writes are seed/migrator only.
GRANT USAGE ON SCHEMA wslab_tenancy TO wslab_app_runtime;
GRANT SELECT ON wslab_tenancy.memberships, wslab_tenancy.membership_actions TO wslab_app_runtime;
GRANT USAGE ON SCHEMA wslab_customer_service TO wslab_app_runtime;
GRANT SELECT ON wslab_customer_service.contacts TO wslab_app_runtime;

-- +goose Down
DROP SCHEMA wslab_customer_service CASCADE;
DROP SCHEMA wslab_tenancy CASCADE;
