# StuHelper 架构与技术选型

本文说明公开核心仓的整体架构、技术选型和长期设计约定。具体的 HTTP 接口参数与数据库表结构直接以代码、`sqlc` 查询和自动生成的 OpenAPI 文件为准，文档中不再重复维护。

## 1. 公开核心与扩展边界

扩展在编译期单向依赖公开核心。核心可以独立启动、生成、构建、测试和发布，保留全部存储驱动。校级定制、专属数据和生产配置留在扩展侧。后端使用 `backend/pkg/app` 的 `Extension` 接口，前端通过 `ClientExtension` 注册路由和语言包。`createShell` 允许外部路由按相同路径覆盖默认页面。只为真实调用方增加扩展接口。

### 后端分层

- 领域实现统一放在 `backend/internal/domains/`。18 个领域为 `admin`、`auth`、`identity`、`catalog`、`moderation`、`reviews`、`storage`、`media`、`resources`、`community`、`groups`、`wiki`、`favorites`、`notifications`、`openplatform`、`legal`、`feedback` 和 `overview`。同级 `system` 服务提供能力列表和就绪检查。搜索由目录域的 `SearchExtension` 汇集各域结果。
- `pkg/app` 只负责组装和公开 SDK。`app.New` 传入的 `builtins` 工厂为每次构建创建 22 个内建扩展实例，其中 12 个实现 `CloseAccount`。同一次构建的路由、审核、任务和清理共用这些实例。目录通过注入函数取得评课阈值。媒体、资料、社区和 Wiki 等领域共用存储实例。
- `internal/appcore` 处理注册、会话、协议、授权、策略、审核调度、幂等、审计与 River 任务。`GuardHook` 按注册顺序执行。学期、评分、附件规则和对象接口等共享代码放在独立的内部包。
- `.golangci.yml` 的 6 条 depguard 规则约束依赖方向。数据层不能依赖上层，内部包不能反向导入 SDK，内核只可引用指定的平台域，SDK 不写业务查询，共享包不引用领域，业务域之间通过组合根注入依赖。精确例外以配置为准。
- `testpg.Run` 在每个 Go 测试进程内管理 PostgreSQL 18 实例。相同迁移与种子共用模板，支持并行克隆。每个用例独享数据库、运行角色和存储目录，验证真实迁移对象与受限权限。

生产业务查询全部经 `sqlc` 生成。`TestNoInlineProductionSQL` 按 Go 类型检查后端源码，禁止绕过生成层直接执行 SQL。仅为 `db.VerifyCatalog` 的目录核验和 `appcore.Listen` 的一次直接订阅调用保留例外。

### 新增领域扩展（Extension）开发流程

1. 在领域包定义能力和 `Register`，声明路由元数据、权限、作用域和强类型策略。确保离线导出不访问数据库或 River。
2. 编写迁移、sqlc 查询和最小授权。涉及账号、审核或目录迁移时，接入相应钩子，核对全局锁序和幂等回放时的授权。
3. 在组合根注入依赖并注册实例。写操作、审计、幂等结果和通知入队在同一事务提交。
4. 执行 `make generate`，用生成契约接入前端。补齐路由、词典和动态键，检查匿名信息、敏感缓存与撤权。
5. 用真实迁移表验证权限，补充领域测试和浏览器场景，按[研发流程](workflow.md)执行生成漂移检查、`make check` 和 `make test-e2e`。

## 2. 技术栈选型

- **Go 后端**：HTTP 层采用 `Huma v2 + Chi`，由 Go 结构体统一声明参数校验、OpenAPI 3.1 文档与 RFC 9457 错误响应（`CacheNoStore` 及写接口直通底层流式 `ResponseWriter`，支持大文件与流式传输）；数据访问采用 `pgx/v5 + sqlc + Goose`；依赖注入与生命周期由 `Fx` 管理；异步事务任务统一交给 `River`，不再另建自定义 Outbox 表或轮询重试机制。
- **登录认证与外部身份**：
  - 公开核心以 `golang.org/x/oauth2` 与 `github.com/coreos/go-oidc/v3` 实现 BFF OIDC 授权码登录。登录态校验使用短时签名 Cookie、`state`、`nonce` 和 PKCE `S256`。服务端通过 Discovery 和 JWKS 验证 ID Token，浏览器只接收本地会话与 CSRF Cookie。
  - 第一方移动会话使用独立的 Bearer 凭据。访问令牌有效期为 30 分钟，刷新令牌有效期为 30 天。轮换后旧令牌对立即失效，重放旧刷新令牌会吊销整个令牌族。设备列表以刷新截止时间显示移动会话有效期。浏览器 Cookie 会话仍为 12 小时。非公开接口拒绝同时携带两种凭据的请求。
  - `STUHELPER_MOBILE_REDIRECT_URIS` 是以逗号分隔的精确回调地址列表。系统浏览器发起 OIDC 登录后，服务端只把 60 秒内可用的一次性码和应用的 `state` 带回应用。兑换时校验客户端类型、原始回调地址和 PKCE S256。
  - 同时配置 `STUHELPER_WECHAT_APP_ID` 和 `STUHELPER_WECHAT_APP_SECRET` 启用 `auth.wechat_mp`，缺一时启动失败。只有回环测试环境可把 `STUHELPER_WECHAT_API_BASE` 指向回环模拟服务。已有账号在安全页生成的 60 秒绑定码仅供微信登录使用。绑定不允许覆盖其他账号的微信身份。
  - 扩展侧如需调用特定身份服务商的管理 API，直接引入对应官方 SDK，不手写 HTTP 请求拼接或自研上游缓存层。
