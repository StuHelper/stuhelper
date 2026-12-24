# StuHelper

StuHelper 是一个开源校园服务基础平台（AGPL-3.0），采用单向 Open-Core 架构：公开仓提供通用校园业务底座与多端基础框架，校级定制、风控和生产运维能力在扩展仓中通过编译期接口单向接入。

M0 至 M3c 和本轮加固已完成。用户可在 Web 上登录、签署协议、管理资料，检索多校课程和教师，发布评价、分享资料、参与社区讨论、整理收藏并接收站内通知。Admin 提供四维授权、策略中心、内容审核和审计查询。Web 支持 8 种语言，按需加载非中文词典，阿拉伯语使用 RTL 布局。Admin 提供中英文。

后端在 `internal/domains` 下组织 12 个领域和独立的 `system` 服务。`app.New` 组装的内建扩展中，社区、资料、评课、收藏、媒体、通知 6 个参与账号注销清理。存储支持本地目录、S3、COS 和 BHpan。详见[架构说明](docs/architecture.md)。

## 本地体验

在仓库根目录运行 `docker compose up`。首次启动会自动构建镜像、初始化 PostgreSQL 18、执行数据库迁移与最小权限授权，并写入本地演示账号：

| 入口 | 地址 | 用户名 | 密码 |
| --- | --- | --- | --- |
| 用户端 Web | [http://localhost:5173](http://localhost:5173) | `member` | `demo-member` |
| 管理台 Admin | [http://localhost:5174](http://localhost:5174) | `admin` | `demo-admin` |

两个前端共用同一主机的会话 Cookie；如需同时登录两个身份，请分别使用无痕窗口或不同的浏览器配置文件。

Docker Compose 配置仅供本地开发使用。运行 `docker compose down` 可停止服务（默认保留数据卷）。

## 开发与测试

准备 Go 1.27.5、Node 24、pnpm 12.30.1、PostgreSQL 18 和 [.flutter-version](.flutter-version) 指定的 Flutter Stable。参见[原生端开发说明](apps/native/README.md)。Linux amd64 和 arm64 可用 `./scripts/install-tools.sh` 安装并校验固定版本的 sqlc、actionlint、golangci-lint 和 gitleaks，也可在命令后指定工具名。Make 自动从 `${STUHELPER_TOOLS_DIR:-$HOME/.cache/stuhelper-tools}/bin` 查找工具。

运行测试前，需将 `STUHELPER_TEST_PG_BIN` 指向包含 `initdb` 和 `pg_ctl` 的目录，或将 `TEST_DATABASE_URL` 指向具备建库与建角色权限的隔离测试实例：

```sh
./scripts/install-tools.sh
make setup
make generate
make check
make check-security
make test-e2e
```

`make check-security` 需要联网。它用 gitleaks 扫描 Git 历史和工作目录，用 govulncheck 检查 Go 漏洞，并运行 `pnpm audit --audit-level=moderate`。独立的 `Security` 工作流在推送到 `develop` 或 `main`、PR 目标为这两个分支之一时运行安全扫描，也支持手动触发（`workflow_dispatch`），不跳过文档改动；`CI` 中 `verify` 与 `backend` 并行，`e2e` 复用 `verify` 的构建产物。详见[研发流程](docs/workflow.md)。

Go 测试包通过 `TestMain` 调用 `testpg.Run(m)`，按进程共享本地 PG18 实例。使用外部实例时，测试只管理自己创建的库和角色。相同迁移和种子配置的测试可共用一个 `testpg.Template`，每个用例克隆独立数据库，单独创建受限角色并执行真实授权。样例文件复制到各用例的 `Config.StorageRoot`。修改环境变量或全局日志的测试串行运行。

全栈 E2E 默认占用本机 `4310`–`4312` 端口。

### 后端子命令与环境变量

编译后的 `bin/server` 提供以下子命令：`migrate`、`print-grants`、`validate-config`、`serve`、`export-openapi`、`export-i18n-keys`。

| 环境变量 | 用途与默认值 |
| --- | --- |
| `DATABASE_URL` | 必填。迁移和执行授权 SQL 用所有者连接，服务用受限角色连接。 |
| `STUHELPER_ORIGINS` | 必填。用逗号分隔完整来源，不带路径。非本机来源必须使用 HTTPS。 |
| `STUHELPER_CURSOR_KEY` | 服务必填。用于签名分页游标，至少 32 字节，同一服务的实例共用。 |
| `STUHELPER_WEBHOOK_SECRET_KEY`、`STUHELPER_WEBHOOK_SECRET_KEYS_PREV` | 可选，生产推荐配置。用于加密开放平台 Webhook 签名密钥（至少 32 字节，未配置时回退至 `STUHELPER_CURSOR_KEY`）。轮换时先将旧密钥移入逗号分隔的 `STUHELPER_WEBHOOK_SECRET_KEYS_PREV`，启用新 `STUHELPER_WEBHOOK_SECRET_KEY` 发布，待旧记录完成重加密或过期后再移除旧密钥。 |
| `STUHELPER_ADDR` | HTTP 监听地址，默认 `:8080`。 |
| `STUHELPER_RUNTIME_ROLE` | 已创建的受限运行角色，默认 `stuhelper_runtime`。 |
| `STUHELPER_STORAGE_DRIVER`、`STUHELPER_STORAGE_ROOT` | 默认 `local` 和 `data/storage`。迁移与服务进程共用可写目录，远端驱动也需本地暂存。其他 `STUHELPER_STORAGE_*` 变量见[存储配置](docs/architecture.md#存储媒体与资料)。 |

演示数据仅供隔离环境使用。只有在 `migrate` 时指定本机来源并显式设置 `STUHELPER_DEV_SEED=1` 才写入种子。运行 `serve` 前关闭它。密码登录默认关闭，在隔离环境设置 `STUHELPER_LOCAL_AUTH=1` 可独立开启。

启用 OIDC 时配置 `STUHELPER_OIDC_ISSUER`、`STUHELPER_OIDC_CLIENT_ID`、`STUHELPER_OIDC_CLIENT_SECRET` 与 `STUHELPER_OIDC_REDIRECT_URL`。回调地址使用浏览器访问的同源 `/api/v1/auth/oidc/callback`，在服务商处登记完整 URL。首次登录按签发者和主体创建账号，关闭注册后已绑定的账号仍可登录。

## 目录结构

```text
backend/   服务端入口、公开扩展接口（pkg/app）、领域模块、迁移与 sqlc 查询
packages/  OpenAPI 生成的 TypeScript 客户端、Vue 运行时封装与多语言词典
apps/      用户端 Web、管理台 Admin、微信小程序和 Flutter 原生端
assets/    品牌图标与字标资源
docs/      架构设计与研发测试规范
scripts/   OpenAPI 客户端生成、多语言完整性校验与词条差异导出脚本
e2e/       基于真实 PostgreSQL 18、Go 后端、Vite 构建产物与 Chromium 的端到端测试
```

更多信息请参阅 [贡献指南](CONTRIBUTING.md)、[安全说明](SECURITY.md)、[行为准则](CODE_OF_CONDUCT.md) 与 [许可证](LICENSE)。
