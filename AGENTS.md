# StuHelper 工程约定

更新日期：2026-12-09。

开发贡献见 [CONTRIBUTING.md](CONTRIBUTING.md)，安全漏洞报告见 [SECURITY.md](SECURITY.md)，文档写法见 [docs/authoring.md](docs/authoring.md)。

## 硬性规定

1. **保密与脱敏**：生产配置、密钥、Cookie、Token、学校核验细节、原始学籍、支付报文、真实测试账号和数据库备份只放在获准的私有环境；公开代码、日志与测试夹具必须脱敏，防止泄露凭据和个人隐私。
2. **依赖选型与禁止重复造轮子（Adopt over Build）**：
   - **行业标准库优先**：协议通信、客户端与服务端缓存防击穿、Schema/参数校验、数据库迁移与 SQL 生成、限流熔断、事务队列、日期时区、无头 UI 交互原语、国际化复数与 AST 检查、加密哈希、压缩包解析、HTML 安全清洗、可观测性及测试 Mock，一律优先选用该生态高星、活跃维护、经生产验证的行业事实标准开源库。
   - **严禁手搓通用轮子**：未经项目负责人书面豁免，禁止在任何仓库手写超过 30 行的通用解析器、自定义缓存淘汰/锁调度、自定义限流器、原生 DOM 坐标计算浮层或山寨版测试 Mock 服务器。
   - **四项准入标准**：① **事实标准**（官方/基金会项目或细分领域头部标准，活跃且类型完备）；② **许可证**（合规并登记至 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)）；③ **宿主与体积边界**（`stuhelper-sdk-ts` 须宿主无关、不耦合 DOM 或 `wx` 且支持 ESM Tree-shaking）；④ **同层唯一选型**（全工作区同一领域只留一套标准库，禁止竞品混装）。
   - **前端与跨端 SDK 栈**：`@stuhelper/sdk` 统一承载全模块 OpenAPI 类型、`openapi-fetch`、`Valibot`（或编译期静态校验，不塞入完整 OpenAPI JSON）、`@tanstack/query-core`、`@yornaath/batshit` 微批合并与 `403 challenge_required` 挂起重放，禁提交 `dist/`。
   - **Vue 双端与 UI 栈**：Web 与 Admin 统一用 `@tanstack/vue-query`、`Pinia`（仅本地 UI）、`@vueuse/router`（`useRouteQuery` 同步 `?query`）与 `MSW`；Web 原语收口至 `reka-ui` 与 `vue-sonner`；Admin 剥离 Vben，收口为单包 `Ant Design Vue + AdminShell`。
   - **Go 后端数据与契约栈（PG18 基线）**：数据层统一使用 `pgx/v5`（`pgxpool`）+ `sqlc` + `squirrel`（仅动态筛选，严禁拼接 SQL）与单一标准迁移工具（`Atlas` 或 `goose`，递增唯一版本号、SHA256 与 `pg_advisory_lock`）；HTTP 采用 `oapi-codegen v2` Strict Server 与 RFC 9457 `ProblemDetails`。
   - **Go 运行基础设施**：缓存用 `singleflight` + `expirable LRU`，限流用 `x/time/rate`；Outbox 复用 `platform` PG18 `UUIDv7` + `SKIP LOCKED`（或 `River`）；观测接入 `OpenTelemetry`（`otelhttp`、`otelpgx`、`Prometheus`），废除私有 `DiagnosticHook`。
3. **模块与数据库隔离**：每个逻辑模块独占 PostgreSQL schema 与迁移脚本；独立模块仓独占运行账号，高内聚合仓子模块共享运行账号与连接池（审计与清理走维护账号）；禁止跨模块查表或导入内部包。
4. **代码分层与 Go 目录规范**：Go 模块按 `httpapi/ → 模块根包（或子域包）Service → postgres/` 单向调用；领域接口与核心 Service 放根包或子域包，HTTP 适配留 `httpapi/`，PG18 `sqlc` 留 `postgres/`；私有 `stuhelper-backend` 只做组装和宿主适配。
5. **服务端实时鉴权与三级缓存**：读链路一律先实时检查登录人、学校范围和内容状态，故障直接拒绝；L1 用 `TanStack Query`，L2 常规受保护读接口返回 `private, no-cache` + 基于 `revision` 的强 `ETag`（命中返回 `304`），L3 用 `singleflight` + `expirable LRU`；敏感凭据、实名原值与挑战码保留 `no-store`。
6. **业务参数零硬编码**：严禁在 Go 或 TypeScript 源码中硬编码业务阈值、配额、保留期、冷却期、起始学期、注销冷静期、上限或榜单 TTL。所有可调业务参数必须通过 Schema 注册表纳入管理端 Schema-Driven 统一配置中心，具备安全上下界、乐观锁修订与变更审计。
7. **事务与防重**：本地业务写入、操作审计和 outbox 待发事件放在同一个数据库事务提交；可重试写接口必须幂等，事件消费按 event ID 去重并核对修订号（revision）；调用外部写接口超时后先查询结果，禁止盲目自动重发。
8. **接口契约与正式构建**：改接口先改提供方 OpenAPI，再生成 `oapi-codegen` 服务端代码并同步更新 `@stuhelper/sdk` 单一契约出口，禁止手改生成文件，废止在 Web 和 Admin 分别复制两份 `contracts/` 目录的做法；正式 Go 构建与检查必须带上 `GOWORK=off`。
9. **工作树与分支**：根仓和 `workspace/<仓库名>` 主目录常驻干净的 `develop` 分支；开发任务统一在 `workspace/worktrees/<任务>/<仓库名>` 新建短期分支，保留其他在途任务的改动；PR squash 合入 `develop` 后，立即运行 `git worktree remove` 并删掉已合并的本地分支。
10. **临时文件放仓库外**：本地检查工具放在 `.tools/`，测试报告放在 `test-results/` 与 `playwright-report/`；一次性脚本、调试日志、截图、虚拟环境和回执统一放在工作区上层的 `../.stuhelper_local/<任务>/`（权限 `0700`），用完清理大文件，不在任何仓库内乱放临时文件。
11. **多语言与品牌源文件**：界面默认中文，新增文案补齐八种语言并支持阿拉伯语从右向左（RTL）排版，Web/Admin（`.vue`/`.ts`）与微信小程序（`.wxml`/`.ts`）一律禁止硬编码裸中文；主站图标只改 `assets/logo/hxb.svg` 和 `assets/logo/wordmark.svg`，再用 `assets/generate_icons.py` 生成和校验。
12. **发布与真实验证授权**：Casdoor 直接使用官方镜像；打版本 tag、推正式镜像、调整云服务付费额度、改动生产环境或用真实账号测试，每次都须先拿到项目负责人对具体范围的授权。