- **搜索**：PostgreSQL 18 的 `extensions` Schema 单独安装 `pg_trgm`，运行角色只可使用该 Schema 和执行扩展函数。业务对象白名单仍只覆盖五个业务 Schema。`core.search_tokens` 为文档索引保留词内单字和相邻双字。查询时，单字词由 `core.search_query_tokens` 保留，多字词只生成相邻双字。经 GIN 索引筛选后，用 `strpos` 核对。三字符以上可做相似度检索。应用连接将 `pg_trgm.word_similarity_threshold` 设为 `0.45`，资料搜索和浏览用 `<%` 匹配短码、标题、正文和标签的组合索引。学校、课程和教师仍要求词相似度大于 `0.8`。资料按短码、标题、前缀、正文匹配和 `ts_rank_cd` 排序。生成列和索引用不可变的 `core.join_text(text[])` 按原序连接文本，避免 `array_to_string` 的稳定性限制。
### 前端、请求与多语言

- Huma 导出一份 OpenAPI 3.1。Web、Admin 和小程序共用唯一的 TS 客户端。Flutter 用 swagger_parser、Retrofit 和 json_serializable 生成唯一的 Dart 客户端。Dart 生成视图归并群组和资料的同形路径，二进制路径从同一契约提取，见[原生端说明](../apps/native/README.md)。
- Web 业务页面只通过 `@stuhelper/client-core` 和 `@stuhelper/vue-core` 使用生成的 OpenAPI 契约。ESLint 拦截裸 `fetch`、`axios` 和绕过封装的查询。菜单、标题和权限从 `RouteMeta` 推导。
- `HttpClient` 统一处理 JSON 和二进制请求。收到终止性 401 或 403 响应头就清空 L1，401 同时中止二进制操作。403 重新确认主体，只有同一主体仍获确认时才保留编辑。换号或会话失效会中止上传、下载和预览。组件清理时释放预览资源。
- `useScopedMutation` 以会话和规范化的 JSON 入参识别重试。对象键排序，拒绝循环引用、非有限数字和非普通对象。网络异常或 5xx 后，同一会话重试相同输入复用 `Idempotency-Key`。成功、4xx、重置或更换输入后换键。
- Web 使用 Vue 3、Reka UI 和 Lucide，支持 `zh-CN`、`en-US`、`fr-FR`、`ru-RU`、`ja-JP`、`ko-KR`、`es-ES`、`ar-EG`。中文随首屏加载，另外 7 种按语言懒加载，阿拉伯语启用 RTL。Admin 一次加载中英文，使用 Ant Design Vue，Tailwind CSS v4 只负责布局和间距。按路由、语言和依赖拆包，生产构建的 JS 分块目标为 < 500 kB。
- 主题统一来自 `@stuhelper/design-tokens`。Web 和管理端分别使用 `tokens.gen.css` 和 `admin.gen.css`，管理端还通过 `ConfigProvider` 注入令牌。微信小程序导入生成的 `miniprogram.gen.wxss`，在页面根节点将主题变量映射到 TDesign。Flutter 从相同的 tokens.json 生成明暗主题，八语种词典保留点号键和插值，官方本地化委托处理 RTL 与日期格式。
- 原生应用由 Riverpod 管理主体和凭据生命周期，GoRouter 按 AppRouteMeta 控制菜单及访问。系统浏览器使用 PKCE S256。刷新令牌存入平台安全存储，访问令牌驻内存。单一 Dio 处理 JSON 与文件流，使用按主体、学校、语言和 URI 隔离的 128 项 ETag 缓存。401 触发单次并发共享刷新，业务 403 清理视图并复核主体，注销或撤销会话会取消在途传输。审核数据、匿名反查与原始预览只驻内存。
- **移动端混合架构边界与演进约定**（详细实施状态与机器规格见[移动端规范索引](mobile/README.md)与 `spec/mobile/`）：
  - **现状基线（`current`）**：原生应用固定为 Flutter（`3.50.4`）+ Riverpod + GoRouter，微信小程序固定为原生 WXML/WXSS/TypeScript + `weapp-vite` + TDesign `1.18.1`，不引入第二套跨端 UI 框架；当前 36 个公开核心小程序页面全部运行在 WebView 模式，并执行 `< 1.2 MiB` 主包与 `≥ 100 KiB` 预留检查。
  - **渲染与运行时规划（`required`，Phase 1A–2）**：Flutter 渲染按平台区分策略（iOS 固定 Impeller/Metal，Android 沿用引擎默认 Impeller 自动选择与回退路径，OpenHarmony NEXT 以 Impeller/Vulkan 候选包与 Skia/OpenGLES 诊断包分别实测）；微信小程序先完成 `glass-easel` 模板与滚动前置改造，再逐页试点 Skyline 并保留 WebView 回退。媒体与缓存按四级信任域划分，严格遵守服务端 `Cache-Control: no-store` 与 `memory_only` 优先于客户端缓存分类，统一 `401/403` 与 `304 + Cache-Control: no-store` 语义，经 OpenAPI 引入交付用途契约（`public_cacheable`、`explicit_export`、`memory_only`），并实施图片降采样与 `ImageCache` 内存上限。
  - **共享纯计算内核与原生能力规划（`required`，Phase 1A–2）**：共享纯计算内核采用公开仓独立 Cargo Workspace（沿用 `AGPL-3.0`）、薄版本化 C ABI（`cbindgen` + `ffigen` + `dart:ffi`）与裸 `wasm32-unknown-unknown` 线性内存接口，严禁迁入服务端存储加密 `SHCE v1`、网络栈、认证状态机、UI 视图或 Go 后端领域逻辑；系统推送、硬件生物识别与受认证安全存储通过 `PushPort`、`LocalAuthenticationPort`、`SecureVault` 及 Pigeon（Dart/Kotlin/Swift）与 ArkTS 受控操作清单接入，Linux 测试使用内存替身。
