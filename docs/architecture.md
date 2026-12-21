# StuHelper 架构与技术选型

本文说明公开核心仓的整体架构、技术选型和长期设计约定。具体的 HTTP 接口参数与数据库表结构直接以代码、`sqlc` 查询和自动生成的 OpenAPI 文件为准，文档中不再重复维护。

## 1. Open-Core 边界与扩展方式

- **单向依赖**：采用双仓 Open-Core 结构，只有外部扩展仓依赖本公开仓。本仓可独立完成启动、代码生成、构建、测试与发布，不包含任何私有扩展代码、特定高校数据或生产部署配置。
- **公开核心范围**：包含 `platform` 基础底座，以及 `catalog`、`reviews`、`resources`、`community`、`profiles`、`moderation`、`favorites`、`notifications`、`search`、`open-platform`、`storage`、`media` 等通用校园业务模块和全部存储驱动适配器（`local`、`s3`、`cos`、`bhpan` 等）。站内校园群组（`groups`）按需后置，QQ群管理（`qq_groups`、Koishi、NapCat）仅在私有扩展实现，复用 `platform.role_bindings.group_id`。
- **编译期扩展接入（按需引入 SPI）**：风控策略、实名学籍核验、计费账务、校务同步及生产运维能力由扩展侧按需实现。后端通过 `backend/pkg/app` 的 `Extension` 接口组装路由、数据库迁移、最小权限授权、业务策略与后台任务（会话认证与协议同意由核心执行，风控 `GuardHook` 按注册顺序链式执行）；Web、Admin、小程序及后续原生客户端共用同一套 OpenAPI 契约，通过 `@stuhelper/client-core` 的 `ClientExtension` 在构建期注册扩展路由、菜单与语言包（`createShell` 支持扩展路由按同 `path` 覆盖核心默认路由；公开核心默认保留 StuHelper 品牌与 API/Store 门户展示，私有仓同时维护 `prod-builds/admin` 与 `prod-builds/web` 发行装配）。严格遵循 **Just-in-Time SPI** 原则，不提前多个里程碑预埋没有真实调用方的空接口。
- **核心模块与公开接口**：`backend/pkg/app` 通过类型别名和薄封装公开稳定接口。HTTP 注册、策略读取、事务授权、幂等、审计、审核调度和 River 任务注册集中在 `backend/internal/appcore`。账号、目录、搜索、学期和评课路由在 `backend/internal/domains` 中按域注册。每次构建 API 时，组合根创建一组内建扩展。路由、审核、作业和清理共用同一组实例，通知统一通过当前 API 在业务事务内入队。目录和评课共用 `internal/academic` 中的学期与评分定义，目录通过组合根注入的函数读取评课阈值。媒体、社区和资料通过 `internal/attachment` 与 `internal/objectstore` 共用附件规则及存储能力。内部扩展依赖 `appcore`，不反向导入 `pkg/app`。契约导出和权限初始化均可在没有数据库连接或 River 客户端的情况下注册路由。
- **M4 扩展接口复核**：前端保留 `packages/client-core/src/extensions.ts` / `packages/vue-core/src/ContentGuardSlot.vue` 中的 `contentOverlay` 与 `guardChallengeHandler`。M3 期间不再新增任何无真实调用方的空钩子；M4 验收时逐项确认调用方，删除未使用的接口。

## 2. 技术栈选型

- **Go 后端**：HTTP 层采用 `Huma v2 + Chi`，由 Go 结构体统一声明参数校验、OpenAPI 3.1 文档与 RFC 9457 错误响应（`CacheNoStore` 及写接口直通底层流式 `ResponseWriter`，支持大文件与流式传输）；数据访问采用 `pgx/v5 + sqlc + Goose`；依赖注入与生命周期由 `Fx` 管理；异步事务任务统一交给 `River`，不再另建自定义 Outbox 表或轮询重试机制。
- **登录认证与外部身份**：
  - 公开核心以 `golang.org/x/oauth2` 与 `github.com/coreos/go-oidc/v3` 实现 BFF OIDC 授权码登录。登录态校验使用短时签名 Cookie、`state`、`nonce` 和 PKCE `S256`。服务端通过 Discovery 和 JWKS 验证 ID Token，浏览器只接收本地会话与 CSRF Cookie。
  - 扩展侧如需调用特定身份服务商的管理 API，直接引入对应官方 SDK，不手写 HTTP 请求拼接或自研上游缓存层。
