# 贡献指南

欢迎参与 StuHelper 开发。本文按顺序介绍模型要求、环境搭建、目录与分支用法、代码规范及提交 PR 的步骤。完整工程约定见 [AGENTS.md](AGENTS.md)。

## 1. 允许使用的 AI 模型

**本仓库只允许能力不低于 gpt-6-astra、gpt-6.2-astra、gpt-6.2-sol、gemini-4-carbon、claude-opus-5-5、claude-fable-5-2 的模型开发和提交 PR。**

StuHelper 工作区下的所有模块仓库执行同一要求。请勿使用低于上述水平的模型编写代码、测试、数据库迁移或文档。

## 2. 准备环境与拉取代码

项目按业务模块拆成多个仓库，由根仓通过 [Mani](mani.yaml) 统一管理。开始前请按 [architecture/toolchains.yaml](architecture/toolchains.yaml) 在本机安装对应版本的 Git、Mani、Go、Node.js、pnpm 和 actionlint（本地预览文档站时按需安装 uv）。

```bash
# 1. 安装根仓依赖、启用提交前自动检查并跑通根仓校验
make setup
make hooks
make check

# 2. 克隆全部模块仓库，开启远端清理并安装各代码仓依赖
mani sync
mani exec --all "git config --local fetch.prune true"
mani run setup --tags code
mani run hooks --tags code
mani run check --tags code
```

日常开工前，运行以下命令拉取远端更新、清理失效分支记录，并将干净的主目录快进到最新 `origin/develop`：

```bash
mani sync && mani run fetch --all && mani run ff --all && mani run prune --all
```

## 3. 目录分工与工作树用法

请按固定位置存放代码、工作树和临时文件，保持仓库干净：

| 位置 | 用途与规则 |
| --- | --- |
| 根仓与 `workspace/<仓库名>` | 各仓库主目录，平时固定停在干净的 `develop` 分支，不直接在里面改业务代码 |
| `workspace/worktrees/<任务>/<仓库名>` | 开发任务的工作树目录；不要在工作区外另行克隆本项目仓库 |
| `.agents/skills/` | 仓库自带的操作指南（跨仓改接口、数据库迁移、动态策略、客户端状态交互、联合发版），供开发者和 AI 工具按需查阅 |
| `.tools/`、`test-results/`、`playwright-report/` | 本地二进制检查工具与测试输出目录，已加入忽略列表，不提交 |
| `../.stuhelper_local/<任务>/` | 仓库外的本地持久化工作目录（建议设 `0700` 权限），专门放一次性脚本、排查日志、截图、虚拟环境和回执，避免放进 `/tmp` 重启丢失或混进仓库 |

开始新任务时，先刷新目标仓库的 `origin/develop`，再建独立工作树和短期分支：

```bash
mkdir -p -m 0700 ../.stuhelper_local/<任务>
git -C workspace/<仓库名> fetch origin --prune
git -C workspace/<仓库名> worktree add -b <type>/<topic> ../worktrees/<任务>/<仓库名> origin/develop
```

每个工作树由一人（或单个代理任务）主写，不要改动别人的在途工作树。PR squash 合入 `develop` 后，随手清理本地工作树和短期分支：

```bash
git -C workspace/<仓库名> worktree remove workspace/worktrees/<任务>/<仓库名>
git -C workspace/<仓库名> branch -D <type>/<topic>
```

## 4. 模块边界与编码要求

### 依赖选型与禁止重复造轮子（Adopt over Build）

- **行业标准库优先**：协议通信、缓存防击穿、Schema/参数校验、数据库迁移与 SQL 代码生成、限流熔断、事务队列、日期时区、无头 UI 原语、国际化复数与 AST 检查、加密哈希、压缩包解析、HTML 安全清洗（XSS）、可观测性及测试 Mock，一律优先选用该生态高星、活跃维护、经生产验证的行业事实标准开源库。
- **严禁手搓通用轮子**：未经项目负责人书面豁免，禁止在任何仓库手写超过 30 行的通用解析器、自定义缓存淘汰/锁调度、自定义限流器、原生 DOM 坐标计算浮层或山寨版测试 Mock 服务器。
- **准入标准（事实与许可）**：优先选择官方/基金会或细分领域头部事实标准库（活跃维护、安全响应及时、TypeScript/Go 类型完备），并按规将许可证登记至 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
- **准入标准（边界与唯一）**：跨端共享层 `stuhelper-sdk-ts` 引入的库须宿主无关（不耦合 DOM 或微信 `wx`）且支持 ESM Tree-shaking；全工作区同一技术领域只保留唯一一套标准库（One Standard per Concern），禁止竞品混装。

