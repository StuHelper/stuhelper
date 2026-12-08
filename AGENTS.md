# StuHelper 工程约定

更新日期：2026-12-09。

开发贡献见 [CONTRIBUTING.md](CONTRIBUTING.md)，安全漏洞报告见 [SECURITY.md](SECURITY.md)，文档写法见 [docs/authoring.md](docs/authoring.md)。

## 硬性规定

1. **保密与脱敏**：生产配置、密钥、Cookie、Token、学校核验细节、原始学籍、支付报文、真实测试账号和数据库备份只放在获准的私有环境；公开代码、日志与测试夹具必须脱敏。
2. **优先使用成熟开源库**：
   - **选型原则**：协议请求、客户端与服务端缓存、参数校验、数据库迁移与 SQL 代码生成、限流、事务队列、日期时区、UI 基础组件、国际化、加解密、压缩包解析、HTML 过滤、监控和网络层 Mock，直接使用该领域广泛采用、持续维护的成熟开源库。
   - **避免重复造轮子**：未经项目负责人书面同意，不要自行编写超过 30 行的通用解析器、缓存淘汰或并发锁、限流器、DOM 坐标定位浮层，也不要在业务源码里写本地模拟服务器。
   - **依赖准入要求**：① 选用官方、基金会或细分领域主流库，类型定义完整；② 许可证合规并记入 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)；③ `@stuhelper/sdk` 不直接引用浏览器 DOM 或微信 `wx`，支持 ESM Tree-shaking；④ 同类功能全项目只用一种库，不混装多套同类库。
   - **跨端 SDK（`@stuhelper/sdk`）**：提供全模块 OpenAPI 生成类型、`openapi-fetch`、`Valibot`（或编译期静态校验器，不打入完整 OpenAPI JSON）、`@tanstack/query-core`、`@yornaath/batshit` 批量合并及 `403 challenge_required` 挂起重放；`dist/` 不入 Git。
   - **前端应用（Web / Admin）**：使用 `@tanstack/vue-query`、`Pinia`（只存本地界面状态）、`@vueuse/router`（`useRouteQuery` 同步 URL `?query`）和 `MSW`；Web 交互组件使用 `reka-ui` 和 `vue-sonner`；Admin 使用单包 `Vue 3 + Ant Design Vue + AdminShell`。
   - **Go 数据层与接口（PostgreSQL 18）**：使用 `pgx/v5`（`pgxpool`）+ `sqlc` + `squirrel`（仅用于动态筛选，禁拼 SQL）与统一迁移工具（`Atlas` 或 `goose`，带递增唯一版本、SHA256 与 `pg_advisory_lock`）；HTTP 用 `oapi-codegen v2` 与 RFC 9457 `ProblemDetails`。
   - **Go 运行设施**：防击穿与限流使用 `singleflight`、`expirable LRU` 与 `golang.org/x/time/rate`；跨模块 Outbox 复用 `stuhelper-platform` 的 PG18 `UUIDv7` + `FOR UPDATE SKIP LOCKED`（或 `River`）；监控接入 `OpenTelemetry Go SDK`。
3. **模块与数据库隔离**：每个逻辑模块独占 PostgreSQL 18 schema 与迁移脚本；独立模块仓使用独立数据库运行账号，合仓内的子模块共用该仓运行账号与连接池（审计和清理使用独立维护账号）；禁止跨模块直接查表或导入内部包。
4. **Go 目录分层**：模块内按 `httpapi/ → 根包（或子域包）Service → postgres/` 单向调用；领域接口和核心业务放在根包或子域包，HTTP 处理放在 `httpapi/`，数据库查询放在 `postgres/`；私有 `stuhelper-backend` 只负责模块组装和运行接入。
5. **实时鉴权与三级缓存**：读请求先实时校验登录人、学校范围和内容状态；客户端用 `TanStack Query`（L1），常规受保护读接口返回 `Cache-Control: private, no-cache` 和基于 `revision` 的强 `ETag`（命中返回 `304`，L2），服务端热点用 `singleflight` + `expirable LRU`（L3）；凭据、实名原值、挑战码和错误用 `no-store`。
6. **业务参数可配置**：不要在 Go 或 TypeScript 代码中写死业务阈值、配额、保留期、冷却期、起始学期、注销冷静期、条数上限或榜单缓存时间。可调参数统一通过 Schema 注册到后台配置中心，支持上下界校验、乐观锁和修改审计。
7. **事务与幂等**：本地业务写入、操作审计和 outbox 事件放在同一个数据库事务提交；可重试写接口保证幂等，事件消费按 event ID 去重并核对 `revision`；调用外部写接口超时后先查询结果，不要盲目自动重发。
8. **接口契约与正式构建**：修改 HTTP 接口先改提供方 OpenAPI，再生成 `oapi-codegen` 服务端代码并更新 `@stuhelper/sdk`，禁止手改生成文件；正式 Go 构建与检查必须设置 `GOWORK=off`。
9. **工作树与分支**：根仓和 `workspace/<仓库名>` 主目录平时停在干净的 `develop` 分支；开发任务统一在 `workspace/worktrees/<任务>/<仓库名>` 新建短期分支；PR squash 合入 `develop` 后及时运行 `git worktree remove` 清理工作树和已合并本地分支。
10. **临时文件放仓库外**：本地二进制检查工具放在 `.tools/`，测试输出放在 `test-results/` 与 `playwright-report/`；一次性脚本、调试日志、截图、虚拟环境和回执统一放在工作区上层的 `../.stuhelper_local/<任务>/`（权限 `0700`），不在仓库内散放临时文件。
11. **多语言与品牌源文件**：界面默认中文，新增文案补齐八种语言并支持阿拉伯语从右向左（RTL）布局，Web/Admin（`.vue`、`.ts`）和微信小程序（`.wxml`、`.ts`）禁止直接写未走词典的中文文案；主站图标只改 `assets/logo/hxb.svg` 和 `assets/logo/wordmark.svg`，再用 `assets/generate_icons.py` 导出校验。
12. **发布与真实验证授权**：Casdoor 直接使用官方镜像；打版本 tag、推正式镜像、调整云服务付费额度、改动生产环境或用真实账号测试，每次都须先取得项目负责人对具体范围的授权。