- **搜索**：PostgreSQL 18 的 `extensions` Schema 单独安装 `pg_trgm`，运行角色只可使用该 Schema 和执行扩展函数。业务对象白名单仍只覆盖五个业务 Schema。`core.search_tokens` 为文档索引保留词内单字和相邻双字。查询时，单字词由 `core.search_query_tokens` 保留，多字词只生成相邻双字。经 GIN 索引筛选后，用 `strpos` 核对。三字符以上可做相似度检索。应用连接将 `pg_trgm.word_similarity_threshold` 设为 `0.45`，资料搜索和浏览用 `<%` 匹配短码、标题、正文和标签的组合索引。学校、课程和教师仍要求词相似度大于 `0.8`。资料按短码、标题、前缀、正文匹配和 `ts_rank_cd` 排序。生成列和索引用不可变的 `core.join_text(text[])` 按原序连接文本，避免 `array_to_string` 的稳定性限制。
- **前端与跨端样式**：
  - 从后端导出的 OpenAPI 生成唯一 TypeScript 客户端，业务页面统一通过 `@stuhelper/client-core` 与 `@stuhelper/vue-core`（封装 `@tanstack/vue-query`）发请求，并由 ESLint 拦截业务组件直接调用裸 `fetch`、`axios` 或未封装的查询 Hook。`useScopedMutation` 按 Stripe / IETF `Idempotency-Key` 语义在网络异常或 `>=500` 响应且入参快照未变、会话未切换时自动复用同一幂等键，在成功、`4xx`、`reset()` 或入参变化后自动轮换新键。
  - `packages/design-tokens`（遵循 W3C DTCG 规范）是全端唯一设计令牌真源，统一编译产出 Web CSS 变量（`tokens.gen.css`）、桌面 Admin CSS 变量（`admin.gen.css`）、小程序 WXSS 变量（`miniprogram.gen.wxss`）与强类型 TS/原生常量（`tokens.gen.ts`）。
  - Web 端采用 Liquid Glass 视觉风格，搭配 `reka-ui` 与 `lucide-vue-next`，支持 8 种语言与阿拉伯语 RTL 布局；公开核心默认门户（`/`、`/newapi`、`/store` 及品牌联系入口）保留官方品牌及 API/Store 推广展示，同时下游发行层可通过 `ClientExtension.routes` 按同 `path` 覆盖。
  - 桌面端 Admin 采用轻量单包 `Vue 3 + Ant Design Vue + Tailwind CSS v4` 管理壳（菜单与权限由声明式 `RouteMeta` 推导，含多标签页栏、命令面板与浅/深色切换）：Tailwind CSS v4 仅承担布局与间距工具类，皮肤与色板统一引自 `@stuhelper/design-tokens/admin.css` 与 `tokens.gen.ts`（经 `ConfigProvider` 注入 Ant Design Vue），下游私有扩展仓通过 `@stuhelper/admin/tokens.css` 以 `reference` 方式复用。
  - **移动端与小程序管理端分工**：采用「桌面完整 Admin Web + 用户端/小程序内联快捷管理操作 + M5 竖屏轻审核收件箱分包」——共用 `/api/v1/auth/session` 的 `permissions` 与四维 `grants`，小程序竖屏分包直接使用 `miniprogram.gen.wxss`（不依赖 Ant Design Vue）；硬红线：用户端为管理员额外展示的未发布内容或隐私信息必须走 `Cache-Control: no-store` 的独立 `/api/v1/admin/...` 接口，绝不混入普通读接口的 `CachePrivateETag` 缓存。
  - 前端 UI 统一延续 `stuhelper-v0` 既有视觉与交互：直接原文件移植 `.vue` 视图与基础样式，仅重写薄 `api.ts` 接入唯一 OpenAPI 客户端与 `@stuhelper/vue-core`，不再从零重画界面。

