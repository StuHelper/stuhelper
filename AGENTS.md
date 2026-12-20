# StuHelper 开发约定

## 仓库边界
- 采用双仓单向 Open-Core 模式：只有外部扩展仓依赖本公开仓，本仓可独立完成启动、代码生成、构建、测试与发布。
- 本仓不引入任何私有扩展仓的名称、接口、校内专属数据或生产部署配置。
- `local`、`s3`、`cos`、`bhpan` 等对象存储驱动统一保留在公开核心。
- 新功能直接按目标数据模型实现，不保留旧模型兼容代码；存量老数据后续通过一次性离线 ETL 导入。
- 项目统一使用 `StuHelper` 命名。开发过程中不要覆盖未提交的本地改动，也不要修改仅作参考的旧版本目录。

## 后端与数据规范
- HTTP 层基于 `Huma v2 + Chi` 定义接口与 OpenAPI 契约；数据层使用 `pgx/v5 + sqlc + Goose`；依赖生命周期由 `Fx` 管理，异步任务统一走 `River`。
- 所有路由必须通过 `app.Register` 注册。启动时自动校验每条路由的 `Auth`、`Cache`、`Guard` 与 `Consent` 声明，管理接口还须声明 `Permission` 与 `Scope`，缺项直接拒绝启动。
- 私有强 `ETag` 绑定当前用户、学校范围、语言和响应内容；敏感接口强制 `Cache-Control: no-store`，前端遇到 `401`/`403` 立即清空 L1。仅当 `403` 后重新查询会话并确认仍为同一主体时保留当前编辑。
- PostgreSQL 18 按 `core`、`identity`、`billing`、`guard`、`platform` 五个 Schema 隔离信任域。
- 迁移连接使用表所有者角色，配合原生 `ALTER DEFAULT PRIVILEGES` 与 `print-grants` 为受限运行角色授权，并在测试中直接查验数据库系统目录核对表、序列和函数权限。
- 五个业务 Schema 内的表、序列和函数逐项授权。运行角色在五个 Schema 上必须有 `USAGE`，不得有 `CREATE` 或所有权。
- `extensions` 单独安装 `pg_trgm`，不计入五个业务 Schema。索引和生成列用不可变函数 `core.join_text(text[])` 拼接文本数组。
- 保留不区分大小写的 `deleted_` 前缀。注销到期立即隐藏署名，River 逐人事务以 `'deleted_' || replace(id::text, '-', '')` 生成 40 字符 UUIDv7 墓碑，同时删除角色绑定和未发布草稿。每小时分批清理到期草稿。
- 只允许为活跃且未到注销期限的账号绑定角色。申请注销、最终注销和撤销全局绑定时先锁系统角色行，至少保留一名四维全局的活跃 `super_admin`。读取隐私、反查作者、变更角色或绑定及审核决策在获得资源锁后、幂等回放前用相同事务复核账号和权限。
- 课程或教师变更校区、合并时，评价、资料和待审任务同事务跟随目标校区，已决任务和历史审计不动。跨校区快照仅记在 `(school, "*", "catalog", "*")`，同校区保留原范围。
- 运行角色对审计日志表仅具备插入和查询权限；策略更新、审计记录、幂等回放与任务入队在同一数据库事务内提交。
- 租户/学校上下文仅经 URI（Path `/api/v1/schools/{school}/...` 或 Query `?school=`）传递，禁止使用 `X-School-ID` 等自定义业务上下文请求头；私有响应统一 `Vary: Cookie, Accept-Language`。
- 审核台遵循控制面与内容适配器分离：`backend/internal/appcore/moderation.go` 不得直接查询具体业务内容表；通用审核队列统一使用 `moderation.decide` 权限配合四维 `(school, campus, module, *)` 作用域收敛。
- `moderation.go` 不依赖评课域，`moderation.sql` 不访问 `core.reviews`。内容适配器在入队和编辑时维护 `platform.moderation_tasks.search_text`。批量审核先按 `ContentKind` 排序，再将每类目标 ID 去重、排序后依次加锁。
- `backend/pkg/app` 是稳定的公开入口，`backend/internal/appcore` 提供注册、授权、策略、审核、审计与任务调度。M3a 的 `storage`、`media`、`resources` 在 `backend/internal/domains` 实现 `Extension`，由 `app.New` 组装。新域只依赖 `appcore`，离线导出契约和迁移时不得访问运行时连接。
- 上传、下载、预览和 ZIP 经 `Register` 注册并设置 `CacheNoStore`。上传按声明大小限流，预览仅允许 PDF、指定栅格图片和纯文本。回收先提交删除标记，再在事务外操作存储。存储凭据只从环境变量读取。
- 运行时二进制统一通过 `app.ConfigureLogging(os.Stderr)` 输出结构化 JSON `slog` 日志至 `stderr`，客户端主动取消（`context.Canceled`）不记为 `500` 错误日志。

