# StuHelper

StuHelper 是一个开源校园服务基础平台（AGPL-3.0），采用单向 Open-Core 架构：公开仓提供通用校园业务底座与多端基础框架，校级定制、风控和生产运维能力在扩展仓中通过编译期接口单向接入。

当前后端支持标准 OIDC 登录、四维角色授权、条款同意、个人资料、业务策略和只追加的操作审计。Web 和 Admin 保留现有页面。

## 本地体验

在仓库根目录运行 `docker compose up`。首次启动会自动构建镜像、初始化 PostgreSQL 18、执行数据库迁移与最小权限授权，并写入本地演示账号：

| 入口 | 地址 | 用户名 | 密码 |
| --- | --- | --- | --- |
| 用户端 Web | [http://localhost:5173](http://localhost:5173) | `member` | `demo-member` |
| 管理台 Admin | [http://localhost:5174](http://localhost:5174) | `admin` | `demo-admin` |

两个前端共用同一主机的会话 Cookie；如需同时登录两个身份，请分别使用无痕窗口或不同的浏览器配置文件。

Docker Compose 配置仅供本地开发使用。运行 `docker compose down` 可停止服务（默认保留数据卷）。

## 开发与测试

本地开发依赖 `Go 1.27.5`、`Node 24`、`pnpm 12.6`、`PostgreSQL 18`、`sqlc 1.31.1`、`golangci-lint 2.16` 与 `actionlint 1.7`。

运行测试前，需将 `STUHELPER_TEST_PG_BIN` 指向包含 `initdb` 和 `pg_ctl` 的目录，或将 `TEST_DATABASE_URL` 指向具备建库与建角色权限的隔离测试实例：

```sh
make setup
make generate
make check
make test-e2e
```

Go 测试包通过 `TestMain` 调用 `testpg.Run(m)`，按进程共享本地 PG18 实例。使用外部实例时，测试只管理自己创建的库和角色。相同迁移和种子配置的测试可共用一个 `testpg.Template`，每个用例克隆独立数据库，单独创建受限角色并执行真实授权。样例文件复制到各用例的 `Config.StorageRoot`。修改环境变量或全局日志的测试串行运行。

全栈 E2E 默认占用本机 `4310`–`4312` 端口。

### 后端子命令与环境变量

编译后的 `bin/server` 提供以下子命令：`migrate`、`print-grants`、`validate-config`、`serve`、`export-openapi`、`export-i18n-keys`。

直接启动服务时需配置 `DATABASE_URL`、`STUHELPER_RUNTIME_ROLE`、`STUHELPER_CURSOR_KEY` 与 `STUHELPER_ORIGINS`。数据库迁移使用表所有者连接执行，日常服务进程使用受限运行角色连接。演示账号仅限本地开发与隔离测试库使用：仅在 `migrate` 阶段同时配置本地 `STUHELPER_ORIGINS` 与 `STUHELPER_DEV_SEED=1` 时才会写入，`serve` 阶段不允许开启 `STUHELPER_DEV_SEED`。

本地密码登录默认关闭。仅在隔离环境的服务进程设置 `STUHELPER_LOCAL_AUTH=1` 才会开放登录入口。演示账号种子与登录开关独立。此阶段直接更新初始迁移，请使用新的 PostgreSQL 18 数据库，已有的 M0 开发库不会自动升级。

启用 OIDC 时配置 `STUHELPER_OIDC_ISSUER`、`STUHELPER_OIDC_CLIENT_ID`、`STUHELPER_OIDC_CLIENT_SECRET` 与 `STUHELPER_OIDC_REDIRECT_URL`。回调地址使用浏览器访问的同源 `/api/v1/auth/oidc/callback`，在服务商处登记完整 URL。首次登录按签发者和主体创建账号，关闭注册后已绑定的账号仍可登录。

## 目录结构

```text
backend/   服务端入口、公开扩展接口（pkg/app）、领域模块、迁移与 sqlc 查询
packages/  OpenAPI 生成的 TypeScript 客户端、Vue 运行时封装与多语言词典
apps/      用户端 Web、管理台 Admin 以及小程序和原生端设计说明
assets/    品牌图标与字标资源
docs/      架构设计与研发测试规范
scripts/   OpenAPI 客户端生成、多语言完整性校验与词条差异导出脚本
e2e/       基于真实 PostgreSQL 18、Go 后端、Vite 构建产物与 Chromium 的端到端测试
```

更多信息请参阅 [贡献指南](CONTRIBUTING.md)、[安全说明](SECURITY.md)、[行为准则](CODE_OF_CONDUCT.md) 与 [许可证](LICENSE)。