## 3. 数据库隔离、主键与对外标识

- **Schema 隔离与最小权限**：PostgreSQL 18 按 `core`、`identity`、`billing`、`guard`、`platform` 五个 Schema 划分信任域。包括 `core` 在内的表逐项授权，未分类表默认无权限。运行角色须在五个 Schema 上具有 `USAGE`，不得具有 `CREATE` 或拥有 Schema。角色授权统一通过原生 `ALTER DEFAULT PRIVILEGES` 与 `print-grants` 生成（重复 `GrantSpec` 直接报错），并通过 `Builder.VerifyCatalogGrants` 对迁移后的系统目录执行 **100% 纯只读**核对（覆盖表、列级 `SELECT/INSERT/UPDATE/REFERENCES`、序列与函数实际权限）；带 `UPDATE/DELETE/TRUNCATE` 试探的不可变审计负例探针物理隔离在测试包 `backend/pkg/testpg` 的回滚事务中。`print-grants` 自带 `BEGIN` 和 `COMMIT`，通过迁移所有者连接直接执行。使用 `psql -v ON_ERROR_STOP=1` 时省去 `-1`，避免嵌套事务。
- **内部主键**：业务表的 UUID 主键统一采用 PostgreSQL 18 原生 `uuidv7()`（按时间有序、B-Tree 索引友好，同时避免雪花 ID 的机器号分配、时钟回拨与前端大整数精度问题）。
- **对外标识与内部外键分离**：
  - **用户**：对外界面与个人主页仅展示 `@username`（如 `/@example`），内部外键统一关联不可变的 `identity.users.id`；外部登录身份通过 `identity.user_identities(issuer, subject) -> user_id` 绑定（遵循 OIDC `(issuer, sub)` 规范，支持本地账号、多种第三方登录与账号合并）。账号注销冷静期到期后由 River 周期任务 `finalize_account_closures` 执行**墓碑匿名化（Tombstone Anonymization）**：在同一事务内删除 `identity.user_identities`、`platform.role_bindings` 和 `core.review_drafts`、吊销全部 `identity.sessions`、清空昵称/头像/简介/密码哈希/偏好学校、将 `username` 改写为 `'deleted_' || replace(id::text, '-', '')` 生成的 40 字符用户名，并设置 `status='disabled'`，保留内部 `uuidv7` 主键以维系历史内容与审计外键完整性，并写入不含 PII 的 `account.closure.finalized` 审计记录，原用户名与外部 OIDC 身份随即释放可重新注册。
  - **注销与草稿清理**：用户改名和 OIDC 注册均不得使用 `deleted_` 前缀，不区分大小写。UUIDv7 前 12 位十六进制数仅表示毫秒时间，同毫秒账号必须保留完整 UUID。到期时即使 River 尚未执行，已署名评价也返回 `author: null`。注销作业逐人提交，单行失败记录结构化错误并继续处理下一人。每小时执行 `expire_review_drafts`，每批最多清理 200 条过期草稿。创建草稿与发布分别使用独立幂等键，网络故障或服务端错误后同一请求复用原键。
  - **学校与校区**：使用简短可读的 `slug`（如 `/example-u/north`）。
  - **公开可分享内容**（课程、帖子、评课）：使用等长 **10 位非零开头随机纯数字短码**（基于纯数字字符表配合唯一索引冲突重试生成），便于手动输入，也不暴露全站数据总量。
  - **业务单据**（订单、退款单、审核单）：使用 **两位大写业务前缀 + `YYMMDD` + 随机纯数字**（如 `OR261219847291`、`RV261219552817`）。
  - **会话与内部私密记录**：直接使用内部 UUID。
- **开发期迁移策略**：在正式迁入线上存量数据（M6）之前，开发阶段的表结构调整直接合并进干净的初始迁移文件，不层层堆叠历史兼容 `ALTER TABLE` 补丁；存量旧数据届时通过独立的一次性离线 ETL 工具导入并完成全量对账。

