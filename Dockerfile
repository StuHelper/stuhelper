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
RUN pnpm run build
ENTRYPOINT ["node", "node_modules/vite/bin/vite.js", "preview"]
