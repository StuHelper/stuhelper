---
type: guide
status: Accepted
updated: 2026-12-05
---

# 开发工作区

## 初始化

主机安装 Git 与 Mani，Node.js、pnpm 和 Go 版本见 `architecture/toolchains.yaml`。在主仓库运行 `make setup`、`mani sync` 和 `mani exec --all "git config --local fetch.prune true"`，再按需要运行 `mani run setup --tags code`。

主检出位于 `workspace/<仓库名>`，任务工作树位于 `workspace/worktrees/<任务>/<仓库名>`。一次性脚本、排查日志、截图和虚拟环境统一放在工作区上层的 `../.stuhelper_local/<任务>/`（权限 `0700`），避免放在 `/tmp` 重启丢失或混入仓库。Mani 登记 25 个配套仓库，职责见[模块仓库](../design/module-repositories.md)。

## 日常操作

```bash
mani run status --all
mani run fetch --all
mani run ff --all
mani run prune --all
mani run setup --tags code
mani run check --tags code
mani run hooks --tags code
```

每次开发先在目标仓库运行 `git fetch origin develop` 刷新 `origin/develop`。使用 `git worktree add -b <分支> <路径> origin/develop` 建立独立工作树，每个工作树指定一名主要写入者。

同一任务持续更新同一 PR，短期分支通过 squash 合入 develop。合入后运行 `git worktree remove` 移除任务工作树并用 `git branch -D` 删除已合并本地分支，根仓与 `workspace/<仓库名>` 主检出长期停在干净的 `develop` 分支。正式发布使用 develop 到 main 的 merge commit，发行 tag、镜像和上线按授权执行。

## 任务工作树清理与归档

复核旧任务时，用当前 `origin/develop`、合并记录和回执确认交付范围。移除工作树前检查暂存区、未跟踪文件和外部引用。仍需交付的改动从当前 develop 建树，按现行接口补回归并走 PR。

私有历史回执和验收材料可归入 `../.stuhelper_local/archived-worktree-notes/`。有旧路径引用时更新回执链接或保留可解析的原入口。确认工作树及本地分支已移除后，使用 `git worktree list` 和 `git worktree prune --dry-run --verbose` 读回登记。

## 联合开发与正式依赖

运行 `node scripts/workspace.mjs go-work`，在本地生成含已检出 Go module 的 `go.work`。候选测试显式设置 `GOWORK=<工作区绝对路径>/go.work`。这个文件不提交。

正式 backend 构建设置 `GOWORK=off`，依赖来自自己的 `go.mod` 和 `go.sum`。platform 保留 `examples/server`，公开 CI 无需 backend 或私有业务源码。

## 联调记录

`node scripts/workspace.mjs snapshot` 显示已检出仓库的实际提交和脏状态。`snapshot --write` 用于写入非发行快照，要求当前检出干净并包含已有快照的每个仓库。发行锁文件通过单独的发行流程维护。

跨仓 PR 在描述中列出依赖 PR、测试提交和合并顺序。应用集成工作流默认使用公开仓库 develop；手动候选输入使用完整提交 SHA。每轮把实际提交写入 CI summary，候选更新后重新执行。

`workspace.lock.json` 固定发行源码组合。发布报告关联组件 tag、提交、制品摘要与检验结果。Ops 另以发行组合或版本槽位记录运行环境所用的制品。