## 4. 权限模型、路由校验与隐私保护

- **关系表 RBAC（M1a）**：在 `platform` Schema 下通过 `platform.roles`、`platform.role_permissions`、`platform.role_bindings` 三张标准关系表配合 `sqlc` 实时查库鉴权，不引入独立权限守护进程，也不维护多节点内存权限缓存或多余的 `*_revisions` 历史表。授权变更与只追加的 `platform.audit_logs` 在同一事务内提交，撤权立即生效。
- **管理员资格与撤权**：只有 `status='active'` 且注销时间为空或晚于当前时间的账号可获新绑定。申请注销、最终注销及全局撤权先锁定系统 `super_admin` 角色行，再核对其他账号的全局绑定。四维均为 `*` 的活跃超级管理员至少保留一人。查询匿名作者、读取隐私信息、角色与绑定写入、审核决策、策略更新（`platform.policies.manage`）、目录和学期写入取得资源锁后，在原事务重新查询主体状态、角色绑定和权限，幂等回放也必须通过复核。
- **跨校区迁移**：评价跟随评价对象的校区。资料校区由必填的课程决定，课程变更校区或合并时，资料及对应的 `waiting` 审核任务在同一事务同步校区。教师变更校区不影响资料，教师合并只更新资料的教师关联、修订号和待审任务的目标修订号。已有审核结论的任务与历史审计沿用原范围。合并会提升迁移草稿的修订号。含两个校区的快照按 `(school, "*", "catalog", "*")` 写审计，包括从指定校区改为全校或反向变更。同校区操作保留具体校区。
- **会话隔离**：每个标签页在 `/api/v1/auth/session` 确认主体时绑定 CSRF Cookie 快照。写操作及挑战重试在发送前核对快照，缺失或变化就中止并重新查询会话。登录、退出与切号通过 `BroadcastChannel('stuhelper:auth')` 通知其他标签页，不传令牌。页面在 `focus` 和 `pageshow` 时也核对 Cookie。换号、会话失效或 403 复核失败时递增 `sessionEpoch`，清空 HTTP、查询、变更缓存和表单。403 复核确认主体未变时保留编辑和错误提示。
- **多层级作用域**：角色绑定维度为 `(school, campus, module, group_id)`（`*` 表示通配），支持全站、全校、单校区及单校区单模块版主等精细授权。非超级管理员向下委派权限时，严格校验目标权限点与作用域均为自身子集，且不允许委派 `platform.*` 权限。
- **启动期路由自检**：所有接口统一通过 `app.Register` 注册。启动时校验每条路由的 `Auth`、`Cache`、`Guard` 与 `Consent`。Admin 路由还必须声明 `Permission` 与 `Scope`，缺项即拒绝启动。核心和扩展路由共同决定权限种子、OpenAPI 元数据和动态多语言键。
- **多校上下文传参（RFC 9110 / AIP-122）**：所有接口统一经 URI 传递学校标识——归属学校的业务接口走 URL 路径（`/api/v1/schools/{school}/...`），后台策略、绑定、审计与审核查询统一走可选查询参数 `?school=`（配合 `campus`、`module`、`group_id`），策略写入按请求体中的学校鉴权；全仓禁用 `X-School-ID` 等隐式自定义业务上下文请求头，私有响应 `Vary` 收敛为 `Cookie, Accept-Language`。
- **审核台控制面与内容适配器分离**：平台审核调度层（`backend/internal/appcore/moderation.go`）只管理统一工单状态机、单号、审计、幂等与多模块权限收敛（统一权限 `moderation.decide` + 四维 `module` 作用域），不得直接查询或锁定任何具体业务内容表；各内容模块实现 `ModerationHandler`（`LockTargets`、`LoadPreview`、`ApplyDecision` 返回更新后的 `(targetRevision, targetState)`），评课专属直管接口保留 `/api/v1/admin/reviews*` 与 `reviews.moderate` 权限。
- **审核检索与加锁顺序**：`reviews_admin.go` 承担评课管理路由。通用 `moderation.go` 不依赖评课域，`moderation.sql` 不访问 `core.reviews`。内容方在入队时提供 `platform.moderation_tasks.search_text`，评课使用短码、标题和正文，编辑同步刷新待审任务。批量审核按本批次中各适配器最小的 `ContentKind` 排序，每个适配器接收一次去重、升序排列的目标 ID。社区先按 ID 升序锁定所有目标帖子和评论所属帖子，再按 ID 升序锁定评论。
- 批量审核、最终注销和目录变更遵循同一套**跨模块写入锁序**，依次处理社区、资料、评课、收藏、媒体、通知中涉及的模块。注销和目录变更共用内置扩展的注册顺序。各模块先锁内容，再更新本模块的审核任务。资料和收藏项按 ID 升序锁定。评课先锁根评价，再锁回复，各自按 ID 升序。教师合并一次锁定直接评价该教师的记录和通过 `review_teachers` 关联的课程评价。评课关联和待审任务先于追评、草稿处理。目录合并持有学校行的 `FOR NO KEY UPDATE` 锁，与目录写入及 `FOR SHARE` 互斥，同时允许审核决策插入时的学校外键检查。
- **匿名与隐私字段隔离**：普通读接口的响应 DTO 结构体不包含匿名内容的真实作者或个人敏感信息（PII）。反查匿名作者或读取敏感隐私必须走单独的强审计接口，并按权限分级要求填写操作原因：**超级管理员 `reason` 选填，分派出去的普通管理员 `reason` 必填**，两类操作均在同一事务内写入只追加审计日志。