- 管理员在用户端读取未发布内容或隐私信息时，必须走独立的 `/api/v1/admin/...` 接口并强制 `no-store`，禁止混入普通读接口的私有缓存。

## 3. 数据库隔离、主键与对外标识

### 授权与迁移

PostgreSQL 18 的 `core`、`identity`、`billing`、`guard`、`platform` 五个 Schema 隔离信任域。运行角色在这些 Schema 上须有 `USAGE`，不得拥有 Schema 或具有 `CREATE`。表、序列和函数逐项授权，未分类对象默认无权限。重复声明 `GrantSpec` 会报错。

迁移所有者执行 `print-grants` 生成的 SQL，其中包含原生 `ALTER DEFAULT PRIVILEGES`。`PrintGrants` 自带 `BEGIN` 和 `COMMIT`，使用 `psql -v ON_ERROR_STOP=1` 时不要再加 `-1`。`Builder.VerifyCatalogGrants` 只读核对迁移后的系统目录，覆盖表、列级 `SELECT/INSERT/UPDATE/REFERENCES`、序列和函数权限。审计表的 `UPDATE/DELETE/TRUNCATE` 拒绝测试只在 `backend/pkg/testpg` 的回滚事务中执行。

M6 正式迁入存量数据前，开发期结构调整合并到初始迁移。旧数据通过一次性离线 ETL 导入并全量对账。

### 标识与匿名化

- 业务主键使用原生 `uuidv7()`。用户主页使用 `/@username`，内部外键关联不可变的 `identity.users.id`。外部身份按 OIDC 的签发者和主体绑定到 `identity.user_identities`。
- 学校和校区使用可读的 `slug`。课程、教师、评价、帖子和资料使用首位非零的 10 位随机数字短码。只在对应唯一约束冲突时重试。业务单号由两位大写前缀、`YYMMDD` 和随机数字组成。会话和内部私密记录使用 UUID。
- 改名和 OIDC 注册禁用 `deleted_` 前缀，不区分大小写。注销到期立即隐藏署名，评价返回 `author: null`。River 的 `finalize_account_closures` 逐人提交，删除外部身份和角色绑定，吊销会话，清除个人字段、密码哈希和偏好学校，保留原主键。账号状态改为 `disabled`，用户名改为 `'deleted_' || replace(id::text, '-', '')`，完整保留 UUID 以避免同毫秒冲突。事务写入不含个人信息的 `account.closure.finalized` 审计，释放原用户名与 OIDC 身份。
- `expire_review_drafts` 每小时清理过期评课草稿，每批最多 200 条。每人最多保留 50 条未过期草稿。创建和发布分别使用独立幂等键。`/api/v1/me/review-votes` 和 `/api/v1/me/review-drafts` 使用绑定账号的签名游标，按更新时间、ID 倒序分页。编辑冲突时通过 `GET /api/v1/me/review-drafts/{id}` 单独读取本人未过期草稿。

## 4. 权限模型、路由校验与隐私保护

