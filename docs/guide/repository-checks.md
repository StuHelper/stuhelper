---
type: guide
status: Accepted
updated: 2026-12-12
---

# 仓库检查与文档预览

## 检查入口

先运行 `make setup` 按锁文件安装依赖，再运行 `make check`。根仓会检查模块依赖清单、规格归属、工具链版本、Markdown 格式、目录索引、站内与跨仓链接以及 GitHub 工作流；各代码子仓各自执行单测、数据库集成测试、类型检查与构建。

公共检查器来自 [stuhelper-tooling](https://github.com/StuHelper/stuhelper-tooling)，按明确的版本 tag 安装。正式 Go 检查统一带 `GOWORK=off`。本机安装与工具链清单一致的 `actionlint` 后，可在根仓执行：

```bash
mkdir -p .tools/bin
GOBIN="$PWD/.tools/bin" go install github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
export PATH="$PWD/.tools/bin:$PATH"
make setup
make check
```

`.tools/` 目录已被 Git 忽略。检查命令只调用环境内已装好的工具，缺失时直接报错退出，不会在检查中途联网下载。

## CI 缓存与浏览器检查

CI runner 分工与缓存规则见 [CI 指南](ci-runners.md)。

纯文档改动照常运行仓库、语法与文档检查；Web 和 Admin 仓库仅修改 `docs/**/*.md`、`README.md` 或 `CONTRIBUTING.md` 时可跳过耗时的 Chromium 浏览器测试，涉及代码或配置变动时完整执行浏览器回归。

## 本地 Git Hooks

每个仓库运行 `pnpm exec lefthook install`（或 `make hooks`）挂载提交前检查。若旧克隆曾设置过 `core.hooksPath=.githooks`，先运行 `git config --local --unset core.hooksPath` 再安装 Lefthook。

`pre-commit` 会对暂存区快照检查敏感文件名与私钥头、脚本执行位、JSON/YAML 语法、文档规则及多语言词典（前端与小程序仓库还会对暂存代码跑 ESLint），不改动未暂存文件。根仓暂存了 `architecture/*`、`mani.yaml`、`scripts/*` 或 `workspace.lock.json` 时，还会自动跑架构清单和脚本单测。

CI 运行时设置 `LEFTHOOK=0`，直接调用 `make check` 执行全量检查。

## 跨仓与契约检查

`scripts/architecture.mjs` 校验模块、应用和运维清单的依赖关系与规格文件归属；`scripts/workspace.mjs` 核对 `mani.yaml` 公私标签、各仓工具链版本、接口契约来源提交与场景测试映射。

检出相关子仓并装好依赖后，可按需运行：

```bash
mani run check --tags code
node scripts/workspace.mjs toolchains
make setup-contracts
node scripts/workspace.mjs contracts
```

接口变更遵循“提供方修改 OpenAPI → 生成服务端 `oapi-codegen` 代码 → 更新 `@stuhelper/sdk` → 客户端升级锁定版本”的流程。工作区检查脚本核对提供方完整 40 位提交 SHA、文件 SHA-256 摘要与 `oasdiff` 兼容性，同时静态扫描 Web/Admin（`.vue`/`.ts`）与微信小程序（`.wxml`/`.ts`）的八语言词条完整性及未翻译硬编码文本。

当本地子仓缺少声明的历史提交时，检查脚本会按完整 SHA 从提供方 `origin` 补取对应的 Git 对象，不切换当前工作分支。`make setup-contracts` 会下载固定版本的 `oasdiff` 并校验 SHA-256。

公开组合工作流按本次检出的公开仓库传入 `--scope`。省略该参数会校验全部仓库。按八种语言运行的 Playwright 用例可在标题末尾写 `(${locale})`，在 `module.json` 登记基础用例名。

## 隔离业务验收

交付前，在含私有 Backend 的完整工作区运行 `make check-business`。准备好 PostgreSQL 18、Chromium 和各仓锁定的依赖，保持 Backend、Catalog、SDK、Web、Admin 和小程序检出干净。命令先核对工程工具、三端 SDK 锁文件和跨仓契约，再构建 Backend、Web 和 Admin，使用临时数据库、合成账号和隔离的外部协议服务执行浏览器操作。

验收目录默认位于工作区上层的 `../.stuhelper_local/business-<时间戳>/`，可用 `STUHELPER_BUSINESS_EVIDENCE` 指定本次输出目录。`result.json` 保存各项操作及三仓源码提交。脚本核对验收前后仓库状态、后端二进制中的提交和 Catalog 版本及校验和，全部通过后生成 `verified.json`，记录 SDK 依赖、构建版本、后端二进制、两端入口文件和业务回执的 SHA-256 摘要。真实账号验收另行授权。

## 文档站点预览

本机安装 `uv` 后运行 `make docs`，会使用固定版本的 `mkdocs==1.6.1`、`mkdocs-material==9.8.1` 和 `mkdocs-mermaid-zoom==0.1.0` 以 `--strict` 模式启动本地预览。CI 直接通过 `stuhelper-check docs` 与 `scripts/docs.mjs` 校验全部文档规则，无需在 CI 中安装 Python 文档站依赖。