## 常用命令与检查

```bash
make setup && make hooks && make check                         # 安装依赖、挂载 git hook 并运行根仓检查
mani sync && mani run fetch --all && mani run ff --all         # 补齐子仓并将干净的主目录快进到最新 develop
mani run prune --all                                           # 清理各仓失效的 worktree 记录
mani run check --tags code                                     # 运行所有已检出代码仓各自的检查
node scripts/workspace.mjs contracts                           # 检查跨仓 OpenAPI 快照、来源提交与兼容性
pnpm run test:e2e                                              # 运行公开应用八语言浏览器联调
```

- **改代码与修 Bug**：先写能复现问题或覆盖边界的测试，再改实现；关键业务场景在 `architecture/modules.yaml`、`module.yaml` 或 `module.json` 的 `scenario_tests` 登记真实测试函数名。
- **暂存与汇报**：按具体文件路径执行 `git add <文件>`，不用 `git add .`；汇报结果时把本地单测、隔离数据库/浏览器测试、远端 CI、真实账号验证和线上部署分开写清楚。

## 按需查阅

只读与当前任务相关的文件；跨仓改接口、写数据库迁移、新增动态策略、编写客户端状态交互或准备发版时，优先读取 `.agents/skills/` 下对应的 `SKILL.md`：

| 任务内容 | 查阅位置 |
| --- | --- |
| 模块划分、依赖与标准技术栈决策 | [architecture/modules.yaml](architecture/modules.yaml)、[模块仓库划分](docs/design/module-repositories.md)、[平台架构](docs/design/platform-architecture.md)、[ADR-0006](docs/adr/0006-standard-stack-and-admin-architecture.md) |
| 跨仓改接口与 `@stuhelper/sdk` 同步 | [.agents/skills/contract-sync](.agents/skills/contract-sync/SKILL.md) |
| PostgreSQL 18 迁移、sqlc 与标准 Outbox | [.agents/skills/module-persistence](.agents/skills/module-persistence/SKILL.md) |
| 新增或修改动态业务策略与配置中心参数 | [.agents/skills/dynamic-policy](.agents/skills/dynamic-policy/SKILL.md) |
| 客户端状态、URL 深链与风控挂起重放 | [.agents/skills/client-state-ux](.agents/skills/client-state-ux/SKILL.md) |
| 联合版本发布与锁文件校验 | [.agents/skills/joint-release](.agents/skills/joint-release/SKILL.md) |
| 模块事件、幂等与启停 | [模块通信协议](docs/spec/module-protocol.md)、[模块生命周期](docs/spec/module-lifecycle.md) |
| 评课、学生认证、风控与管理后台 | [课程评价规格](docs/spec/academic-content.md)、[学生认证接口](docs/spec/student-verification.md)、[访问风控规格](docs/spec/access-guard.md)、[管理角色与配置](docs/spec/admin-operations.md) |
| 登录会话、多端策略与信息查询 | [SSO 兼容规格](docs/spec/sso-compatibility.md)、[原生多端设计](docs/design/native-clients.md)、[全站信息查询](docs/spec/information-query.md) |
| 多语言、业务术语与品牌图标 | [国际化规格](docs/spec/internationalization.md)、[术语表](docs/spec/terminology.md)、[品牌设计规范](docs/design/brand-logo-system.md) |
| 工作树、本地检查、CI 与依赖维护 | [开发工作区](docs/guide/development-workspace.md)、[检查指南](docs/guide/repository-checks.md)、[CI 规格](docs/spec/ci-runners.md)、[依赖维护](docs/guide/dependency-maintenance.md) |
| 编写和修改文档 | [文档维护约定](docs/authoring.md)（`docs/` 单段不超过 350 个可见字符，同步更新 `updated` 日期与导航） |

## 沟通与写作

- 先说结论或结果，再给关键证据、风险和下一步安排；证据不足时直接说明缺什么，省掉客套、夸奖和过程流水账。
- 用自然、直白的现代汉语和准确的技术名词，直接写出具体对象、操作、条件和结果，少用代词，不用“赋能”“闭环”“抓手”“归口”这类空话。
- 清晰陈述当前规则，仅在防止架构误用或边界混淆时做明确技术对比；句子之间用连接词或拆成短句，少用分号堆叠。
- 还没拍板的产品选择标 `InReview`，已授权的事项在同任务范围内直接推进；Goal Mode 下减少打扰，自主完成排查和验证。
