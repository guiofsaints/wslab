# RDV2 command contract (P01: local only). Thin wrappers over native Go, pnpm,
# Docker Compose and mkcert implemented in ops/rdv2.sh. No target calls a cloud
# API, publishes images, deploys, promotes or destroys anything.
#
# Environment-dependent targets require an explicit, validated selection:
#   make up ENV=local-dev
SHELL := /usr/bin/env bash
.DEFAULT_GOAL := help
ENV ?=
export ENV
# Convention/release inputs (see CONTRIBUTING.md); empty values are derived.
export EVENT_NAME BASE_REF BEFORE_REF HEAD_REF BRANCH_NAME RELEASE_VERSION RELEASE_DESCRIPTOR PUBLICATION_READY SEED_FOREIGN EXECUTION_ID GENERATION RESOLUTION OPERATOR NOTE EVIDENCE_REF

RUN := ./ops/rdv2.sh

.PHONY: help doctor bootstrap trust hooks generate check-generated check-conventions test-conventions check-release check-contracts check build up migrate seed status smoke test-integration test-entry test-mcp test-e2e test-maestro test-observability logs down

help: ## List commands
	@echo "RDV2 local foundation commands (local only; nothing is published or deployed)."
	@echo "Environment selection: ENV=<id> naming config/environments/<id>.yaml (e.g. ENV=local-dev)."
	@echo
	@awk 'BEGIN{FS=":.*## "} /^[a-z0-9-]+:.*## /{printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)
	@echo
	@echo "Destructive behavior: none. 'down' stops containers but keeps volumes, secrets,"
	@echo "certificates and evidence. Deleting volumes/private material is a manual, owner-approved step."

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

build: ## Build api, web and entry runtime images from declared inputs (records source identity; no publication)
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
