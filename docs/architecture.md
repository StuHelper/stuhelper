# StuHelper 架构总纲与选型约定

本文是公开核心仓库的架构单一事实来源，记录跨里程碑的已拍板结论。具体 HTTP 契约与表结构以代码、`sqlc` 查询及 OpenAPI 自动生成产物为准，不在此重复手抄。

## 1. Open-Core 边界与全端统一扩展形态

- **单向依赖**：仅允许扩展仓库依赖本公开仓，本公开仓独立完成启动、代码生成、构建、测试与发布；仓内不引用任何扩展仓名称、接口、页面、高校专属种子或生产部署信息。
- **公开核心范围**：`platform` 运行底座、`catalog`、`reviews`、`resources`、`community`、`profiles`、`moderation`、`favorites`、`notifications`、`search`、`groups`、`open-platform`、`storage` 与 `media`，以及全部存储驱动适配器（`local`、`s3`、`cos`、`bhpan` 等）。
- **扩展侧范围**：防滥用/风控、防复制水印、高校实名学籍核验与采集、计费账务、QQ 绑定、存储众包贡献、跨模块隐私信息查询、校级私有同步与种子、正式法律文本实体以及生产运维部署。
- **全端统一插槽**：Web、Admin、小程序及未来各端原生 App 均采用「公开核心包 + 构建期扩展插槽」模型，共享同一套 OpenAPI 契约与扩展注册接口。

## 2. 成熟主流技术栈（少造轮子）

- **Go 后端**：统一使用 `Huma v2 + Chi`（结构体即参数校验、即唯一 OpenAPI 3.1 与 RFC 9457 错误）、`pgx/v5 + sqlc + Goose`、`Fx` 管理依赖与生命周期、`River` 作为唯一事务任务队列（禁止自建第二套 Outbox 或重试表）。
- **认证与外部身份对接**：
  - 公开核心登录采用标准 BFF OIDC 流程，使用 Go 官方 `golang.org/x/oauth2` 与 `github.com/coreos/go-oidc/v3`（自动 Discovery、JWKS 自动轮换、PKCE `S256`、`HttpOnly; SameSite=Lax` Cookie），无缝兼容 Casdoor、Keycloak、Authentik 等标准 OIDC 提供方；同时保留仅在隔离开发与测试库显式启用的本地账号登录。
  - 若扩展侧需要调用特定身份提供商的管理 API，应直接使用其官方 SDK（如 Casdoor 官方 `casdoor-go-sdk` 的 `NewClientWithConf`），禁止手写 HTTP 拼接请求或自研缓存层。
- **搜索**：直接使用 PostgreSQL 18 原生索引与全文/模糊检索，不引入 Meilisearch、OpenSearch 等独立搜索服务集群。
- **前端与跨端视觉**：
  - 从后端 OpenAPI 生成唯一 TypeScript 客户端，统一经 `@stuhelper/client-core`、`@stuhelper/vue-core` 与 `@tanstack/vue-query` 访问。通过 ESLint 禁止业务组件旁路 `fetch`/`axios` 或自建重复异步 Hook。
  - 新增共享 `packages/design-tokens`（遵循 W3C Design Tokens 规范），作为颜色、圆角、字号、间距、阴影与浅深色的单一真源，分别输出 Web CSS 变量、小程序 WXSS 变量与未来原生端主题常量。
  - Web 采用 Liquid Glass 视觉体系 + `reka-ui` + `lucide-vue-next`（保留 8 语种与阿拉伯语 RTL）。
  - Admin 采用轻量单包 `Vue 3 + Ant Design Vue + 精简 AdminShell`（带多标签页栏、浅/深色切换、声明式 `RouteMeta` 菜单与权限），不引入重型多包 Monorepo 后台模板。

## 3. 数据库信任域、主键与对外标识规范

- **信任域与最小权限**：PostgreSQL 18 按 `core`、`identity`、`billing`、`guard`、`platform` 五个 Schema 隔离；权限通过原生 `ALTER DEFAULT PRIVILEGES` 与 `print-grants` 唯一生成，并对照真实迁移后的数据库目录验证表、序列和函数。
- **内部主键**：全库统一使用 PostgreSQL 18 原生 `uuidv7()`（时间有序、B-Tree 索引友好，避免雪花 ID 的机器号分配、时钟回拨与前端大整数精度问题）。
- **对外标识与内部外键分离**：
  - **用户**：对外界面与主页仅展示 `@username`（如 `/@xuaryan`），内部外键统一绑定不可变的 `identity.users.id (uuidv7)`；外部登录身份通过 `identity.user_identities(issuer, subject) -> user_id` 绑定（符合 OIDC `(issuer, sub)` 规范，支持本地账号、多种第三方登录与账号合并）。
  - **学校与校区**：使用短可读 `slug`（如 `/example-u/north`）。
  - **公开可分享内容**（课程、帖子、评课）：使用等长 **10 位非零开头随机纯数字短码**（基于 NanoID 纯数字字符表 + 唯一索引碰撞重试），便于输入且不暴露全站总量。
  - **业务单据**（订单、退款单、审核单）：使用 **两位大写业务前缀 + `YYMMDD` + 随机纯数字**（如 `OR261219847291`、`RV261219552817`）。
  - **会话与内部私密记录**：直接使用 `uuidv7`。