- **关系表 RBAC**：在 `platform` Schema 下通过 `platform.roles`、`platform.role_permissions`、`platform.role_bindings` 三张标准关系表配合 `sqlc` 实时查库鉴权，不引入独立权限守护进程，也不维护多节点内存权限缓存或多余的 `*_revisions` 历史表。授权变更与只追加的 `platform.audit_logs` 在同一事务内提交，撤权立即生效。
- **管理员资格与撤权**：只有 `status='active'` 且注销时间为空或晚于当前时间的账号可获新绑定。申请注销、最终注销及全局撤权先锁定系统 `super_admin` 角色行，再核对其他账号的全局绑定。四维均为 `*` 的活跃超级管理员至少保留一人。查询匿名作者、读取隐私信息、角色与绑定写入、审核决策、策略更新（`platform.policies.manage`）、目录和学期写入取得资源锁后，在原事务重新查询主体状态、角色绑定和权限，幂等回放也必须通过复核。
- **跨校区迁移**：评价跟随评价对象的校区。资料校区由必填的课程决定，课程变更校区或合并时，资料及对应的 `waiting` 审核任务在同一事务同步校区。教师变更校区不影响资料，教师合并只更新资料的教师关联、修订号和待审任务的目标修订号。已有审核结论的任务与历史审计沿用原范围。合并会提升迁移草稿的修订号。含两个校区的快照按 `(school, "*", "catalog", "*")` 写审计，包括从指定校区改为全校或反向变更。同校区操作保留具体校区。
- **会话隔离**：每个标签页在 `/api/v1/auth/session` 确认主体时绑定 CSRF Cookie 快照。写操作及挑战重试在发送前核对快照，缺失或变化就中止并重新查询会话。登录、退出与切号通过 `BroadcastChannel('stuhelper:auth')` 通知其他标签页，不传令牌。页面在 `focus` 和 `pageshow` 时也核对 Cookie。换号、会话失效或 403 复核失败时递增 `sessionEpoch`，清空 HTTP、查询、变更缓存和表单。403 复核确认主体未变时保留编辑和错误提示。
- **多层级作用域**：角色绑定维度为 `(school, campus, module, group_id)`（`*` 表示通配），支持全站、全校、单校区及单校区单模块版主等精细授权。非超级管理员向下委派权限时，严格校验目标权限点与作用域均为自身子集，且不允许委派 `platform.*` 权限。
- **启动期路由自检**：所有接口统一通过 `app.Register` 注册。启动时校验每条路由的 `Auth`、`Cache`、`Guard` 与 `Consent`。Admin 路由还必须声明 `Permission` 与 `Scope`，缺项即拒绝启动。路由声明与内核 `PermissionProvider` 的额外权限共同决定权限种子、角色权限白名单和动态多语言键。OpenAPI 由路由声明生成。
- **多校上下文传参（RFC 9110 / AIP-122）**：所有接口统一经 URI 传递学校标识——归属学校的业务接口走 URL 路径（`/api/v1/schools/{school}/...`），后台策略、绑定、审计与审核查询统一走可选查询参数 `?school=`（配合 `campus`、`module`、`group_id`），策略写入按请求体中的学校鉴权；全仓禁用 `X-School-ID` 等隐式自定义业务上下文请求头，私有响应 `Vary` 收敛为 `Cookie, Authorization, Accept-Language`。
- **审核台控制面与内容适配器分离**：平台审核调度层（`backend/internal/appcore/moderation.go`）只管理统一工单状态机、单号、审计、幂等与多模块权限收敛（统一权限 `moderation.decide` + 四维 `module` 作用域），不得直接查询或锁定任何具体业务内容表；各内容模块实现 `ModerationHandler`（`LockTargets`、`LoadPreview`、`ApplyDecision` 返回更新后的 `(targetRevision, targetState)`），评课专属直管接口保留 `/api/v1/admin/reviews*` 与 `reviews.moderate` 权限。
- **审核检索与加锁顺序**：`reviews_admin.go` 承担评课管理路由。通用 `moderation.go` 不依赖评课域，`moderation.sql` 不访问 `core.reviews`。内容方在入队时提供 `platform.moderation_tasks.search_text`，评课使用短码、标题和正文，编辑同步刷新待审任务。批量审核按本批次中各适配器最小的 `ContentKind` 排序，每个适配器接收一次去重、升序排列的目标 ID。社区先按 ID 升序锁定所有目标帖子和评论所属帖子，再按 ID 升序锁定评论。
- 批量审核、最终注销和目录变更遵循同一套**跨模块写入锁序**，注销依次处理身份、目录、社区、群组、资料、评课、Wiki、收藏、媒体、通知、开放平台和反馈中涉及的模块。注销和目录变更共用内置扩展的注册顺序。涉及的账号、学校和目录行先加锁。评课锁完成后，按 `(target_kind, target_id)` 升序锁定评分统计行，目录合并同时覆盖来源和目标。注销和目录变更在各模块获取内容锁后，同事务完成审核任务更新。资料和收藏项按 ID 升序锁定。评课先锁根评价，再锁回复，各自按 ID 升序。教师合并一次锁定直接评价该教师的记录和通过 `review_teachers` 关联的课程评价。评课关联和待审任务先于追评、草稿处理。目录合并持有学校行的 `FOR NO KEY UPDATE` 锁，与目录写入及 `FOR SHARE` 互斥，同时允许审核决策插入时的学校外键检查。
- **匿名与隐私字段隔离**：普通读接口的响应 DTO 结构体不包含匿名内容的真实作者或个人敏感信息（PII）。反查匿名作者或读取敏感隐私必须走单独的强审计接口，并按权限分级要求填写操作原因：**超级管理员 `reason` 选填，分派出去的普通管理员 `reason` 必填**，两类操作均在同一事务内写入只追加审计日志。

