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

RUN := ./ops/rdv2.sh

.PHONY: help doctor bootstrap trust generate check-generated check build up migrate status smoke test-integration test-entry test-e2e logs down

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

generate: ## Regenerate Go (oapi-codegen, sqlc) and TypeScript (openapi-typescript) outputs with pinned tools
	@$(RUN) generate

check-generated: ## Fail on changed, missing or unexpected generated outputs vs. two isolated regenerations
	@$(RUN) check-generated

check: ## Go fmt/vet/lint/tests/vuln, JS/TS format/lint/types, record validation, boundaries, generated drift
	@$(RUN) check

build: ## Build api, web and entry runtime images from declared inputs (records source identity; no publication)
	@$(RUN) build

up: ## ENV=<id>: start the selected stack, run the serialized migration, wait for trusted edge readiness
	@$(RUN) up

migrate: ## ENV=<id>: apply ordered migrations to the positively validated target (no automatic rollback)
	@$(RUN) migrate

status: ## ENV=<id>: show services and non-sensitive environment/release/schema identity
	@$(RUN) status

smoke: ## ENV=<id>: trusted-TLS edge checks: live/ready/version, identity agreement, negative routes
	@$(RUN) smoke

test-integration: ## ENV=<id>: database/schema/lock/ownership tests on task-owned synthetic databases (private network)
	@$(RUN) test-integration

test-entry: ## ENV=<id>: entry header-policy check (built entry image + echo upstream, separate test project)
	@$(RUN) test-entry

test-e2e: ## ENV=<id>: real browser against the production images with TLS verification enabled
	@$(RUN) test-e2e

logs: ## ENV=<id> [SERVICE=api] [TAIL=200]: bounded logs (services never log secrets or payloads)
	@$(RUN) logs

down: ## ENV=<id>: stop the runtime, preserving volumes, secrets, certificates and evidence
	@$(RUN) down
