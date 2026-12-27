# 研发与测试验收流程

本文说明 StuHelper 日常迭代与每个里程碑切片的开发、测试和合入规范，确保所有改动都在真实的数据库与前后端联调环境下通过验证。

## 1. 基本工程准则

- **文档按职责拆分**：根目录 `AGENTS.md` 只保留简明的核心约定；长期架构与流程说明集中在 `docs/`；接口定义、表结构和多语言键清单统一由代码导出或生成，不在文档里手工抄写副本。
- **优先用工具自动拦截问题**：容易反复出现的架构或安全疏漏，尽量落实为编译期类型约束、启动期路由自检、ESLint 规则或真实 PostgreSQL 18 系统目录权限断言，并给出清晰的报错提示，不单靠口头约定。
- **所有检查以命令输出为准**：代码生成、多语言完整性、类型检查、竞态测试、前端构建、GitHub Actions 语法检查和端到端测试均由固定脚本执行，验收看实际运行结果。
- **端到端测试跑真实全栈**：除最外层第三方服务（如外部 OIDC 提供方、云对象存储）外，集成验收一律运行在真实 PostgreSQL 18 + Go 后端 + Vite 真实构建产物 + Chromium 之上；不允许通过 `page.route` 拦截 `/api/*` 伪造接口返回，也不允许用假表代替迁移表验证数据库权限。
- **开发与代码审查分离**：使用 AI 辅助编码时，编写代码与代码审查应在不同上下文中独立进行（优先采用不同模型交叉审查），并配合全套自动化测试把关。

## 2. 环境准备与单独复现

首次开发安装根目录 `.flutter-version` 指定的 Flutter Stable，再按 [README](../README.md) 配置隔离的 PostgreSQL 18，运行 `./scripts/install-tools.sh` 和 `make setup`。工具脚本默认安装 sqlc、actionlint、golangci-lint 和 gitleaks，按架构校验下载包与可执行文件的 SHA256，命中缓存时复核可执行文件。安装目录可由 `STUHELPER_TOOLS_DIR` 指定。

GitHub Actions 拆分三个工作流：`CI`（`.github/workflows/ci.yml`）、`Security`（`.github/workflows/security.yml`）与 `Mobile Spec`（`.github/workflows/mobile-spec.yml`）。`Security` 不忽略任何路径，由推送到 `develop` 或 `main`、以这两个分支之一为目标的 PR 或手动操作（`workflow_dispatch`）触发，检出完整历史并执行 `make check-security`。`Mobile Spec` 针对 `AGENTS.md`、`README.md`、`CONTRIBUTING.md`、`THIRD_PARTY_NOTICES.md`、`Makefile`、文档、`spec/mobile/`、小程序配置、规格校验脚本与工作流变更直接调用 `make check-mobile-spec`，避免纯文档变更跳过移动端规格检查。`CI` 同时启动 `verify` 与 `backend`：`verify` 离线生成契约并检查漂移，执行规格校验、静态检查、前端单测、Flutter 分析与真实 PG18 联调和生产构建，再打包生成时编译的服务端与 E2E 版 Web、Admin；`backend` 只用 Go 和 PostgreSQL 18 验证竞态与目录授权；`e2e` 只依赖 `verify`，下载保留 1 天的 `e2e-build`，恢复服务端执行权限后直接运行 `go run ./e2e`。

本地 `make test-e2e` 构建后端和测试版 Web、Admin，再运行 `go run ./e2e`。每个 `e2e/*.spec.mjs` 文件独享数据库、存储目录和 OIDC 提供方，共用的登录、导航、写入和策略恢复逻辑在 `e2e/helpers.mjs`。`sso.spec.mjs` 单独关闭密码登录。完整验收包含 PostgreSQL 中的资料、授权、审核策略、目录合并与审计记录核对。

复用上述构建产物单独执行目录测试时，可执行 `go run ./e2e --spec catalog-search.spec.mjs`。追加 `--grep 'campus, directories'` 可复现单个场景。按标题筛选时跳过需要整份文件共同产生的数据库记录核对。失败截图和 trace 在 `test-results/`，CI 保留 7 天。

## 3. 功能切片推进步骤