- **绿地迁移纪律**：在首次正式存量割接（M6）前，处于绿地开发期的表结构调整直接整理为干净的终态初始迁移，不堆叠 `ALTER TABLE` 历史兼容补丁；存量旧数据通过独立的一次性离线 ETL 脚本完成搬家与全量对账。

## 4. 多层级细粒度 RBAC、路由门禁与隐私隔离

- **标准关系表模型**：在 `platform` Schema 使用三张标准关系表——`platform.roles`、`platform.role_permissions`、`platform.role_bindings`——配合 `sqlc` 实时鉴权（零外部权限守护进程、零多节点内存同步风险、零多余 `*_revisions` 历史表）。授权变更与只追加 `platform.audit_logs` 同事务提交，撤权即时生效。
- **多层级作用域**：绑定维度为 `(school, campus, module, group_id)`（`*` 表示通配），支持全站、全校、单校区及单校区单模块版主等精细授权。非超管委派权限时，严格校验目标权限点与作用域均为自身子集，且禁止委派 `platform.*` 权限。
- **启动期路由门禁**：所有接口经 `Register` 注册，强制声明 `Auth`、`Permission`（管理与特权路由必填，启动期自动导出并纳入 OpenAPI 与动态 i18n 键清单）、`Scope`、`Cache`、`Guard` 与 `Consent`，缺失任意项即拒绝启动。
- **多校上下文单源真相**：归属学校的业务接口统一通过 URL 路径传递学校标识（`/api/v1/schools/{school}/...`）；管理台切校与列表筛选统一以 URL `?school=` 为唯一事实来源。
- **匿名与个人隐私物理隔离**：常规读接口 DTO 结构体物理上不包含真实作者或 PII 字段。反查匿名作者或读取敏感隐私必须走独立强审计接口，采用分级理由策略：**超级管理员 `reason` 选填，分派出去的低权限管理员 `reason` 必填**，两种操作均同事务写入只追加审计日志。

## 5. 业务策略中心与分层多语言闭环

- **策略预算控制**：管理端策略中心长期严格控制在约 30–40 项运营热调业务规则，使用强类型 `policy.Spec[T]` 声明并在事务前读取快照传入数据层；LRU 容量、缓存 TTL、连接池与超时一律采用代码默认值或环境变量，不进入管理界面或翻译包。
- **分层多语言**：Admin 仅维护 `zh-CN` 与 `en-US`；Web、小程序及未来原生端维护 8 语种与阿拉伯语 RTL。开发者仅编辑分域 `zh-CN` 源词典，通过 `pnpm run i18n:diff` 输出差量并经 AI 翻译校对流程同步其他语言。CI 强制校验静态键、后端导出动态键（策略/权限/错误码）、占位符、零裸中文与 RTL 无横向溢出；法律正文须人工批准。

## 6. 可观测性与数据分析标准预留口

公开核心保持轻量且默认无追踪，仅提供零耦合的标准接口：

- **结构化日志与审计**：后端使用 Go 标准库 `log/slog` 输出结构化 JSON（严禁记录凭据、令牌或 PII 原值）；业务审计留在同事务 `platform.audit_logs`，现阶段不引入 ClickHouse 等重型日志库。
- **指标与报错预留**：暴露标准 OpenTelemetry / Prometheus `/metrics` 端点；前后端预留可选 `SENTRY_DSN` 环境变量接入标准 Sentry SDK（未配置时不启用）；前端预留可选 `UMAMI` 配置（默认关闭）。
- **看板分层原则**：核心业务指标由 Admin 直查 PG18；监控告警、错误堆栈与产品分析在运维层通过独立工具接入，Admin 仅做轻量化概览聚合与外链跳转，不在后台内重造图表或报错排查引擎。

## 7. 垂直切片路线图（M0–M6）

| 里程碑 | 核心范围 | 验收目标 |
| --- | --- | --- |
| **M0**（已完成） | 双仓单向骨架、Huma + 5 Schema + River、唯一 TS 客户端、分级 i18n 与 CI | 真实 PG18 + Go + Web/Admin 冒烟与 E2E 全通 |
| **M1a** | `packages/design-tokens`、Web Liquid Glass、Admin 多标签/暗黑壳、标准 OIDC、多层级 RBAC、同意书与个人资料 | 真实登录/同意/细粒度授权/资料修改/L1 清理全栈 E2E |
| **M1b** | `catalog` 多校多校区目录、PG18 原生搜索、10 位纯数字短码 | 真实目录浏览筛选、搜索与主体绑定 `ETag`/304 全栈 E2E |
| **M2** | `reviews` 评课、反转注册式 `moderation` 审核台（键盘流） | 发评课/草稿/投票/回复与审核联动、撤权零残留全栈 E2E |
| **M3** | `storage`（含全部公开驱动适配器）、`media`、`resources`、`community`、`favorites`、`notifications`、`groups`、`open-platform` | 文件上传/预览、社区互动、River 通知全栈 E2E |
| **M4**（扩展侧） | 防滥用风控、水印、实名核验、强关系账务、QQ 绑定、存储贡献、信息查询、校级同步与部署告警体系 | 真实生产装配全栈冒烟与运维指标/分析联调 |
| **M5** | 小程序公开核心（8 语+RTL）、扩展分包与原生端接入基线 | 真机/开发者工具联调真实后端全通 |
| **M6** | 一次性离线割接 ETL 与全量对账 | 脱敏副本反复演练零误差后在获准维护窗口切流 |