### 写入与账号生命周期

- `UserWritePolicy` 约束用户写入。事务内先锁账号，再锁内容。`UserActiveOnly` 拒绝冷静期写入并返回 `403 forbidden`。`UserAllowClosing` 允许未到期账号取消注销、管理收件箱、撤回本人内容和删除自己的草稿或未完成上传。幂等回放同样复核，账号到期后两种策略都拒绝写入。
- 最终注销时，评课模块清理草稿、撤回未公开的评课和回复、终止待审追评与对应工单。资料模块同时关闭待审删除和申诉。每个账号单独提交，失败汇总交由 River 重试。会话过期或吊销满 7 天后清理，轮换记录至少保留到原刷新期限。过期或已用满 24 小时的交换码由同一作业清理。已完成暂存清理的上传记录保留 1 天。清理作业每小时运行，每批最多删除 1,000 条。
- 本地密码登录按直接连接的来源 IP 以及该 IP 与归一化用户名的组合分别使用进程内令牌桶，单个来源最多占两个并发名额，总共最多占用三个。超限返回 `429 rate_limited` 和 `Retry-After`。各进程计数独立。
- `moderation.ViolationCategories` 统一定义 24 个违规分类及其顺序。OpenAPI 枚举生成 `@stuhelper/client-core` 的 `VIOLATION_CATEGORIES`，后端从同一份定义导出用户端名称、提示和管理端分类的动态翻译键。审核举报和裁决的非空分类统一经 `moderation.CategoryCode` 校验，公开评课不携带裁决原因。收件箱未读摘要的 `latest_updated_at` 是未过期未读记录中最近一次更新时间，无未读记录时省略。

### 安全威胁模型（核心防御标尺）

1. **校园公用电脑与浏览器状态残留**：假设前一名用户在图书馆或机房公用电脑上断网提交登录/退出、触发 `401/403` 或直接离开后，另一名用户接着操作——所有 Mutation 全局禁用离线暂停与自动重试（`networkMode: 'always', retry: false`），密码绝不进入 TanStack `variables`/`MutationCache`；终止性 `401/403` 在收到响应头后立即清空 L1 查询与活跃观察者数据（可恢复风控挑战由独立挑战协议处理，等待期间的保护与会话切换在接入真实风控时完善）；主动退出立即同步清理本地会话与缓存，服务端退出失败时明确提示并支持重试。
2. **跨站请求与敏感缓存**：浏览器 Cookie 写请求强制校验唯一的允许来源（`Origin`）和双提交 CSRF 令牌。Bearer 写请求和声明 `AllowNoOrigin` 的公开接口允许省略来源，提供来源时必须唯一且在允许列表内。微信客户端的 PATCH 可经 POST 和精确的 `X-HTTP-Method-Override: PATCH` 进入同一条路由；敏感响应强制 `Cache-Control: no-store`，私有 `ETag` 绑定主体、学校、语言与响应体。
3. **数据库运行角色越权与审计篡改**：受限运行角色仅拥有被显式分类的信任域对象权限，无超级权限、无 Schema、表、列、序列和函数级 `PUBLIC` 残留、无审计表表级或列级改写/删除/截断权限。
4. **开发与测试能力外泄**：演示种子仅限本地源隔离库迁移时显式开启，服务运行期拒绝开启 `DevSeed`。本地密码登录由独立的 `STUHELPER_LOCAL_AUTH` 开关控制，默认关闭。
5. **契约漂移与扩展冲突**：单实例扩展 Hook 重复注册在启动期直接报错，合并扩展契约时校验核心路径、参数、组件与安全方案不被静默覆盖。

### 存储、媒体与资料

