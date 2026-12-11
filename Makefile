# RDV2 command contract. Thin wrappers over native Go, pnpm, Docker Compose
# and mkcert implemented in ops/rdv2.sh. Outside the "Cloud study" targets at
# the end (RDV2-WS-P07, ops/gcp/*, guarded by infra/gcp/study/target.lock.json),
# no target calls a cloud API, publishes images or deploys remotely. Only the lifecycle commands
# (env-reconcile, env-expire, env-teardown) remove anything: the exact owned
# resources of a lifecycle-managed preview/staging incarnation, after its
# data export is validated; main, local records and unowned resources are refused.
#
# Environment-dependent targets require an explicit, validated selection:
#   make up ENV=local-dev
SHELL := /usr/bin/env bash
.DEFAULT_GOAL := help
ENV ?=
export ENV
# Convention/release inputs (see CONTRIBUTING.md); empty values are derived.
export EVENT_NAME BASE_REF BEFORE_REF HEAD_REF BRANCH_NAME RELEASE_VERSION RELEASE_DESCRIPTOR PUBLICATION_READY SEED_FOREIGN EXECUTION_ID GENERATION RESOLUTION OPERATOR NOTE EVIDENCE_REF
# Lifecycle/recovery inputs (RDV2-WS-P06).
export EVENT TTL GRACE EXPIRE_LOOP REASON BACKUP OUT MODE

RUN := ./ops/rdv2.sh

.PHONY: access env-reconcile env-expire env-teardown-plan env-teardown backup restore-check render-deployment check-deployment test-lifecycle test-local-acceptance help doctor bootstrap trust hooks generate check-generated check-conventions test-conventions check-release check-contracts check build up migrate seed status smoke test-integration test-entry test-mcp test-e2e test-maestro test-observability logs down preflight infra-bootstrap infra-plan infra-apply infra-verify destroy-plan destroy-study

help: ## List commands
	@echo "RDV2 local foundation commands (local only; nothing is published or deployed)."
	@echo "Environment selection: ENV=<id> naming config/environments/<id>.yaml (e.g. ENV=local-dev) or a lifecycle-managed id."
	@echo
	@awk 'BEGIN{FS=":.*## "} /^[a-z0-9-]+:.*## /{printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)
	@echo
	@echo "'down' stops containers but keeps volumes, secrets, certificates and evidence. Only env-teardown,"
	@echo "env-expire and lifecycle close/delete events remove the owned resources of a managed preview/staging"
	@echo "(guarded, export first); anything else is a manual, owner-approved step."

doctor: ## Inspect toolchains, Docker context, trust material, port 8443 and resources (no cloud calls)
	@$(RUN) doctor

bootstrap: ## Install locked Go/pnpm deps, create local CA + leaf cert; with ENV, create its secrets once (never overwrites)
	@$(RUN) bootstrap

trust: ## Explicitly install the project CA into this machine's OS/NSS trust stores (mkcert -install)
	@$(RUN) trust

hooks: ## Install repository-local commit-msg/pre-push feedback hooks (keeps existing hooks; no global config)
	@$(RUN) hooks

generate: ## Regenerate Go (oapi-codegen, sqlc) and TypeScript (openapi-typescript) outputs with pinned tools
	@$(RUN) generate

check-generated: ## Fail on changed, missing or unexpected generated outputs vs. two isolated regenerations
	@$(RUN) check-generated

check-conventions: ## [BRANCH_NAME= HEAD_REF= EVENT_NAME=push|pull_request BEFORE_REF=|BASE_REF=] Branch, every commit after the adoption baseline, CHANGELOG of the event's increment, skill pins
	@$(RUN) check-conventions

test-conventions: ## Convention gate fixtures in isolated temporary repositories (never this checkout)
	@$(RUN) test-conventions

check-release: ## RELEASE_VERSION=vX.Y.Z[-rc.N] [RELEASE_DESCRIPTOR=f PUBLICATION_READY=1]: read-only release policy check
	@$(RUN) check-release

check-contracts: ## OpenAPI + MCP profile, JSON Schema 2020-12 schemas, fixtures, mapping, published-schema and negative-mutation checks
	@$(RUN) check-contracts

check: ## Contracts, Go fmt/vet/lint/tests/vuln, JS/TS format/lint/types, records, boundaries, generated drift, conventions
	@$(RUN) check

build: ## Build api, web, entry and worker (also the dispatcher) images from declared inputs; records source identity and retains clean builds per release (no publication)
	@$(RUN) build

up: ## ENV=<id>: start the selected stack, run the serialized migration, wait for trusted edge readiness
	@$(RUN) up

migrate: ## ENV=<id>: apply ordered migrations to the positively validated target (no automatic rollback)
	@$(RUN) migrate

seed: ## ENV=<id> [SEED_FOREIGN=1]: reconcile owned identity fixtures (realm, browser + MCP clients, MCP scopes, 4 users, memberships, contacts; SEED_FOREIGN=1 adds the A09 identity-only foreign realm); idempotent
	@$(RUN) seed

status: ## ENV=<id>: show services and non-sensitive environment/release/schema identity
	@$(RUN) status

smoke: ## ENV=<id>: trusted-TLS edge checks: live/ready/version, identity agreement, negative routes
	@$(RUN) smoke

test-integration: ## ENV=<id>: database/schema/lock/ownership tests on task-owned synthetic databases (private network)
	@$(RUN) test-integration

test-entry: ## ENV=<id>: entry header-policy check (built entry image + echo upstream, separate test project)
	@$(RUN) test-entry

test-mcp: ## ENV=<id>: real MCP client journey (OAuth Code+PKCE in a real browser, discover, tools) and the MCP negative matrix
	@$(RUN) test-mcp