- OpenAPI 生成物必须通过漂移检查。ESLint 及负例测试拦截 Web 原生选择框和对话框、审核模块业务前缀与新窗口附件链接。

每个功能切片按以下 6 个步骤推进：

1. **设计卡确认**
   - 动手写代码前先整理一页简明设计说明，列清目标表结构、新增权限点、新增业务策略（核对策略中心 30–40 项总量范围）、路由元数据（`Auth`/`Permission`/`Scope`/`Cache`/`Guard`/`Consent`）、界面改动范围、E2E 测试场景，以及明确的 **非目标（本切片不做什么）**。
   - **必填「开源组件选型核查表」**：凡涉及非纯业务通用能力（限流、安全校验、文档/图像处理、认证协议、部署编排等），必须先核查现有成熟开源组件或官方 SDK，在设计卡中逐项列出 `能力项 | 候选开源组件或官方 SDK | 许可证 | 采用结论`；若不采用成熟组件，必须给出明确的技术理由，禁止在已有成熟方案时自行实现底层算法或以 Shell 维护复杂状态机。
   - 涉及审核、隐私或关联字段时，设计卡按状态列出四列可见性表（审核员 | 作者本人 | 公开列表 | 公开详情）。
   - **移动端与跨语言任务拆分要求**：凡涉及 Flutter 运行时、Rust 计算内核、原生宿主（Android/iOS/OpenHarmony NEXT）或微信小程序渲染迁移的切片，必须按单信任域拆分工作包（公共契约与规格、Flutter 启动与会话、媒体与列表、公开系统能力接口、小程序运行时、Rust 计算内核与独立验收），禁止在单一提交中混改无关信任域；设计卡须补齐 [移动端验收规范](mobile/acceptance.md) 规定的 12 项必填栏（含基准证据、敏感数据锁屏/后台可见性、先写失败测试、生成顺序、体积与帧率预算、真机验收及回退条件）。跨语言生成严格按「契约真源 → `make generate`（OpenAPI / Pigeon / C ABI 头文件与绑定）→ 漂移检查 `git diff --exit-code` → 公开仓独立验证」顺序执行。
   - 维护者确认方案后再开始编码。
2. **按目标结构一次性实现**
   - 按照确认好的设计与 [architecture.md](architecture.md) 直接实现目标形态：不加旧数据模型兼容层，已有成熟开源库的能力不重复手写，业务逻辑按职责拆分，避免堆成上千行的超大 Service。
   - 认证、会话、授权、账务等安全关键路径禁止为了压行数或形式对称省略异常与网络失败分支；导出 SDK / 跨模块公共 API（`backend/pkg/app`、`packages/*`）以及包含多个同类型或可选参数的函数统一使用具名 `Options` 对象（参照 Google Go Style Guide），并将关键安全回调（如鉴权失效回调）设为编译期必填。
   - 发现零引用的死代码或过期导出须立即删除，不以“未来可能用到”保留。
   - 会话与权限状态机保持字段职责单一，不复用多义版本号或标志位（例如将“缓存失效代际”与“登录会话代际”拆分，防止回调重入互相污染）；核心认证链路（`login`/`session`/`logout`）按响应状态矩阵（`2xx`/`401`/`403`/`5xx`/离线/竞态中止）补齐表驱动单测。
   - 提交独立代码审查前，实现方须先对照 [architecture.md](architecture.md) 中的安全威胁模型逐项自检断网、切页、刷新、越权与多角色场景。
   - 前端发现后端缺少字段时，及时反馈并修正接口契约，禁止静默隐藏或禁用功能来绕过缺失字段。
   - 界面文案只修改分域 `zh-CN` 源词典；调整接口契约或 SQL 后及时运行 `make generate`，不手动修改生成产物。