- **文件存储**：`STUHELPER_STORAGE_DRIVER` 默认使用 `local`。`STUHELPER_STORAGE_ROOT` 指定本地对象与暂存目录，默认 `data/storage`。迁移和服务进程共享可写目录。云端驱动仍在本地暂存分块，完成后由服务器上传。
- **驱动配置**：以下变量均使用 `STUHELPER_STORAGE_` 前缀。S3 读取 `BUCKET`、`REGION`、`ACCESS_KEY`、`SECRET_KEY`，可选 `ENDPOINT` 和 `PATH_STYLE=true`。COS 读取桶的 HTTPS `ENDPOINT`、`ACCESS_KEY` 和 `SECRET_KEY`，校验 CRC64。BHpan 使用运营方专用资料库的 `ENDPOINT`、`ROOT_ID`、`TOKEN`，另可用 `DATA_ORIGINS` 指定空格分隔的 HTTPS 数据源。管理端仅显示驱动名称、健康状态、就绪对象数和字节总数。
- **迁移期读取**：`STUHELPER_STORAGE_READ_DRIVERS` 用逗号或空白分隔只读驱动。以 `STUHELPER_STORAGE_S3_BUCKET`、`STUHELPER_STORAGE_LOCAL_ROOT` 等驱动前缀覆盖通用配置。本地读取目录默认沿用 `STUHELPER_STORAGE_ROOT`。主驱动为云存储，或本地主驱动配置了多个云端只读驱动时，各云端只读驱动须使用自己的前缀指定端点和凭据，S3 可使用默认端点。驱动重复、未知或配置无效会阻止启动。预览、下载、ZIP 和社区图片按对象记录选择驱动。上传、去重和回收只操作主驱动。
- **流式上传**：每个用户最多同时打开 20 个上传。客户端按 4 MiB 顺序提交，服务端逐块设置读写期限，在完整接收后核对 SHA-256、文件类型和学校策略。分块读取发生临时错误时，服务端将暂存文件截回已确认的偏移量，客户端可从该位置续传。只有本人已有的可用附件可以免传。跨账号复用必须先收到完整字节，再锁定就绪对象并创建独立附件。同一驱动下 SHA-256 相同的并发上传通过 PostgreSQL `LISTEN/NOTIFY` 协调。媒体模块按需共享一条由 `appcore.Listen` 订阅的连接，订阅成功、重连或收到通知后复查对象状态，最多等待 1 分钟。
- **版本与权限**：草稿和待审版本共用唯一约束。未提交的版本仅作者可见，管理端历史和文件预览均排除草稿。个人和管理资料列表只返回最新可见版本，管理端打开资料抽屉时才请求版本历史和当前修订号。提交修改不影响已发布版本，审核通过才切换版本指针。管理资料分类、目录和读取目录所需的在用课程选项只需 `resources.manage`，内容直管使用 `resources.moderate`，通用队列按 `moderation.decide` 和学校、校区、模块过滤。队列从 `summary.kinds` 获取操作、快捷键和变更展示方式。账号到期立即隐藏署名，注销事务清理未发布内容并释放引用。
- **下载与回收**：上传、预览、下载和 ZIP 强制 `no-store`。预览仅开放 PDF、PNG、JPEG、WebP、GIF、纯文本和 Markdown（`text/markdown`）。每门课程最多 500 个资料目录。创建 ZIP 清单必须带 `Idempotency-Key`，清单绑定账号与学校，清单和回放均在 10 分钟后过期。每个账号最多 20 个有效清单，每个清单最多 50 个文件、合计 2 GiB。下载前每个文件只调用一次 `Stat`，逐项写入时复核数据库中的发布状态与对象键，打开失败立即中止流。River 每小时清理过期上传和清单，并按每批最多 200 条释放创建已超过 24 小时且未关联资料的暂存附件，同事务扣减对象引用计数。零引用对象先在短事务中标记为 `deleting`，再在事务外删除，成功后标记为 `deleted`。物理键包含 UUIDv7，同一内容重新上传时不会与旧对象共用键。本地驱动每小时清理对象目录中超过 2 小时的孤立临时文件。

### 社区、群组与收藏

社区支持帖子、评论、匿名互动、图片、举报和申诉。帖子可关联课程、教师或资料。关联目标失效后，公开页面隐藏受限内容，作者可在自己的列表里修改关联。审核预览与作者反查分别鉴权，反查写入审计。

校园群组（`groups`）提供按学校/校区/分类浏览与全文检索、自由/审核/仅邀请三种加入模式、一次性哈希邀请码与每小时过期清理作业、群成员角色管理与群主转让、群公告与通知投递、统一审核队列（`group_submit`/`group_report`/`group_appeal`）以及基于四维 `(school, campus, "groups", group_id)` 作用域的后台直管（`groups.moderate`）。归档仅允许对已发布群组执行，统一取消待处理入群申请并同步开放举报任务版本；所有重新发布路径均要求存在有效活跃群主。账号最终注销时先在锁后复核新鲜成员状态，再向最早活跃管理员或成员移交群主并清空历史裁决原因；独人群组若原为已发布则归档并同步开放举报，若未发布或已隐藏/移除则转入移除态并关闭待审任务。

PostgreSQL 18 的 `core.visible_*` 视图统一定义公开可见性，收藏通过 `core.visible_targets` 查询各类目标。目录评分读取物化统计表 `core.review_target_stats`。课程和教师创建时初始化零值，评价表的语句级触发器按目标聚合已发布非回复评价的数量和推荐分净变动，按 `(target_kind, target_id)` 升序更新，跳过零变动。

收藏覆盖课程、教师、资料、帖子、评价和 Wiki 词条。列表可按同一类型批量查询收藏状态，收藏夹支持批量移动和移除。课程或教师合并时迁移收藏。Wiki 收藏在筛选、排序、分页和导出前取当前可见标题，失效时清空显示标题，幂等回放也要核对标题。其他失效条目保留标题快照并标记不可用。读取详情仍需通过当前权限检查。

