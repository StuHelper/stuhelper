FROM golang:1.27-alpine AS compiler
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY backend backend
RUN CGO_ENABLED=0 go build -o /server ./backend/cmd/server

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
RUN npm install -g pnpm@12.6.0
WORKDIR /src
RUN chown node:node /src
USER node
COPY --chown=node:node package.json pnpm-*.yaml tsconfig.json ./
COPY --chown=node:node assets assets
COPY --chown=node:node apps apps
COPY --chown=node:node packages packages
RUN pnpm install --frozen-lockfile && pnpm run build
ENTRYPOINT ["node", "node_modules/vite/bin/vite.js", "preview"]
