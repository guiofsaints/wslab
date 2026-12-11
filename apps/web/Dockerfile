# syntax=docker/dockerfile:1.12
# Production runtime image for the Next.js standalone server.
# Build context: repository root. No environment identity, API origin or
# secret is baked in: the browser calls the API through same-origin paths and
# telemetry identity is supplied at runtime.
FROM node:24.23.0-alpine3.25@sha256:c20202e30389495313c0525dea9595a486ff2b09dda6bdf40bf95706e2498a54 AS build
ENV NEXT_TELEMETRY_DISABLED=1 COREPACK_ENABLE_DOWNLOAD_PROMPT=0
WORKDIR /repo
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml .npmrc tsconfig.base.json ./
COPY apps/web/package.json apps/web/
COPY packages/api-client/package.json packages/api-client/
COPY packages/ui/package.json packages/ui/
COPY tests/e2e/package.json tests/e2e/
# Optional build secret `extra_ca` (see apps/api/Dockerfile); never stored in a layer.
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -s /run/secrets/extra_ca ]; then export NODE_EXTRA_CA_CERTS=/run/secrets/extra_ca; fi; \
    corepack enable && corepack install && \
    pnpm install --frozen-lockfile --filter "@wslab/web..."
COPY packages packages
COPY apps/web apps/web
RUN pnpm --filter @wslab/web build

FROM node:24.23.0-alpine3.25@sha256:c20202e30389495313c0525dea9595a486ff2b09dda6bdf40bf95706e2498a54
# The standalone server needs node alone: the package managers of the base
# image (npm with its bundled tar, glob and minimatch, corepack, yarn) are
# removed, and Alpine packages take the security fixes published after the
# base image was built (WSLAB-P07-A25, ADR-0015 A3).
RUN apk upgrade --no-cache && \
    rm -rf /usr/local/lib/node_modules /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack \
      /usr/local/bin/yarn /usr/local/bin/yarnpkg /opt/yarn-v*
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 HOSTNAME=0.0.0.0 PORT=3000
WORKDIR /app
COPY --from=build --chown=node:node /repo/apps/web/.next/standalone ./
COPY --from=build --chown=node:node /repo/apps/web/.next/static ./apps/web/.next/static
COPY --from=build --chown=node:node /repo/apps/web/public ./apps/web/public
USER node
EXPOSE 3000
CMD ["node", "apps/web/server.js"]
