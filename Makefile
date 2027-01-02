export GOWORK := off
# Routine targets use host Rust and WASM only. Cross builds run in their own workflow.
MOBILE_SDK_ENV := ANDROID_HOME ANDROID_SDK_ROOT ANDROID_NDK_HOME ANDROID_NDK_ROOT ANDROID_NDK NDK_HOME NDK_ROOT \
 DEVELOPER_DIR SDKROOT XCODE_HOME XCODE_PATH OHOS_SDK OHOS_SDK_HOME OHOS_NATIVE_HOME OHOS_NDK_HOME OHOS_SDK_ROOT OHOS_SDK_PATH HARMONYOS_SDK_HOME
unexport $(MOBILE_SDK_ENV)
export PATH := $(or $(STUHELPER_TOOLS_DIR),$(HOME)/.cache/stuhelper-tools)/bin:$(PATH)

.PHONY: setup generate check build-core-wasm test-rust-core check-mobile-spec check-security test-go test-web test-native test-mobile test-e2e
setup:
	cd apps/native && flutter pub get --enforce-lockfile
	go mod download
	pnpm install --frozen-lockfile
	pnpm exec playwright install --only-shell chromium

generate: require-sqlc
	@command -v cbindgen >/dev/null || ./scripts/install-tools.sh cbindgen
	@test "$$(cbindgen --version)" = "cbindgen 0.29.4"
	cbindgen --quiet --config crates/stuhelper-core-ffi/cbindgen.toml --crate stuhelper-core-ffi --output crates/stuhelper-core-ffi/include/stuhelper_core.h
	node packages/design-tokens/generate.mjs
	node scripts/generate-rating-defaults.mjs
	sqlc generate
	go build -o bin/server ./backend/cmd/server
	bin/server export-openapi > bin/openapi.json
	node scripts/generate-client.mjs
	bin/server export-i18n-keys > packages/i18n/dynamic-i18n-keys.gen.json
	cd apps/native && flutter pub get --enforce-lockfile
	cd apps/native && dart run ffigen --config ffigen.yaml
	cd apps/native && dart run pigeon --input pigeons/platform_bridge.dart
	node scripts/check-platform-bridge.mjs --generate
	node scripts/sync-flutter-l10n.mjs
	node scripts/prepare-flutter-api.mjs
	cd apps/native && dart run swagger_parser .dart_tool/native.json && dart run build_runner build

check: require-actionlint check-mobile-spec test-go test-web test-native
	actionlint

build-core-wasm: check-sdk-free
	node scripts/build-core-wasm.mjs --copy-web-generated
	node --test scripts/build-core-wasm.test.mjs

test-rust-core: check-sdk-free
	cargo test --locked -p stuhelper-core-rs -p stuhelper-core-ffi
	cargo build --locked --release -p stuhelper-core-ffi
	node scripts/check-rust-core.mjs
	node --test scripts/check-mobile-artifacts.test.mjs

.PHONY: check-sdk-free
check-sdk-free:
	@node -e 'for (const name of "$(MOBILE_SDK_ENV)".split(" ")) if (name in process.env) throw new Error(name + " leaked into routine builds")'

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
	node scripts/check-platform-bridge.mjs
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