### 写入与账号生命周期

- 用户写入在事务内先锁账号，再锁内容。`UserActiveOnly` 拒绝冷静期写入并返回 `403 forbidden`。`UserAllowClosing` 允许未到期账号取消注销、管理收件箱、撤回本人内容和删除自己的草稿或未完成上传。幂等回放同样复核，账号到期后两种策略都拒绝写入。
- 最终注销时，评课模块清理草稿、撤回未公开的评课和回复、终止待审追评与对应工单。资料模块同时关闭待审删除和申诉。每个账号单独提交，失败汇总交由 River 重试。会话过期或吊销满 7 天后清理，已完成暂存清理的上传记录保留 1 天。清理作业每小时运行，每批最多删除 1,000 条。
- 本地密码登录按直接连接的来源 IP 以及该 IP 与归一化用户名的组合分别使用进程内令牌桶，单个来源最多占两个并发名额，总共最多占用三个。超限返回 `429 rate_limited` 和 `Retry-After`。各进程计数独立。
- 审核举报和裁决的非空分类统一经 `moderation.CategoryCode` 校验，公开评课不携带裁决原因。收件箱未读摘要的 `latest_updated_at` 是未过期未读记录中最近一次更新时间，无未读记录时省略。

### 安全威胁模型（核心防御标尺）

1. **校园公用电脑与浏览器状态残留**：假设前一名用户在图书馆或机房公用电脑上断网提交登录/退出、触发 `401/403` 或直接离开后，另一名用户接着操作——所有 Mutation 全局禁用离线暂停与自动重试（`networkMode: 'always', retry: false`），密码绝不进入 TanStack `variables`/`MutationCache`；终止性 `401/403` 在收到响应头后立即清空 L1 查询与活跃观察者数据（可恢复风控挑战由独立挑战协议处理，等待期间的保护与会话切换在接入真实风控时闭环）；主动退出立即同步清理本地会话与缓存，服务端退出失败时明确提示并支持重试。
2. **跨站请求与敏感缓存**：所有写请求强制校验来源（`Origin`），依赖已登录会话的写请求同时校验 CSRF 令牌；敏感响应强制 `Cache-Control: no-store`，私有 `ETag` 绑定主体、学校、语言与响应体。
3. **数据库运行角色越权与审计篡改**：受限运行角色仅拥有被显式分类的信任域对象权限，无超级权限、无 Schema、表、列、序列和函数级 `PUBLIC` 残留、无审计表表级或列级改写/删除/截断权限。
4. **开发与测试能力外泄**：演示种子仅限本地源隔离库迁移时显式开启，服务运行期拒绝开启 `DevSeed`。本地密码登录由独立的 `STUHELPER_LOCAL_AUTH` 开关控制，默认关闭。
5. **契约漂移与扩展冲突**：单实例扩展 Hook 重复注册在启动期直接报错，私有扩展契约合并阶段校验核心路径、参数、组件与安全方案不被静默覆盖。

