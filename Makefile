export GOWORK := off
export PATH := $(or $(STUHELPER_TOOLS_DIR),$(HOME)/.cache/stuhelper-tools)/bin:$(PATH)

.PHONY: setup generate check build-core-wasm test-rust-core check-mobile-spec check-security test-go test-web test-native test-mobile test-e2e
setup:
	cd apps/native && flutter pub get --enforce-lockfile
	go mod download
	pnpm install --frozen-lockfile
	pnpm exec playwright install --only-shell chromium

generate: require-sqlc
	node packages/design-tokens/generate.mjs
	sqlc generate
	go build -o bin/server ./backend/cmd/server
	bin/server export-openapi > bin/openapi.json
	node scripts/generate-client.mjs
	bin/server export-i18n-keys > packages/i18n/dynamic-i18n-keys.gen.json
	cd apps/native && flutter pub get --enforce-lockfile
	node scripts/sync-flutter-l10n.mjs
	node scripts/prepare-flutter-api.mjs
	cd apps/native && dart run swagger_parser .dart_tool/native.json && dart run build_runner build --delete-conflicting-outputs

check: require-actionlint check-mobile-spec test-go test-web test-native
	actionlint

build-core-wasm:
	node scripts/build-core-wasm.mjs --copy-web-generated
	node --test scripts/build-core-wasm.test.mjs

test-rust-core:
	cargo test --locked -p stuhelper-core-rs -p stuhelper-core-ffi
	cargo build --locked --release -p stuhelper-core-ffi
	node scripts/check-rust-core.mjs

check-mobile-spec:
	node scripts/check-mobile-spec.mjs
	node --test scripts/check-mobile-spec.test.mjs

check-security: require-gitleaks
	gitleaks git --no-banner --redact
	gitleaks dir --no-banner --redact .
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
	pnpm audit --audit-level=moderate

test-go: require-golangci-lint
	go test -race -count=1 ./...
	golangci-lint run ./...

test-web: build-core-wasm
	node --test scripts/check-i18n.test.mjs
	pnpm run check:i18n
	pnpm run typecheck
	pnpm run lint
	node --test eslint.config.test.mjs
	node --test scripts/p01-weapp-globals.test.mjs scripts/miniprogram-rendering.test.mjs
	pnpm run test
	pnpm --filter @stuhelper/miniprogram build
	pnpm --filter @stuhelper/web build
	VITE_BASE=/admin/ pnpm --filter @stuhelper/admin build
	grep -F 'src="/admin/assets/' apps/admin/dist/index.html
	grep -F 'href="/admin/assets/' apps/admin/dist/index.html

test-native: test-rust-core
	cd apps/native && flutter analyze --fatal-infos && flutter test

test-mobile: check-mobile-spec build-core-wasm
	node --test scripts/p01-weapp-globals.test.mjs scripts/miniprogram-rendering.test.mjs
	pnpm --filter @stuhelper/miniprogram typecheck
	pnpm exec vitest run apps/miniprogram
	pnpm --filter @stuhelper/miniprogram build
	$(MAKE) test-native

test-e2e:
	pnpm run test:e2e

.PHONY: require-actionlint require-gitleaks require-golangci-lint require-sqlc
require-actionlint require-gitleaks require-golangci-lint require-sqlc: require-%:
	@command -v $* >/dev/null || { echo "Missing $*. Run ./scripts/install-tools.sh $*" >&2; exit 1; }