### Wiki 协作、审核与治理

成员通过 `content.enter` 校验后读取学校 Wiki。目录只连接筛选结果中的可见父页。正文由服务端解析为带 `parent_index` 的扁平节点，客户端按节点类型渲染，站内链接以当前可见性解析，图片只从同校、同页、同修订的绑定读取。图片流与管理响应强制 `no-store`。

`wiki.moderate` 按学校、校区、模块和 `wiki.<板块 UUID>` 校验。隐藏或封存当前版时清空搜索与出链，保留子页。恢复重建投影并保留 AI 暂停状态。受限历史每次读取都复核授权并写审计，幂等记录只存修订 ID。

校级或校区级 `wiki.delegate` 可向其他活跃用户委派板块审核员或免审编辑模板。模板使用保留的非系统角色，普通角色管理不能创建、改写或删除它们。委派者须在每个目标板块持有模板的全部权限。每条绑定只覆盖一个明确板块，新板块不继承。列表、预览和写入回执只返回操作者有权管理的学校和校区。授予按模板角色、目标账号、学校、板块 UUID 升序加锁。撤销按绑定 ID 和完整范围执行 `DELETE … RETURNING`，在取得行锁前后复核授权，失败则回滚。幂等记录只保留标识和范围，回放时重新查询当前可见绑定。

学校策略 `wiki.edit_mode` 默认要求审核。只读模式关闭建页、编辑预览、草稿写入、提交与图片上传，保留举报和本人清理入口。可信发布模式允许具备对应板块 `wiki.edit.trusted` 的成员直发或主动送审。受保护页面另查可信编辑权或 `wiki.moderate`。每人最多保留 50 份有效草稿，每作者每校最多 20 份待审提案，同一页限一份。提交按草稿版本、页面版本和基线修订分别检测冲突。发布、精确回滚都追加修订并替换搜索和链接投影，基线已变的其他提案自动关闭并通知作者。正文统一 LF，行数由 `go-udiff` 计算，两侧合计超过 10,000 行时省略统计。

统一审核按同一绑定的学校、校区、模块和板块核验 `moderation.decide`。提案仅允许批量驳回，举报只可单项处理。审核通过的版本已复核，免审直发进入巡查队列，作者不能自行批准或巡查。回滚仅在标题、别名、正文和内容哈希与有效独立复核根完全相同时继承复核。封存根版本同步撤销依赖它的复核。校级 `wiki.manage` 管理板块和目录，结构写入锁定学校，允许同校跨板块父子关系，全树最多六层，跨范围移动前须处理在途工单，归档板块须先清空非移除页面和待办。

写事务按幂等键、账号、学校和板块、页面、依赖行、工单的顺序加锁。审批先按 UUID 锁定作者及操作者，避免与注销改名和署名外键检查交叉等待。页面写入使用 `FOR NO KEY UPDATE`，同页写入互斥，其他页面可同时建立指向该页的链接。投影写入对互链目标使用 `FOR KEY SHARE NOWAIT`，遇到更强的冲突锁时整笔回滚。

草稿、提案和正式修订各自绑定同页图片，上传和免传均验证静态 PNG 或 JPEG。图片一旦进入正式修订，成员读取或复用时必须仍有可见修订引用该图。仅从未发布的图片可单凭本人的有效草稿或保留期内的提案引用使用。审核员按在途工单权限查看配图，审批只迁移图片关系。草稿与终态提案保留 30 天，按小时清理。解除引用后同事务提交 River 作业，重新锁页并复核三类引用后才释放资产。注销到期实时隐藏署名，最终清理删除私人草稿、提案及署名，移除未发布空壳，关闭并脱敏本人在途任务，保留已发布历史和配图。收件箱只显示当前可见的词条标题及短码。

扩展通过 `PublishedWikiReader` 读取已复核词条的语法树、复核证据与校级清单指纹。指定校区时可读该校区和全校通用页，未指定时可读全校。证据记录词条的实际校区和板块，跨校区或板块移动后旧证据失效。语法树保留正文中可见的网址，省略隐藏的链接目标、图片资产 ID 和内部路径。未复核关联页只返回短码、标题和发布时间。

Wiki 发布、导入和涉及正式修订的治理变更在写事务内通知 `ContentEventObserver`。移动或移除未发布空壳时保留治理审计，不发送修订事件。

离线工具通过 `app.ImportWikiSnapshot` 提供校内板块、来源标识、相对路径与图片字节。导入前校验六层目录、链接和图片，事务中锁定学校并先分配全部短码，再写首版、媒体绑定与投影。同来源同摘要跳过，摘要变化时整批回滚。调用方需提供真实审计主体和原因。校级映射和原始语料留在核心仓外。

### 开放平台