### M3a 资料与媒体

- **文件存储**：`STUHELPER_STORAGE_DRIVER` 默认使用 `local`。`STUHELPER_STORAGE_ROOT` 指定本地对象与暂存目录，默认 `data/storage`。迁移和服务进程共享可写目录。云端驱动仍在本地暂存分块，完成后由服务器上传。
- **驱动配置**：以下变量均使用 `STUHELPER_STORAGE_` 前缀。S3 读取 `BUCKET`、`REGION`、`ACCESS_KEY`、`SECRET_KEY`，可选 `ENDPOINT` 和 `PATH_STYLE=true`。COS 读取桶的 HTTPS `ENDPOINT`、`ACCESS_KEY` 和 `SECRET_KEY`，校验 CRC64。BHpan 使用运营方专用资料库的 `ENDPOINT`、`ROOT_ID`、`TOKEN`，另可用 `DATA_ORIGINS` 指定空格分隔的 HTTPS 数据源。管理端仅显示驱动名称、健康状态、就绪对象数和字节总数。
- **流式上传**：每个用户最多同时打开 20 个上传。客户端按 4 MiB 顺序提交，服务端逐块设置读写期限，在完整接收后核对 SHA-256、文件类型和学校策略。分块读取发生临时错误时，服务端将暂存文件截回已确认的偏移量，客户端可从该位置续传。只有本人已有的可用附件可以免传。跨账号复用必须先收到完整字节，再锁定就绪对象并创建独立附件。
- **版本与权限**：草稿和待审版本共用唯一约束。未提交的版本仅作者可见，管理端历史和文件预览均排除草稿。提交修改不影响已发布版本，审核通过才切换版本指针。管理资料分类、目录和读取目录所需的在用课程选项只需 `resources.manage`，内容直管使用 `resources.moderate`，通用队列按 `moderation.decide` 和学校、校区、模块过滤。队列从 `summary.kinds` 获取操作、快捷键和变更展示方式。账号到期立即隐藏署名，注销事务清理未发布内容并释放引用。
- **下载与回收**：预览仅开放 PDF、PNG、JPEG、WebP、GIF、纯文本和 Markdown。每门课程最多 500 个资料目录。创建 ZIP 清单必须带 `Idempotency-Key`，清单绑定账号与学校，清单和回放均在 10 分钟后过期。每个账号最多 20 个有效清单，每个清单最多 50 个文件、合计 2 GiB。下载前每个文件只调用一次 `Stat`，逐项写入时复核数据库中的发布状态与对象键，打开失败立即中止流。River 每小时清理过期上传和清单，并按每批最多 200 条释放创建已超过 24 小时且未关联资料的暂存附件，同事务扣减对象引用计数。零引用对象先在短事务中标记为 `deleting`，再在事务外删除，成功后标记为 `deleted`。物理键包含 UUIDv7，同一内容重新上传时不会与旧对象共用键。本地驱动每小时清理对象目录中超过 2 小时的孤立临时文件。

## 5. 业务策略中心与多语言维护

- **业务策略范围**：管理端策略中心长期控制在 30–40 项需要日常运营调整的业务规则，通过强类型 `app.Spec[T]` 声明，并在事务开始前读取快照传入数据层。LRU 容量、缓存 TTL、连接池大小与超时时间等技术运行参数一律采用代码默认值或环境变量，不进入管理界面或翻译词典。
- **分层多语言**：Admin 仅维护 `zh-CN` 与 `en-US`；Web、小程序及后续原生端维护 8 种语言并支持阿拉伯语 RTL 布局。开发时只需编辑分域 `zh-CN` 源词典，运行 `pnpm run i18n:diff` 导出差异词条后再同步翻译其他语言。CI 与 E2E 自动检查静态词条、后端导出动态键（策略/能力/错误码）、占位符一致性、源码裸中文以及小屏 RTL 横向溢出；正式法律正文须经人工审定。

