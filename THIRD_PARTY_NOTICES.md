# 第三方组件

下表列出 StuHelper 直接使用的组件及其许可证。具体版本与传递依赖见 `go.mod`、`go.sum`、各工作区的 `package.json` 和 `pnpm-lock.yaml`。命令行工具的版本和校验值见 `scripts/install-tools.sh`。

| 用途 | 组件 | 许可证 |
| --- | --- | --- |
| Go 与标准扩展 | Go、`golang.org/x/crypto`、`golang.org/x/oauth2`、`golang.org/x/image` | BSD-3-Clause |
| Wiki 变更行数统计 | `github.com/aymanbagabas/go-udiff` v0.4.2 | MIT、BSD-3-Clause |
| 文本差异与行内标记 | `diff` (jsdiff) 10.0.1 | BSD-3-Clause |
| Wiki Markdown 编辑器 | CodeMirror 6（`@codemirror/view`、`state`、`lang-markdown`、`language`、`autocomplete`、`commands`） | MIT |
| Markdown 解析 | `github.com/yuin/goldmark` | MIT |
| HTTP、数据库、依赖注入 | `huma/v2`、`chi/v5`、`pgx/v5`、`goose/v3`、`go.uber.org/fx` | MIT |
| 身份认证 | `go-oidc/v3`、`go-jose/v4` | Apache-2.0 |
| 对象存储 | `aws-sdk-go-v2`、`aws-sdk-go-v2/credentials`、`aws-sdk-go-v2/service/s3` | Apache-2.0 |
| 对象存储与类型识别 | `cos-go-sdk-v5`、`mimetype` | MIT |
| 任务队列与缓存 | `river`、`river/riverdriver/riverpgxv5`、`river/rivertype`、`golang-lru/v2` | MPL-2.0 |
| 数据库 | PostgreSQL | PostgreSQL License |
| 界面与路由 | `vue`、`vue-router`、`vue-i18n`、`reka-ui`、`ant-design-vue`、`vue-sonner` | MIT |
| 图标 | `lucide-vue-next` | ISC，源自 Feather 的部分适用 MIT |
| 预览 | `pdfjs-dist` | Apache-2.0 |
| 客户端与查询 | `openapi-fetch`、`openapi-typescript`、`@tanstack/query-core`、`@tanstack/vue-query` | MIT |
| 构建与样式 | Node.js、pnpm、`vite`、`@vitejs/plugin-vue`、`tailwindcss`、`@tailwindcss/vite` | MIT |
| 类型与测试 | `typescript`、`@playwright/test` | Apache-2.0 |
| 前端检查 | `vue-tsc`、`@types/node`、`eslint`、`eslint-plugin-vue`、`vue-eslint-parser`、`typescript-eslint`、`vitest`、`jsdom` | MIT |
| 生成与工作流检查 | `sqlc`、`actionlint` | MIT |
| Go 静态检查 | `golangci-lint` | GPL-3.0 |

再分发时请保留相应的版权声明与许可文本。各组件附带的第三方代码及资源以对应版本随附的许可证和声明为准。

## 移动端计算内核与构建期工具预登记（待 Phase 1A 锁定）

公开核心仓后续按 [计算内核规范](docs/mobile/kernel.md) 与 [工具链规范](docs/mobile/toolchain.md) 新增的自研 Rust 模块统一沿用本仓库既有 `AGPL-3.0` 许可证（具体贡献与官方组合发行条款见 [CONTRIBUTING.md](CONTRIBUTING.md)）。

下表为已通过许可证核查、计划在 Phase 1A 引入的构建期工具与预期第三方 Rust 依赖。当前仓库尚未引入这些依赖或可执行工具；正式落地时须在 `Cargo.lock`、`apps/native/pubspec.lock` 与 `scripts/install-tools.sh` 中锁定精确版本号与 SHA-256 校验值，并将对应条目迁入上方的已使用组件清单。

| 状态 | 用途 | 组件 | 许可证 | 边界说明 |
| --- | --- | --- | --- | --- |
| 待 Phase 1A 锁定 | C ABI 头文件生成（构建期 CLI） | `cbindgen` | MPL-2.0 | 仅作为独立构建期命令行工具运行，不链接进入任何运行时二进制产物；引入时在 `scripts/install-tools.sh` 固定版本与 SHA-256 |
| 待 Phase 1A 锁定 | Dart FFI 绑定生成（构建期工具） | `ffigen` | BSD-3-Clause | 仅在修改 C ABI 头文件时随 `make generate` 调用，不进入运行时产物 |
| 待 Phase 1A 锁定 | 标准 SHA-256 计算原语 | `sha2` | MIT / Apache-2.0 | RustCrypto 密码哈希原语，供共享纯计算内核使用 |
| 待 Phase 1A 锁定 | WebAssembly 二进制特性校验（构建期） | `wasmparser` / `wasm-tools` | Apache-2.0 WITH LLVM-exception OR Apache-2.0 OR MIT | 用于构建与持续集成阶段按严格 MVP 配置（`wasm-tools validate --features=mvp` 或等价 `wasmparser` 配置）校验 WASM 特性集与零 `imports` 约束，不进入客户端运行时 |