开放平台（`openplatform`）基于 Apache-2.0 协议的 `authelia.com/provider/oauth2` 实现 OAuth 2.1 授权服务器（强制 PKCE `S256`、RFC 9700 挑战防重放、授权码重放级联撤销、刷新令牌轮换与复用检测、`client_credentials`、RFC 7009 令牌撤销与 RFC 7662 自省），通过 `RoutePolicy.AllowNoOrigin`（仅允许 `Public` 无 Cookie 路由）注册全部 OAuth 与 Bearer 开放接口（`/api/v1/open/me`、`/api/v1/open/schools/{school}/courses`、`/api/v1/open/schools/{school}/groups`）。应用密钥仅以 bcrypt 哈希落库且一次性明文不进入 `platform.idempotency_replays`；Webhook 签名密钥以带版本与密钥标识的 AES-256-GCM 密文落库（支持独立 `STUHELPER_WEBHOOK_SECRET_KEY` 与 `STUHELPER_WEBHOOK_SECRET_KEYS_PREV` 零停机轮换），投递作业采用 `github.com/standard-webhooks/standard-webhooks/libraries`（MIT）签名与 `code.dny.dev/ssrf`（MIT）建连期防 SSRF 校验并禁止重定向。管理端通过全局 `open_platform.manage` 治理应用生命周期（批准/暂停/恢复/吊销）并同步审计、通知与令牌回收；账号注销事务同时吊销名下开发者应用及已授权第三方访问。

### 通知

业务事务向 River 提交通知事件。投递任务锁定接收账号，复核账号状态和互动偏好，再按事件键去重，按策略窗口聚合互动。通知写入与任务完成同事务提交。收件箱使用签名游标，已读和未读记录分别按策略过期。未读角标随回执更新，通知中的关联内容仍受可见性限制。

## 5. 业务策略中心与多语言维护

- **业务策略范围**：公开核心现有 23 项策略。管理端策略中心长期控制在 30–40 项需要日常运营调整的业务规则，通过强类型 `app.Spec[T]` 声明，并在事务开始前读取快照传入数据层。LRU 容量、缓存 TTL、连接池大小与超时时间等技术运行参数一律采用代码默认值或环境变量，不进入管理界面或翻译词典。
- **分层多语言**：Admin 仅维护 `zh-CN` 与 `en-US`；Web、小程序及原生端维护 8 种语言并支持阿拉伯语 RTL 布局。开发时只需编辑分域 `zh-CN` 源词典，运行 `pnpm run i18n:diff` 导出差异词条后再同步翻译其他语言。CI 与 E2E 自动检查静态词条、后端导出动态键（策略/能力/错误码）、占位符一致性、源码裸中文以及小屏 RTL 横向溢出；正式法律正文须经人工审定。

## 6. 日志与异常处理

`Builder.CLI` 通过 `app.ConfigureLogging(os.Stderr)` 将结构化 JSON 日志写到标准错误，标准输出留给契约、词条和授权 SQL。使用 `X-Request-Id` 关联请求，禁止记录密钥、令牌和隐私原文。客户端主动取消请求按 499 处理，不记为 500。业务审计随事务写入 `platform.audit_logs`。

请求中间件内置异常恢复（Recoverer）。发生 panic 时只记录异常类型及请求上下文。响应尚未开始时清除残留响应头，返回带 `no-store` 的 500 问题详情。流式响应已经开始时直接中止，避免把错误正文拼进文件。

## 7. 里程碑与后续计划

| 里程碑 | 状态 | 范围与验收重点 |
| --- | --- | --- |
| M0 | 已完成 | 单向扩展、Huma、五个业务 Schema、River、TS 客户端与全栈 CI |
| M1a | 已完成 | Web 与 Admin、设计令牌、OIDC、本地认证、四维 RBAC、协议和个人资料 |
| M1b | 已完成 | 多校目录、短码、检索和私有 ETag 协商缓存 |
| M2 | 已完成 | 评课、草稿、投票、回复、审核台和即时撤权 |
| M3a | 已完成 | 存储、媒体、资料版本、预览、Range 和 ZIP |
| M3b | 已完成 | 社区互动、内容审核、收藏夹和批量操作 |
| M3c | 已完成 | River 通知、偏好、去重聚合、未读与过期处理 |
| Hardening | 已完成 | 依赖约束、并发锁序、权限复核、会话隔离、分包、生成与测试门禁 |
| M3d | 已完成 | 校园群组（`groups`）和开放平台（`open_platform`） |
| M4 | 计划 | 扩展接入与运维验收。复核 `contentOverlay` 和 `guardChallengeHandler` 的实际调用，拟接入 `/metrics`、`SENTRY_DSN` 和 `UMAMI`。这些端点和配置当前未实现。 |
| M5 | 代码与本地自动化已完成 | M5a 跨端认证与审核，M5b 原生微信小程序，M5c Flutter 原生应用、统一生成与 PG18 联调。小程序和移动端仍需真机验收，鸿蒙 NEXT 另需使用独立 SDK 构建 HAP |
| M6 | 计划 | 一次性离线迁移、脱敏演练、全量对账与切流 |
