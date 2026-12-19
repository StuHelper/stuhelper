export GOWORK := off
.PHONY: setup generate check test-go test-web test-e2e
setup:
	go mod download
	pnpm install --frozen-lockfile
	pnpm exec playwright install --only-shell chromium

generate:
	node packages/design-tokens/generate.mjs
	sqlc generate
	go build -o bin/server ./backend/cmd/server
	bin/server export-openapi > bin/openapi.json
	node scripts/generate-client.mjs
	bin/server export-i18n-keys > packages/i18n/dynamic-i18n-keys.gen.json

check: test-go test-web
	actionlint .github/workflows/ci.yml

test-go:
	go test -race -count=1 ./...
	golangci-lint run ./...

test-web:
	pnpm run check:i18n
	pnpm run typecheck
	pnpm run lint
	node --test eslint.config.test.mjs
	pnpm run test
	VITE_BASE=/admin/ pnpm --filter @stuhelper/admin build
	grep -F 'src="/admin/assets/' apps/admin/dist/index.html
	grep -F 'href="/admin/assets/' apps/admin/dist/index.html
	pnpm run build

test-e2e:
	pnpm run test:e2e
