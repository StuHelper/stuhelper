# StuHelper

学生可以用 StuHelper 搜索课程和教师、查课表、写评价、分享资料、加入群组或参与校园讨论。管理员可以分配权限、调整业务策略、审核内容和查阅审计。用户端提供八种语言，阿拉伯语使用从右向左的布局。管理端提供中英文。

本仓按 AGPL-3.0 发布，可独立运行。学校定制通过扩展接口接入，依赖从扩展指向公开核心。存储支持本地目录、S3、COS 和 BHpan。想先体验界面，可直接使用下面的 Docker Compose。

## 本地体验

在仓库根目录运行 `docker compose up`。首次启动会构建镜像、初始化 PostgreSQL 18、执行迁移和授权，并写入隔离开发环境的演示账号。

| 入口 | 地址 | 用户名 | 密码 |
| --- | --- | --- | --- |
| 用户端 Web | [http://localhost:5173](http://localhost:5173) | `member` | `demo-member` |
| 管理台 Admin | [http://localhost:5174](http://localhost:5174) | `admin` | `demo-admin` |

两个前端共享同一主机的会话 Cookie。同时使用两种身份时，请分开浏览器配置文件或使用无痕窗口。

Docker Compose 配置仅供本地开发使用。运行 `docker compose down` 可停止服务（默认保留数据卷）。

## 开发与测试

全仓开发按以下清单准备。只开发小程序时可先看[小程序入门](apps/miniprogram/README.md)，原生端联调见[Flutter 开发说明](apps/native/README.md)。

| 用途 | 工具 |
|---|---|
| 后端和前端 | Go 1.27.5、Node 24、pnpm 12.30.1、PostgreSQL 18 |
| 原生端与共享内核 | [Flutter 3.50.4](.flutter-version)、rustup 和锁定的 Rust 1.101.0 及 WASM 目标（`rust-toolchain.toml`） |
| 生成绑定 | libclang 开发包（Linux CI 使用 `libclang-dev`）、cbindgen 0.29.4 |
| 开发检查 | Linux amd64 和 arm64 上的 `./scripts/install-tools.sh` 安装并校验 cbindgen、sqlc、actionlint、golangci-lint 和 gitleaks。可指定其中一个工具名。Make 从 `${STUHELPER_TOOLS_DIR:-$HOME/.cache/stuhelper-tools}/bin` 查找工具 |

测试前，将 `STUHELPER_TEST_PG_BIN` 指向含 `initdb` 和 `pg_ctl` 的目录，或将 `TEST_DATABASE_URL` 指向有建库、建角色权限的隔离实例。在根目录执行下列命令。

```sh
./scripts/install-tools.sh
make setup
make generate
make check
make check-security
make test-e2e
```

`make check-security` 需要联网，单独检查 Git 历史、工作目录、Go 调用路径与前端依赖。工作流的触发条件和单项复现方法见[研发流程](docs/workflow.md)。

Go 测试包通过 `TestMain` 调用 `testpg.Run(m)`，按进程共享本地 PG18 实例。使用外部实例时，测试只管理自己创建的库和角色。相同迁移和种子配置的测试可共用一个 `testpg.Template`，每个用例克隆独立数据库，单独创建受限角色并执行真实授权。样例文件复制到各用例的 `Config.StorageRoot`。修改环境变量或全局日志的测试串行运行。

每份全栈 E2E 脚本在回环地址上动态分配后端、Web、管理端和测试 OIDC 提供方的端口。手动体验用上面的 Compose 地址。

### 后端子命令与环境变量

按 `bin/server` 的子命令准备配置。数据库连接通过进程环境传入，运行服务和迁移使用不同身份。

| 子命令 | 必要条件与结果 |
|---|---|
| `serve`、`validate-config` | 提供运行角色的 `DATABASE_URL`、允许来源和游标签名密钥，按启用的功能补齐配置。前者启动服务，后者校验配置 |
| `migrate` | 用迁移所有者的 `DATABASE_URL`。无种子时可以省略来源，提供后仍会校验。写演示数据须指定本机来源 |
| `print-grants` | 按运行角色名输出 SQL。由迁移所有者执行，见[授权核对步骤](SECURITY.md) |
| `export-openapi`、`export-i18n-keys` | 离线导出，不需要数据库连接或登录服务凭据 |

| 环境变量 | 用途与默认值 |
| --- | --- |
| `DATABASE_URL` | 连接目标库，身份取决于上表中的操作 |
| `STUHELPER_ORIGINS` | 逗号分隔的完整来源，不带路径。只要包含非本机来源，整组都须使用 HTTPS |
| `STUHELPER_CURSOR_KEY` | 至少 32 字节，用于签名分页游标，同一服务的实例共用 |
| `STUHELPER_WEBHOOK_SECRET_KEY`、`STUHELPER_WEBHOOK_SECRET_KEYS_PREV` | 可选的 Webhook 现用密钥和逗号分隔的历史密钥。每项至少 32 字节，不能只配置历史列表 |
| `STUHELPER_ADDR` | HTTP 监听地址，默认 `:8080`。 |
| `STUHELPER_RUNTIME_ROLE` | 已创建的受限运行角色，默认 `stuhelper_runtime`。 |
| `STUHELPER_STORAGE_DRIVER`、`STUHELPER_STORAGE_ROOT` | 默认 `local` 和 `data/storage`。迁移与服务进程共用可写目录，远端驱动也需本地暂存。其他 `STUHELPER_STORAGE_*` 变量见[存储配置](docs/architecture.md#存储媒体与资料)。 |

演示数据仅供隔离环境使用。只有在 `migrate` 时指定本机来源并显式设置 `STUHELPER_DEV_SEED=1` 才写入种子。运行 `serve` 前关闭它。密码登录默认关闭，在隔离环境设置 `STUHELPER_LOCAL_AUTH=1` 可独立开启。

启用 OIDC 时设置 `STUHELPER_OIDC_ISSUER`、`STUHELPER_OIDC_CLIENT_ID` 和 `STUHELPER_OIDC_REDIRECT_URL`。按客户端的注册要求提供 `STUHELPER_OIDC_CLIENT_SECRET`。回调使用浏览器访问的同源 `/api/v1/auth/oidc/callback`，向服务商登记完整 URL。首次登录按签发者和主体创建账号，关闭注册后已绑定账号仍可登录。

### Webhook 密钥轮换

未配置专用密钥时，服务用游标签名密钥保护 Webhook 签名密钥。启用专用密钥后只读显式列出的版本。首次切换时，将仍用于解密存量记录的原游标密钥纳入历史列表，与新密钥同时生效。后续轮换同样保留仍有引用的版本。

切换前后在隔离环境验证已有订阅能投递。确认相关密文已迁移或记录已删除后，才能移除旧密钥。等待一段时间无法替代这项核对。

## 目录结构

[后端领域目录](backend/internal/domains)包含 18 个业务领域和独立的 `system` 服务。组合入口（`backend/pkg/app/app.go`）注册 22 个内建扩展，其中 12 个参与账号注销。变更跨域写入前先核对[架构说明](docs/architecture.md)中的加锁和清理顺序。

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
