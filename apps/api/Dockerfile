# syntax=docker/dockerfile:1.12
# Production runtime image for the Go API and its migration runner.
# Build context: repository root. Build identity is passed as build args by
# `make build`; environment-specific values are supplied at runtime only.
FROM golang:1.26.12-alpine3.24@sha256:f473c015711368d851c672cbbffac9492ca04923772cac4ca142e41a1c18f183 AS build
ENV GOTOOLCHAIN=local CGO_ENABLED=0 GOFLAGS=-trimpath
WORKDIR /src
COPY go.mod go.sum ./
# Optional build secret `extra_ca`: a CA bundle for networks that re-terminate
# TLS (corporate/agent proxies). Mounted only for this step; never stored in a layer.
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -s /run/secrets/extra_ca ]; then export SSL_CERT_FILE=/run/secrets/extra_ca; fi; \
    go mod download && go mod verify
COPY apps/api apps/api
# Pinned agent definition read by the follow-up journey (RDV2-WS-P04).
COPY agents agents
COPY internal internal
COPY capabilities capabilities
COPY database database
# Canonical MCP contract files embedded by the MCP adapter (RDV2-WS-P03).
COPY contracts contracts
ARG RELEASE_ID
ARG SOURCE_REVISION
ARG SOURCE_STATE
ARG SOURCE_CONTENT_DIGEST
RUN test -n "$RELEASE_ID" && test -n "$SOURCE_STATE" && test -n "$SOURCE_CONTENT_DIGEST" && \
    pkg=github.com/guiofsaints/rdv2-lab/internal/platform/buildinfo && \
    ldflags="-s -w -X $pkg.ReleaseID=$RELEASE_ID -X $pkg.SourceRevision=$SOURCE_REVISION -X $pkg.SourceState=$SOURCE_STATE -X $pkg.SourceContentDigest=$SOURCE_CONTENT_DIGEST" && \
    go build -ldflags "$ldflags" -o /out/api ./apps/api/cmd/api && \
    go build -ldflags "$ldflags" -o /out/migrate ./apps/api/cmd/migrate

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/api /out/migrate /usr/local/bin/
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api"]
