---
name: joint-release
description: Use when preparing a StuHelper joint version release, verifying annotated component tags, updating workspace.lock.json, or merging develop into main after owner authorization.
---

# 联合版本发布准备

创建版本 tag、推送正式镜像、更新发布锁文件与合并 `main` 均须先取得项目负责人明确授权。

## 操作步骤

1. **确认各组件仓库状态**：核对本次纳入发布的模块与客户端仓库已在 `develop` 通过全部 CI，按负责人授权在对应仓库的 `main` 创建带注释的不可变语义化版本 tag（格式为 `vMAJOR.MINOR.PATCH`）。
2. **核验发布锁文件**：在根仓更新 `workspace.lock.json` 中的 `release` 版本号以及各项目的 `tag` 和 40 位完整 `revision`，确保所有记录的 `dirty` 为 `false`。
3. **执行根仓与组合检查**：运行根仓 `make check` 及跨仓契约与公开应用集成验证，核对 CI 摘要记录的实际检出组合与锁文件一致。
4. **通过 Merge Commit 合入 `main`**：提交 `develop → main` 的 Pull Request，使用 merge commit 保留完整提交历史，合并后按授权创建根仓联合发行 tag。
5. **区分源码发行与线上部署**：根仓只记录源码版本组合；线上环境切槽、配置变更与回退记录在私有 `stuhelper-ops` 仓库独立维护。