## 常用命令与检查

```bash
make setup && make hooks && make check                         # 安装依赖、挂载 git hook 并运行根仓检查
mani sync && mani run fetch --all && mani run ff --all         # 补齐子仓并将干净的主目录快进到最新 develop
mani run prune --all                                           # 清理各仓失效的 worktree 记录
mani run check --tags code                                     # 运行所有已检出代码仓各自的检查
node scripts/workspace.mjs contracts                           # 检查跨仓 OpenAPI 来源提交与兼容性
pnpm run test:e2e                                              # 运行公开应用八语言浏览器联调
```

- **改代码与修 Bug**：先写能复现问题或覆盖边界的测试，再改实现；关键业务场景在 `architecture/modules.yaml`、`module.yaml` 或 `module.json` 的 `scenario_tests` 登记真实测试函数名。
- **暂存与汇报**：按明确文件路径执行 `git add <文件>`，不用 `git add .`；汇报结果时把本地单测、隔离数据库/浏览器测试、远端 CI、真实账号验证和线上部署分开写清楚。

## 按需查阅

只读与当前任务相关的文件；跨仓改接口、写数据库迁移、新增可调业务参数、编写前端状态逻辑或准备发版时，先看 `.agents/skills/` 下对应的 `SKILL.md`：

| 任务内容 | 查阅位置 |
| --- | --- |
| 模块划分、依赖与技术栈选型 | [architecture/modules.yaml](architecture/modules.yaml)、[模块仓库划分](docs/design/module-repositories.md)、[平台架构](docs/design/platform-architecture.md)、[ADR-0006](docs/adr/0006-standard-stack-and-admin-architecture.md) |
| 跨仓改接口与 `@stuhelper/sdk` 同步 | [.agents/skills/contract-sync](.agents/skills/contract-sync/SKILL.md) |
| PostgreSQL 18 迁移、sqlc 与 Outbox | [.agents/skills/module-persistence](.agents/skills/module-persistence/SKILL.md) |
| 新增或修改后台可调业务参数 | [.agents/skills/dynamic-policy](.agents/skills/dynamic-policy/SKILL.md) |
| 前端查询缓存、URL 参数与风控验证重放 | [.agents/skills/client-state-ux](.agents/skills/client-state-ux/SKILL.md) |
| 联合版本发布与锁文件校验 | [.agents/skills/joint-release](.agents/skills/joint-release/SKILL.md) |
| 模块事件、幂等与启停 | [模块通信协议](docs/spec/module-protocol.md)、[模块生命周期](docs/spec/module-lifecycle.md) |
| 评课、学生认证、风控与管理后台 | [课程评价规格](docs/spec/academic-content.md)、[学生认证接口](docs/spec/student-verification.md)、[访问风控规格](docs/spec/access-guard.md)、[管理角色与配置](docs/spec/admin-operations.md) |
| 登录会话、多端策略与信息查询 | [SSO 兼容规格](docs/spec/sso-compatibility.md)、[原生多端设计](docs/design/native-clients.md)、[全站信息查询](docs/spec/information-query.md) |
| 多语言、业务术语与品牌图标 | [国际化规格](docs/spec/internationalization.md)、[术语表](docs/spec/terminology.md)、[品牌设计规范](docs/design/brand-logo-system.md) |
| 工作树、本地检查、CI 与依赖维护 | [开发工作区](docs/guide/development-workspace.md)、[检查指南](docs/guide/repository-checks.md)、[CI 规格](docs/spec/ci-runners.md)、[依赖维护](docs/guide/dependency-maintenance.md) |
| 编写和修改文档 | [文档维护约定](docs/authoring.md)（单段不超过 350 个可见字符，同步更新 `updated` 日期与导航） |

## 沟通与写作

- **直接陈述结论与规则**：开头直接写结论、做法、参数和适用条件；省掉客套、前置免责声明、自我辩解和过程流水账，证据不足时直接指出缺哪项事实。
- **说人话，禁用空洞黑话**：用工程师日常使用的平实中文和准确技术名词，写清谁在什么条件下做什么、返回什么结果；禁止使用生造词、套话或管理黑话。
- **正向写当前架构**：技术文档直接说明现在的架构怎么工作和禁止哪些操作，不在常规文档里反复纠缠已废弃的历史写法或留“重构前暂留”之类的过渡补丁话术；方案背景和取舍统一写在 `docs/adr/`。
- **处理边界**：尚未敲定的产品选择标 `InReview`，已获授权的事项在当前任务范围内直接完成；Goal Mode 下减少打扰，自主完成排查和验证。