3. **多语言同步与全套本地检查**
   - 运行 `pnpm run i18n:diff` 导出新增或变更词条，同步翻译并校对其他语言（Admin 同步 `en-US`，用户端同步其余 7 种语言）。
   - 在本地完成以下检查命令（按变更范围选择独立入口或完整入口，避免重复执行重叠子目标）：
     - `make generate`（核对生成差异，再次运行应无额外改动或未跟踪产物）；
     - **独立快速入口**（开发期按需单独执行）：`make check-mobile-spec`（仅校验 `AGENTS.md` 字节预算、文档站内链接与标题锚点、`spec/mobile/` 完整结构与页面渲染模式一致性以及 Open-Core 边界隔离）或 `make test-mobile`（已包含 `check-mobile-spec`、`scripts/p01-weapp-globals.test.mjs`、小程序检查/单测/构建与 `make test-native`，无需再前置执行 `make check-mobile-spec`）；
     - **完整验证入口**（提交前必须执行）：`make check`（已包含 `check-mobile-spec`、`test-go`、`test-web`、`test-native` 与 `actionlint`，涵盖 `make check-mobile-spec` 与 `make test-mobile` 的全部移动端校验项，无需连续重复执行，同时覆盖 PostgreSQL 18 目录权限校验、`golangci-lint`、`check:i18n` 与 `scripts/check-i18n.test.mjs`、`scripts/p01-weapp-globals.test.mjs`、`vue-tsc`、`eslint --max-warnings 0` 及负例校验、Vitest、小程序/Web/Admin 构建及 `/admin/` 子路径资源前缀检查）；
     - `make check-security`（在完整检出上用 gitleaks 扫描历史和工作目录，用 govulncheck 检查 Go 调用路径，用 `pnpm audit --audit-level=moderate` 检查前端依赖。联网检查独立于 `make check`）；
     - `make test-e2e`（连接真实后端与数据库的 Chromium E2E 测试）。
   - 如果同时在本地维护下游扩展仓，修改公开接口（`backend/pkg/app`、`@stuhelper/client-core`、`@stuhelper/vue-core`、`@stuhelper/admin`）后同步执行下游仓的 `make generate check`，确保未破坏单向依赖。
4. **独立交叉代码审查（按严重程度处理）**
   - 独立审查先读 `git diff` 和 `docs/architecture.md`，从攻击者视角、用户操作死路、代码异味与索引覆盖三个角度检查，再对照设计卡。
   - 在独立上下文中逐行检查架构边界、权限与隐私隔离、HTTP 缓存安全性、异常分支与潜在回归问题，每条意见说清成因与改法。
   - 按严重程度处理，避免重复提出缺乏新证据的意见：
     - **阻塞 / 高危问题**（越权、隐私或缓存泄露、数据损坏、违反已定架构边界、关键安全或核心不变量漏测、对已有成熟开源组件/工具的通用能力重复实现或以 Shell 自行维护复杂状态机）：必须在当前切片修复并重跑第 3 步全套验证清零；
     - **后续里程碑事项**：属于路线图中后续切片范围的能力，归入对应里程碑，不在当前切片超前堆砌临时兼容代码；
     - **低风险细节 / 风格分歧**：允许实现方给出明确依据后保持原状；若来回两轮仍存在争议，直接列出双方理由交由维护者裁决。
   - 交叉复审围绕当前切片设计卡契约与 [architecture.md](architecture.md) 安全威胁模型进行，逐项核查：URI 唯一租户传参（禁用 `X-School-ID`）、`@stuhelper/design-tokens` 单一令牌真源、审核控制面与内容适配器隔离、账号注销墓碑匿名化生命周期与最小权限；涉及移动端或跨语言改动时，追加核查受保护媒体与 `no-store` 清理、Open-Core 单向边界、WebAssembly 异步分包与保守指令集约束、Flutter 渲染回退与阿拉伯语 RTL 兼容、自动检查脚本自身是否被放宽以及文档状态是否误将计划描述为已实现；超出当前切片非目标的提前抽象或风格偏好直接按规则驳回。
5. **本地容器化运行与浏览器走查**
   - 清理临时测试文件，执行 `docker compose build`（验证 Alpine/musl 镜像及 Tailwind CSS v4 等原生构建依赖）与 `docker compose up --build` 启动完整本地环境。
   - 使用演示账号在浏览器中实际走查核心交互、多语言/RTL 布局与视觉细节，并保留简短验收记录。
6. **分支合入与发布确认**
   - 每个切片在独立分支开发，验证通过且工作树干净后合入 `develop`，必要时同步更新架构文档。
   - 推送远端、打版本 Tag、发版以及任何涉及生产环境的操作，均须在执行前获得维护者明确确认。