## 6. 日志、监控与统计接入点

公开核心默认不启用外部追踪或统计依赖，仅保留标准接入接口：

- **结构化日志与业务审计**：公开与扩展运行时二进制在 `Builder.CLI` 启动时调用 `app.ConfigureLogging(os.Stderr)`，使用 Go 标准库 `log/slog` 输出结构化 JSON 日志到 `stderr`（保持 `stdout` 供 `export-openapi`、`export-i18n-keys`、`print-grants` 纯净输出，严禁记录凭据、令牌或原始隐私字段）；客户端主动取消请求（`ctx.Err()` 与错误均为 `context.Canceled`）返回 `499` 且不记为 `500` 错误日志。每个请求的 `X-Request-Id` 可关联服务端错误日志。排错字段包括操作、状态、异常类型和数据库或存储的安全诊断信息。业务审计记录保存在同事务的 `platform.audit_logs` 中，不引入 ClickHouse 等重型日志库。
- **指标与报错上报预留**：暴露标准 OpenTelemetry / Prometheus `/metrics` 端点；前后端预留可选 `SENTRY_DSN` 环境变量以接入标准 Sentry SDK，前端预留可选 `UMAMI` 配置（未配置时均默认关闭）。
- **后台看板边界**：核心业务指标由 Admin 直查 PostgreSQL 18 展示；基础设施监控、错误堆栈与访问统计在运维层通过独立工具接入，Admin 仅做概览聚合与外链跳转，不在后台内重复开发监控图表或报错排查工具。

## 7. 里程碑规划（M0–M6）

| 里程碑 | 核心范围 | 验收标准 |
| --- | --- | --- |
| **M0**（已完成） | 双仓单向扩展骨架、Huma + 5 Schema + River、统一 TS 客户端、分层多语言与并行 CI | 真实 PG18 + Go + Web/Admin 构建校验与全栈 E2E 跑通 |
| **M1a**（已完成） | `packages/design-tokens`、Web Liquid Glass、Admin 多标签/暗色壳、标准 OIDC（及独立本地密码登录开关）、多层级 RBAC、用户协议与个人资料 | 真实登录、协议签署、细粒度授权、资料修改与会话缓存清理全栈 E2E |
| **M1b**（已完成） | `catalog` 多校多校区目录、PG18 原生全文/模糊检索、10 位纯数字短码 | 目录浏览筛选、搜索及主体绑定 `ETag` / `304` 协商缓存全栈 E2E |
| **M2**（已完成） | `reviews` 评课、插件注册式 `moderation` 审核台（支持快捷键操作） | 发评课、草稿、投票、回复与审核联动、撤权即时生效全栈 E2E |
| **M3a**（本分支） | 存储驱动、媒体上传、课程资料、通用审核台和 PG18 检索 | 分类目录、分块上传、版本审核、搜索、预览、Range、ZIP 和撤销访问的全栈测试 |
| **M3b–M3d** | 社区、收藏、通知及开放平台，站内校园群组按需后置 | 社区互动与 River 异步通知全栈测试 |
| **M4**（扩展侧） | 风控防刷、水印、实名核验、强关系账务、社交绑定、存储贡献、隐私排查、校务同步与生产监控部署（验收时复核扩展接口） | 生产装配全栈冒烟测试及监控告警、统计面板联调 |
| **M5** | 小程序公开核心（8 语种 + RTL）、扩展分包、竖屏轻审核收件箱分包（复用 `miniprogram.gen.wxss`）与原生客户端接入基线（消费 `tokens.gen.ts`） | 开发者工具与真机连接真实后端完成全流程验证 |
| **M6** | 一次性离线迁移工具与全量数据对账 | 基于脱敏副本反复演练核对无误后，在预定维护窗口完成正式切流 |
