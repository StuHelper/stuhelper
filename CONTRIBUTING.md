# 贡献指南

欢迎参与 StuHelper 开发。本文按顺序说明模型要求、环境搭建、目录与分支用法、编码规范以及提交 PR 的步骤。完整工程约定见 [AGENTS.md](AGENTS.md)。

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
| `.agents/skills/` | 仓库自带的操作指南（跨仓改接口、数据库迁移、后台配置参数、前端状态管理、联合发版），供开发者和 AI 工具按需查阅 |
| `.tools/`、`test-results/`、`playwright-report/` | 本地二进制检查工具与测试输出目录，已加入忽略列表，不提交 |
| `../.stuhelper_local/<任务>/` | 仓库外的本地工作目录（建议设 `0700` 权限），放一次性脚本、排查日志、截图、虚拟环境和回执，避免放进 `/tmp` 重启丢失或混进仓库 |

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

### 优先使用成熟开源库

- **通用功能直接调库**：协议通信、客户端与服务端缓存、参数校验、数据库迁移与 SQL 代码生成、限流、事务队列、日期时区、UI 基础交互组件、国际化、加解密、压缩包解析、HTML 安全过滤、监控和网络层 Mock，直接选用生态内广泛使用、持续维护的成熟开源库。
- **不重复造轮子**：未经项目负责人书面同意，不要在任何仓库自行编写超过 30 行的通用解析器、自定义缓存淘汰或并发锁、限流器、DOM 坐标计算浮层，也不要在业务源码内维护本地模拟服务器。
- **选型与许可要求**：优先选择官方、基金会或细分领域主流开源库（类型完备、安全更新及时），并将第三方许可证登记到 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
- **运行环境与同类唯一**：跨端共享包 `stuhelper-sdk-ts` 引入的依赖不得直接引用浏览器 DOM 或微信 `wx` 全局对象，且须支持 ESM Tree-shaking；同一类问题在全工作区只用同一种库，不混装多个同类库。

### 模块隔离、接口与前后端规范

- **模块互不越界**：新增模块或调整依赖先改 [architecture/modules.yaml](architecture/modules.yaml)，写明数据归属、公开接口、事件和启停影响。每个模块只读写自己的 PostgreSQL 18 schema 并使用受限数据库账号，禁止跨模块直接查表或导入其他模块的内部包。
- **Go 目录分层**：模块内按 `httpapi/ → 模块根包（或子域包）Service → postgres/` 单向调用，业务接口和逻辑放在根包或子域包，HTTP 路由与参数转换放在 `httpapi/`，PostgreSQL `sqlc` 查询放在 `postgres/`；私有 `stuhelper-backend` 只做模块组装。
- **接口通过 `@stuhelper/sdk` 分发**：HTTP 接口变动先改提供方 OpenAPI，重新生成 `oapi-codegen` 服务端代码并更新 `@stuhelper/sdk`（步骤见 [contract-sync](.agents/skills/contract-sync/SKILL.md)），禁止手改生成文件。正式 Go 构建与检查统一设置 `GOWORK=off`。
- **实时鉴权与三级缓存**：服务端对查询、导出和下载实时检查权限，依赖故障直接拒绝；常规受保护读接口返回 `Cache-Control: private, no-cache` 和强 `ETag`，配合客户端 `TanStack Query` 与服务端 `singleflight` + `expirable LRU`。
- **业务参数后台可调**：可调业务阈值、配额、保留期和开关统一接入管理后台配置中心（见 [dynamic-policy](.agents/skills/dynamic-policy/SKILL.md)），不要在代码中写死常量。
- **事务与客户端状态**：本地业务写入、操作审计和 Outbox 事件放在同一事务提交（见 [module-persistence](.agents/skills/module-persistence/SKILL.md)），可重试写接口保证幂等；前端列表筛选、排序和详情页标签页统一同步到 URL `?query` 参数（见 [client-state-ux](.agents/skills/client-state-ux/SKILL.md)）。
- **多语言与品牌图标**：前端与小程序新增文案覆盖八种语言并支持阿拉伯语 RTL 布局，`.vue`、`.ts` 与 `.wxml` 不得直接写未走词典的中文文案。修改主站图标只编辑 [assets/logo/hxb.svg](assets/logo/hxb.svg) 与 [assets/logo/wordmark.svg](assets/logo/wordmark.svg)，再用 `assets/generate_icons.py` 导出校验。

## 5. 测试、文档、PR 与发布

- **先补测试再交代码**：修 Bug 或改业务规则时，先写能复现或覆盖边界的测试，并在模块清单的 `scenario_tests` 绑定测试函数名。
- **同步更新文档**：文档分 `design`（架构设计）、`spec`（功能规则）、`development`（开发记录）、`guide`（操作手册）、`adr`（架构决策）五类，写法见 [文档约定](docs/authoring.md)。改文档时用平实直白的中文，同步更新 `updated` 日期、目录表和 `mkdocs.yml` 导航，每段不超过 350 个可见字符。
- **暂存与提交 PR**：用具体路径 `git add <文件>` 暂存，不用 `git add .`。推送前运行 `make check`；跨仓改动在 PR 里写清依赖的 PR、合并顺序和测试用的提交哈希。提交与 squash 标题格式为 `type(scope): 简述`。
- **CI 调度边界**：公开 Linux 检查和 GHCR 镜像使用 GitHub 托管 runner，私有作业使用 `stuhelper-arc` 组（见 [CI 规格](docs/spec/ci-runners.md)）；Casdoor 直接使用官方镜像。
- **版本发布**：正式发版通过 `develop → main` PR 执行 merge commit，使用不可修改的语义化版本 tag（如 `v0.1.36`），由 [workspace.lock.json](workspace.lock.json) 记录组件组合；打 tag、发镜像和生产操作均须项目负责人授权。

## 6. 安全、社区准则与开源协议

请勿在公开仓库、Issue、PR、测试夹具、日志或截图中带入真实密码、密钥、Cookie、Token、学校核验细节、原始学籍、支付数据或数据库备份。发现安全或隐私漏洞请按 [安全策略](SECURITY.md) 私密报告，切勿公开披露。

参与讨论和代码审查请遵守 [行为准则](CODE_OF_CONDUCT.md)。本项目代码与文档采用 [AGPL-3.0-only](LICENSE) 许可，外部组件来源与许可证声明见 [第三方声明](THIRD_PARTY_NOTICES.md)。