test-workflows: ## ENV=<id>: real workflow engine + application journey, restart/outage/expiry/redelivery and history checks (stops and restarts services of the selected environment)
	@$(RUN) test-workflows

test-maestro: ## ENV=<id>: bounded Maestro budgets, adapters (local transport fixtures only) and admission: unit, integration and a real worker crash/database outage (stops services)
	@$(RUN) test-maestro

test-observability: ## ENV=<id>: real LGTM ingestion, dashboards, investigation, collector outage and redaction/cardinality checks (stops services)
	@$(RUN) test-observability

reconcile-execution: ## ENV=<id> EXECUTION_ID=<uuid>: idempotent recovery of one closed run whose application projection was not finalized (no new run, effect or budget)
	@$(RUN) reconcile-execution

live-permit: ## ENV=<id> EXECUTION_ID=<uuid>: live permit, engine run and dispatch processes of one execution (read-only)
	@$(RUN) live-permit

resolve-live-permit: ## ENV=<id> EXECUTION_ID= GENERATION= RESOLUTION= OPERATOR= NOTE= [EVIDENCE_REF=]: evidence-bound release of an uncertain live permit (no force option; see the runbook)
	@$(RUN) resolve-live-permit

test-e2e: ## ENV=<id>: real browser against the production images with TLS verification enabled
	@$(RUN) test-e2e

logs: ## ENV=<id> [SERVICE=api] [TAIL=200]: bounded logs (services never log secrets or payloads)
	@$(RUN) logs

down: ## ENV=<id>: stop the runtime, preserving volumes, secrets, certificates and evidence
	@$(RUN) down

access: ## ENV=<id>: select the canonical https://localhost:8443 for a running environment and verify its identity (others keep running privately)
	@$(RUN) access

env-reconcile: ## [EVENT=<file> TTL= GRACE=]: apply one trusted lifecycle event, else resume pending operations (exit 4 rejected, 75 admission refused)
	@$(RUN) env-reconcile

env-expire: ## [EXPIRE_LOOP=1]: expiry runner: tear down ephemeral environments whose persisted deadline passed
	@$(RUN) env-expire

env-teardown-plan: ## ENV=<id>: read-only plan: exact incarnation, owned resources, resources left in place, retention destination
	@$(RUN) env-teardown-plan

env-teardown: ## ENV=<id> [REASON=]: guarded teardown of an owned preview/staging (fence, drain, export+validate, exact removal); main/local/unowned refused
	@$(RUN) env-teardown

backup: ## ENV=<id>: coordinated logical backup of every database at verified writer quiescence (restores the prior service state)
	@$(RUN) backup

restore-check: ## BACKUP=<completed backup directory>: restore into isolated temporary PostgreSQL 18/16 targets, verify, then dispose only those targets
	@$(RUN) restore-check

render-deployment: ## [OUT=dir]: render preview/staging/main Kubernetes manifests from the committed render inputs (never deployable while inputs are pending)
	@$(RUN) render-deployment

check-deployment: ## Render in memory and validate with the pinned Kubernetes/KEDA schemas and policy checks (offline; no cluster)
	@$(RUN) check-deployment

test-lifecycle: ## Lifecycle boundary regressions (deterministic clock, fake effects), shell-boundary tests, then the real Docker lifecycle drills (harness scenario lifecycle; needs a committed tree)
	@$(RUN) test-lifecycle

test-local-acceptance: ## [MODE=fresh|retained] Consolidated local acceptance (ops/evidence/p06-evidence.sh; peers RDV2_P06_A/B, see docs/engineering/development.md): every required scenario, skips fail
	@$(RUN) test-local-acceptance

# --- Cloud study (RDV2-WS-P07, ADR-0015). Every target positively identifies
# the locked account, project ID and number before acting.
preflight: ## Cloud study: read-only before-inventory of the locked project (artifacts/private/gcp/before-inventory.json)
	@mkdir -p artifacts/private/gcp
	@test ! -e artifacts/private/gcp/before-inventory.json || { echo "preflight: artifacts/private/gcp/before-inventory.json exists. It is the ownership baseline taken before the first apply and is never overwritten; ./ops/gcp/inventory.sh prints the current inventory." >&2; exit 1; }
	@./ops/gcp/inventory.sh > artifacts/private/gcp/before-inventory.json.tmp
	@mv artifacts/private/gcp/before-inventory.json.tmp artifacts/private/gcp/before-inventory.json

infra-bootstrap: ## Cloud study: create or verify the guarded OpenTofu state bucket
	@./infra/bootstrap/bootstrap.sh

infra-plan: ## Cloud study: init + saved plan + plan review policy (no changes)
	@./ops/gcp/infra.sh init && ./ops/gcp/infra.sh plan

infra-apply: ## Cloud study: PLAN=<reviewed saved plan>: apply exactly that plan
	@./ops/gcp/infra.sh apply PLAN="$(PLAN)"

infra-verify: ## Cloud study: a second plan must show no changes
	@./ops/gcp/infra.sh verify

destroy-plan: ## Cloud study: read-only destroy plan, destroy policy check and out-of-state listing
	@./ops/gcp/destroy.sh plan

destroy-study: ## Cloud study, DESTRUCTIVE, owner request only: PLAN=<reviewed destroy plan> CONFIRM=<projectId>/<projectNumber>/<ownerToken> [EMPTY_BACKUPS=1]
	@./ops/gcp/destroy.sh study PLAN="$(PLAN)" CONFIRM="$(CONFIRM)" $(if $(EMPTY_BACKUPS),EMPTY_BACKUPS=1)
