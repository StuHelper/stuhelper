# 第三方组件与许可证声明

StuHelper 自身的代码与文档采用 [AGPL-3.0-only](LICENSE) 许可证发布。

以下列出项目接入的外部软件与上游代码许可说明。各仓库通过 `go.mod`、`package.json` 和对应锁文件引入的常规开源库，各自适用其上游许可证，可在各仓库依赖清单中查阅。

## 独立软件与上游组件

| 组件或仓库 | 来源与使用方式 | 许可证说明 |
| --- | --- | --- |
| Casdoor SSO | 独立部署官方 `casbin/casdoor` 发行镜像，后端通过标准 OIDC 与官方 HTTP API 接入，不修改或重打包上游源码 | 上游采用 Apache-2.0 许可证 |
| Koishi 机器人 | 开启机器人功能时作为独立进程运行，通过受权 HTTP 接口调用平台模块 | 上游采用 MIT 许可证 |
| `stuhelper-admin` 内含上游文件 | 管理端仓库中凡带有 [Vben Admin](https://github.com/vbenjs/vue-vben-admin) 上游版权头或记录于 `vendor/vben.json` 的文件（管理端目标架构见 [ADR-0006](docs/adr/0006-standard-stack-and-admin-architecture.md)） | 对应上游文件保留 MIT 许可证全文（管理端仓 `LICENSES/Vben-MIT.txt`），StuHelper 自有业务代码按 AGPL-3.0-only 发布 |

## 标准依赖与许可证概况

各代码仓库在 `go.mod`、`package.json` 与对应锁文件中采用以下主流开源库（均不修改上游源码，按原许可证合规使用）：

- **Go 后端基础设施**：`pgx/v5`（MIT）、`sqlc`（MIT）、`Masterminds/squirrel`（MIT）、`oapi-codegen/v2`（Apache-2.0）、`pressly/goose/v3`（MIT）、`hashicorp/golang-lru/v2`（MPL-2.0）、`golang.org/x/sync` 与 `golang.org/x/time`（BSD-3-Clause）、`OpenTelemetry Go SDK`（Apache-2.0）、`prometheus/client_golang`（Apache-2.0）。
- **TypeScript SDK 与前端应用**：`openapi-fetch` 与 `openapi-typescript`（MIT）、`valibot`（MIT）、`@tanstack/query-core` 与 `@tanstack/vue-query`（MIT）、`@yornaath/batshit`（MIT）、`pinia`（MIT）、`@vueuse/core` 与 `@vueuse/router`（MIT）、`reka-ui`（MIT）、`vue-sonner`（MIT）、`ant-design-vue`（MIT）、`msw`（MIT）、`esbuild`（MIT）。

## 字体与文档工具

- 品牌文字标志参考 `JetBrains Mono`（SIL Open Font License 1.1），导出 SVG 时已转为轮廓路径，仓库不分发字体文件。
- 文档站点本地预览与构建通过 `MkDocs`、`Material for MkDocs` 及 `mkdocs-mermaid-zoom` 执行，不在仓库内复制上游主题代码。

## 子仓库独立声明

其他模块仓库若包含协议参考、上游代码副本或驱动补丁（例如私有仓 `stuhelper-verification/adapters` 中的 `go-ora` 与 `bbolt` 声明），均在该仓库对应的 `NOTICE.md` 和许可证目录中单独记录版权信息与文件摘要。
