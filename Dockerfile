FROM golang:1.27-alpine AS compiler
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY backend backend
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server ./backend/cmd/server

FROM alpine:3.23 AS backend
RUN apk add --no-cache ca-certificates && adduser -D -H -u 10001 stuhelper && mkdir -p /data/storage && chown stuhelper /data/storage
COPY --from=compiler /server /usr/local/bin/server
USER 10001:10001
ENTRYPOINT ["server"]
CMD ["serve"]

FROM backend AS migrate
USER root
RUN apk add --no-cache postgresql18-client
USER 10001:10001

FROM rust:alpine@sha256:1906bb6dd3d6de828a5b0707f06fb35c1f1de4e79c3bceb0193df54e7caa6d32 AS wasm
RUN apk add --no-cache musl-dev nodejs
WORKDIR /src
COPY Cargo.toml Cargo.lock rust-toolchain.toml ./
COPY .cargo .cargo
COPY crates crates
COPY spec/mobile spec/mobile
COPY scripts/build-core-wasm.mjs scripts/
RUN node scripts/build-core-wasm.mjs

FROM node:24-alpine AS ui
RUN npm install -g pnpm@12.30.1
WORKDIR /src
RUN chown node:node /src
USER node
COPY --chown=node:node package.json pnpm-*.yaml tsconfig.json ./
COPY --chown=node:node apps/admin/package.json apps/admin/
COPY --chown=node:node apps/web/package.json apps/web/
COPY --chown=node:node packages/client-core/package.json packages/client-core/
COPY --chown=node:node packages/design-tokens/package.json packages/design-tokens/
COPY --chown=node:node packages/i18n/package.json packages/i18n/
COPY --chown=node:node packages/vue-core/package.json packages/vue-core/
RUN pnpm install --frozen-lockfile
COPY --chown=node:node assets assets
COPY --chown=node:node apps apps
COPY --chown=node:node packages packages
COPY --from=wasm --chown=node:node /src/target/stuhelper-wasm/wiki.wasm apps/web/src/generated/wiki.wasm
RUN pnpm --filter @stuhelper/web exec vite build && pnpm --filter @stuhelper/admin build
ENTRYPOINT ["node", "node_modules/vite/bin/vite.js", "preview"]
