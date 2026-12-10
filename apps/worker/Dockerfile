# syntax=docker/dockerfile:1.12
# Runtime image of the trusted workflow processes (RDV2-WS-P04): the Temporal
# worker and the outbox dispatcher, built from the same source identity and
# release as the API. Build context: repository root.
FROM golang:1.26.12-alpine3.24@sha256:f473c015711368d851c672cbbffac9492ca04923772cac4ca142e41a1c18f183 AS build
ENV GOTOOLCHAIN=local CGO_ENABLED=0 GOFLAGS=-trimpath
WORKDIR /src
COPY go.mod go.sum ./
# Optional build secret `extra_ca` (see apps/api/Dockerfile); never stored in a layer.
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -s /run/secrets/extra_ca ]; then export SSL_CERT_FILE=/run/secrets/extra_ca; fi; \
    go mod download && go mod verify
COPY apps/worker apps/worker
COPY agents agents
COPY internal internal
COPY capabilities capabilities
COPY database database
ARG RELEASE_ID
ARG SOURCE_REVISION
ARG SOURCE_STATE
ARG SOURCE_CONTENT_DIGEST
RUN test -n "$RELEASE_ID" && test -n "$SOURCE_STATE" && test -n "$SOURCE_CONTENT_DIGEST" && \
    pkg=github.com/guiofsaints/rdv2-lab/internal/platform/buildinfo && \
    ldflags="-s -w -X $pkg.ReleaseID=$RELEASE_ID -X $pkg.SourceRevision=$SOURCE_REVISION -X $pkg.SourceState=$SOURCE_STATE -X $pkg.SourceContentDigest=$SOURCE_CONTENT_DIGEST" && \
    go build -ldflags "$ldflags" -o /out/worker ./apps/worker/cmd/worker && \
    go build -ldflags "$ldflags" -o /out/dispatcher ./apps/worker/cmd/dispatcher

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/worker /out/dispatcher /usr/local/bin/
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/worker"]