## 前端与多语言
- 从后端导出的 OpenAPI 生成唯一 TypeScript 客户端，前端统一通过 `@stuhelper/client-core` 与 `@stuhelper/vue-core` 访问接口，ESLint 禁止业务组件直接调用裸 `fetch`、`axios` 或未封装的异步查询 Hook。
- `@stuhelper/design-tokens` 是全端唯一主题与令牌真源，编译产出 Web CSS（`tokens.gen.css`）、桌面 Admin CSS（`admin.gen.css`）、小程序 WXSS（`miniprogram.gen.wxss`）与 TS/原生常量（`tokens.gen.ts`）；桌面 Admin 使用 `Vue 3 + Ant Design Vue + Tailwind CSS v4`（Tailwind 仅负责布局与间距，皮肤令牌经 `ConfigProvider` 与 `admin.gen.css` 注入，延续 `stuhelper-v0` 原文件移植 `.vue` + 薄 `api.ts`）。
- 标签页绑定 `/api/v1/auth/session` 确认时的 CSRF Cookie 快照。写入和重试前若快照缺失或变化，立即中止并重新确认会话。通过 `BroadcastChannel('stuhelper:auth')`、`focus` 和 `pageshow` 同步。换号或失去确认后清空查询、变更、HTTP 缓存和旧表单。
- 幂等写操作统一走 `@stuhelper/vue-core` 的 `useScopedMutation`，遇到网络故障或 `>=500` 响应且入参未变时自动复用同一个 `Idempotency-Key`。
- 导航菜单、页面标题和前端路由权限统一由 `RouteMeta` 推导。
- 后台策略中心长期控制在 30–40 项需要日常运营调整的业务开关；新增策略须先通过 `app.Spec[T]` 定义类型、作用域与校验规则。连接池、缓存容量、TTL 和超时等底层参数走代码默认值或环境变量，不放进管理台或语言包。
- Admin 仅维护 `zh-CN` 和 `en-US`；Web、小程序及后续原生端维护 8 种语言，阿拉伯语启用 RTL 布局。
- 修改文案时只编辑分域 `zh-CN` 源词典，运行 `pnpm run i18n:diff` 导出变更词条后再同步其他语言；正式法律协议文本须经人工审定。CI 自动校验静态词条、后端导出动态键、占位符和源码裸中文。

## 验证与交付
- 修改 HTTP 接口或 SQL 查询后必须运行 `make generate`，不得手动编辑自动生成的文件。
- 提交前确保 `make check` 与 `make test-e2e` 全部通过；数据库权限测试必须针对真实迁移表执行，浏览器 E2E 测试不得拦截 `/api/*` 伪造响应。
- 零引用的死代码与过期导出须立即删除；每个里程碑封板时执行 `docker compose build` 验证容器镜像构建链路。
- 严禁提交密钥、令牌、个人隐私数据或生产环境配置；本地演示账号仅限在隔离开发与测试库显式开启。
- 任何涉及远端推送、发版打 Tag、生产环境访问、数据库迁移、切流或回滚的操作，均须事先获得维护者明确确认。
- 详细架构与研发流程见 [docs/architecture.md](docs/architecture.md) 和 [docs/workflow.md](docs/workflow.md)。