### 架构边界、接口与状态约束

- **模块互不越界**：新增模块或调整依赖先改 [architecture/modules.yaml](architecture/modules.yaml)，写明数据归属、公开接口、事件和启停影响。每个模块只读写自己的 PostgreSQL schema 并使用受限运行账号，禁止跨模块直接查表、共用 ORM 实体或导入其他模块的内部包。
- **Go 目录与职责分层**：模块内按 `httpapi/ → 模块根包（或子域包）Service → postgres/` 单向调用，领域接口与业务规则放在根包或子域包，HTTP 严格契约适配留在 `httpapi/`，PostgreSQL 18 `sqlc` 与持久化留在 `postgres/`。私有 `stuhelper-backend` 只负责模块组装与宿主适配，不承载具体业务规则。
- **先改接口再经统一 SDK 分发**：HTTP 接口变动先改提供方 OpenAPI，重新生成 `oapi-codegen` Strict Server 与 `@stuhelper/sdk` 单一契约客户端（操作细则见 [contract-sync](.agents/skills/contract-sync/SKILL.md)），禁止手改生成文件，不在 Web 与 Admin 重复复制 `contracts/` 快照。正式 Go 构建与检查一律设置 `GOWORK=off`。
- **实时鉴权与三级缓存**：服务端对查询、导出和下载实时检查权限，故障直接拒绝；常规受保护读接口使用 `Cache-Control: private, no-cache` + 强 `ETag`，配合 `TanStack Query` 与服务端 `singleflight` + `expirable LRU`。
- **业务参数零硬编码**：所有可调业务阈值、配额、保留期与开关接入管理端统一配置中心（见 [dynamic-policy](.agents/skills/dynamic-policy/SKILL.md)），禁止在源码中硬编码。
- **事务一致性与客户端交互**：本地业务写入、操作审计和标准 Outbox 在同一事务提交（细则见 [module-persistence](.agents/skills/module-persistence/SKILL.md)），可重试写接口保证幂等。前端与跨端列表筛选、排序、Tab 统一同步至 URL `?query` 深链并遵循 [client-state-ux](.agents/skills/client-state-ux/SKILL.md)。
- **多语言与品牌图标**：前端与小程序新增文案覆盖八种语言并支持阿拉伯语 RTL 布局，`.vue`、`.ts` 与 `.wxml` 均不得出现硬编码裸中文。修改主站图标只编辑 [assets/logo/hxb.svg](assets/logo/hxb.svg) 与 [assets/logo/wordmark.svg](assets/logo/wordmark.svg)，再用 `assets/generate_icons.py` 导出和检查。

## 5. 测试、文档、PR 与发布

- **先补测试再交代码**：修 Bug 或改业务规则时，先写能复现或覆盖边界的测试，并在模块清单的 `scenario_tests` 绑定测试函数名。
- **同步更新文档**：文档分 `design`（架构设计）、`spec`（功能规则）、`development`（实施进度）、`guide`（操作手册）、`adr`（重要决策）五类，维护要求见 [文档约定](docs/authoring.md)。改文档时同步更新 `updated` 日期、目录表和 `mkdocs.yml` 导航，每段不超过 350 个可见字符。
- **暂存与提交 PR**：用具体路径 `git add <文件>` 暂存，不用 `git add .`。推送前运行 `make check`；跨仓改动在 PR 里写清依赖的 PR、合并顺序和测试用的提交哈希。提交与 squash 标题格式为 `type(scope): 简述`。
- **CI 调度边界**：公开 Linux 检查和 GHCR 镜像使用 GitHub 托管 runner，私有作业使用 `stuhelper-arc` 组（见 [CI 规格](docs/spec/ci-runners.md)）；Casdoor 直接使用官方镜像。
- **版本发布**：正式发版通过 `develop → main` PR 执行 merge commit，使用不可修改的语义化版本 tag（如 `v0.1.36`），由 [workspace.lock.json](workspace.lock.json) 记录组件组合；打 tag、发镜像和生产操作均须项目负责人授权。

## 6. 安全、社区准则与开源协议

请勿在公开仓库、Issue、PR、测试夹具、日志或截图中带入真实密码、密钥、Cookie、Token、学校核验细节、原始学籍、支付数据或数据库备份。发现安全或隐私漏洞请按 [安全策略](SECURITY.md) 私密报告，切勿公开披露。

参与讨论和代码审查请遵守 [行为准则](CODE_OF_CONDUCT.md)。本项目代码与文档采用 [AGPL-3.0-only](LICENSE) 许可，外部组件来源与许可证声明见 [第三方声明](THIRD_PARTY_NOTICES.md)。
