---
type: guide
status: Accepted
updated: 2026-12-09
---

# 工具链与依赖维护

## 版本来源

Go、PostgreSQL、Node.js、pnpm、Lefthook、actionlint、Playwright 与共享工程工具包版本维护在 `architecture/toolchains.yaml`。工作区命令同步各仓版本文件、Go 模块、包管理器声明、Playwright、工作流工具引用及 tooling 的 PostgreSQL 安装脚本。

CI 从版本文件读取 Go 与 Node.js。Mani 和 Git 是主机工具，开发者自行安装，CI 直接执行各仓检查命令。

## 常规依赖

各仓以 `.github/dependabot.yml` 声明 GitHub Actions、npm 和 Go 等更新范围。维护规则为每周向 develop 提交，次版本和补丁可归组，主版本单独评估。依赖更新按范围运行单仓和组合检查。

安全更新以 GitHub 的依赖图、Dependabot alerts 和 security updates 设置为准。处理 CVE 时先确认受影响的版本、调用路径和修复版本，再运行受影响阶段的检查。

### Koishi 官方 QQ 适配器

`koishi-plugin-adapter-qq-crack` 使用 npm `latest` 跟进 QQ 接口兼容更新。Koishi 构建仅重新解析该适配器及其依赖，其余依赖按锁文件安装。

承载 Koishi 的节点每日检查版本。新版本按获准的源码组合构建，核对 npm 版本和完整性，并通过 OneBot 验证码、官方 QQ 群归档和单聊静默回放后才切换。构建或回放失败时保留现役并记录告警，切换后未就绪时回退。 [Koishi 更新与故障处理](https://github.com/StuHelper/stuhelper-ops/blob/develop/services/koishi/README.md#每日更新与故障处理)

## 工程工具发行

共享 CLI、action 与 reusable workflow 在 stuhelper-tooling 独立维护，以带注释的 `v<版本>` tag 分发。已发行 tag 不得重新指向其他提交。主架构仓库不再发行工具版本。

工具链升级先修改 `architecture/toolchains.yaml`，执行 `node scripts/workspace.mjs toolchains --write`，再更新受影响的 pnpm 锁文件。工具仓库独立测试通过后按授权创建新版本，消费者更新 Git 依赖、Actions 引用和锁文件。

PostgreSQL 主版本升级需要同时核对 tooling 安装脚本、ops 的 runner 预装包及各部署的数据库镜像。生产数据目录的主版本升级按独立迁移流程执行。

pnpm 锁文件固定实际解析提交。首次更新使用 `pnpm install --no-frozen-lockfile`，日常与 CI 使用 `--frozen-lockfile`。公开工具依赖使用 HTTPS 来源，生成锁文件时设置 `GIT_SSH_COMMAND=false` 可防止意外采用本机 SSH 授权。

各仓通过独立检查后，按变更范围执行契约与应用联调。配套 PR 记录实际测试提交和合并顺序，候选改变后重新验证。工具仓库不携带产品模块、术语或语言清单，产品规则由消费者提供。

共享依赖的覆盖写在消费者的 pnpm 配置中。

## 依赖选型与同层唯一标准

全工作区遵循 [ADR-0006](../adr/0006-standard-stack-and-admin-architecture.md) 确立的“成熟工业标准库优先（Adopt over Build）”与“同层唯一选型（One Standard per Concern）”铁律。凡通用技术基础设施优先采用高星、活跃维护、经生产验证的生态事实标准开源库，严禁各仓手搓通用轮子或引入功能重叠的竞品库。

引入新第三方库前须同步核对四项准入条件：事实标准地位、许可证合规并按规登记至 [第三方声明](https://github.com/StuHelper/stuhelper/blob/develop/THIRD_PARTY_NOTICES.md)、跨端共享层（`stuhelper-sdk-ts`）的宿主无关与 ESM Tree-shaking 边界，以及全工作区同层唯一性。

## 前端脚手架与管理端轻量化

Web 与 `stuhelper-admin` 统一使用单一版本 TypeScript、`Vue 3`、`Vite`、`Vue Router`、`@tanstack/vue-query`、`Pinia`（仅纯本地 UI 状态）、`@vueuse/core`、`@vueuse/router` 与 `MSW`，并通过锁定版本的 `@stuhelper/sdk` 消费全部后端契约。

按 [ADR-0006](../adr/0006-standard-stack-and-admin-architecture.md)，`stuhelper-admin` 决策剥离 Vben Admin v5.7.0 重壳及 TypeScript 5.9/6/7 三编译器混装，收口为单包 `Vue 3 + Ant Design Vue + @tanstack/vue-query + 自研 AdminShell`。

代码重构批次移除遗留壳层前，暂保留原许可证与来源文件以便核对，移除后同步清理对应声明。
