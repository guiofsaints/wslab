#!/usr/bin/env bash
# Non-sensitive storage/ownership snapshot of one local environment for the
# RDV2-WS-P03 retained-upgrade comparison: per-table row counts and content
# hashes (never row values), table owners, migration versions, environment
# ownership, Keycloak realms/users (hashes and counts only) and client
# registration flags, and the environment's Docker volumes. Read-only.
#
#   ops/evidence/p03-snapshot.sh <env-id>
set -euo pipefail
ENV_ID="${1:?usage: p03-snapshot.sh <env-id>}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"
export ENV="$ENV_ID"
psql_() { ./ops/rdv2.sh compose exec -T postgres psql -U postgres -v ON_ERROR_STOP=1 -X -At "$@"; }

for t in rdv2_tenancy.tenants rdv2_tenancy.memberships rdv2_tenancy.membership_actions \
  rdv2_customer_service.contacts rdv2_foundation.environment_ownership public.goose_db_version; do
  psql_ -d rdv2_app -c "select 'app $t rows=' || count(*) || ' md5=' || coalesce(md5(string_agg(x::text, '|' order by x::text)), '-') from $t x"
done
psql_ -d rdv2_app -c "select 'owner ' || schemaname || '.' || tablename || ' ' || tableowner from pg_tables where schemaname like 'rdv2%' or tablename = 'goose_db_version' order by 1"
psql_ -d rdv2_app -c "select 'migrations ' || string_agg(version_id::text, ',' order by id) from goose_db_version where version_id > 0"
psql_ -d rdv2_app -c "select 'ownership ' || environment_id || ' ' || created_by_event || ' ' || initialized_by_release || ' ' || created_at from rdv2_foundation.environment_ownership"
psql_ -d rdv2_identity -c "select 'kc realm ' || r.name || ' users=' || count(u.id) || ' users_md5=' || coalesce(md5(string_agg(u.id || ':' || u.username, '|' order by u.id)), '-') from realm r left join user_entity u on u.realm_id = r.id group by r.name order by r.name"
psql_ -d rdv2_identity -c "select 'kc client ' || r.name || ' ' || c.client_id || ' enabled=' || c.enabled || ' public=' || c.public_client || ' standard=' || c.standard_flow_enabled || ' implicit=' || c.implicit_flow_enabled || ' direct=' || c.direct_access_grants_enabled || ' serviceAccount=' || c.service_accounts_enabled || ' redirects=' || coalesce((select string_agg(value, ',' order by value) from redirect_uris ru where ru.client_id = c.id), '-') || ' attrs_md5=' || coalesce((select md5(string_agg(name || '=' || coalesce(value, ''), '|' order by name)) from client_attributes ca where ca.client_id = c.id), '-') from client c join realm r on r.id = c.realm_id where r.name like 'rdv2-%' order by r.name, c.client_id"
psql_ -d rdv2_identity -c "select 'kc client-scopes ' || r.name || ' ' || c.client_id || ' ' || coalesce(string_agg(cs.name || case when csc.default_scope then '(default)' else '(optional)' end, ',' order by cs.name), '-') from client c join realm r on r.id = c.realm_id left join client_scope_client csc on csc.client_id = c.id left join client_scope cs on cs.id = csc.scope_id where r.name like 'rdv2-%' and c.client_id like 'rdv2-%' group by r.name, c.client_id order by r.name, c.client_id"
psql_ -d rdv2_identity -c "select 'kc realm-default-scopes ' || r.name || ' ' || coalesce(string_agg(cs.name || case when d.default_scope then '(default)' else '(optional)' end, ',' order by cs.name), '-') from realm r left join default_client_scope d on d.realm_id = r.id left join client_scope cs on cs.id = d.scope_id where r.name like 'rdv2-%' group by r.name order by r.name"
docker volume ls -q --filter "label=com.docker.compose.project=rdv2-$ENV_ID" | sort | while read -r v; do
  echo "volume $v created=$(docker volume inspect -f '{{.CreatedAt}}' "$v")"
done
