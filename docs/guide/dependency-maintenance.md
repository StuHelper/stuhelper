---
type: guide
status: Accepted
updated: 2026-12-09
---

# 工具链与依赖维护

## 版本来源

Go、PostgreSQL、Node.js、pnpm、Lefthook、actionlint、Playwright 与共享工程工具包的版本统一写在 `architecture/toolchains.yaml`。

运行 `node scripts/workspace.mjs toolchains --write` 可同步各仓库的 `.go-version`、`.node-version`、`go.mod`、`package.json`、工作流工具版本与 PostgreSQL 安装脚本。

CI 从各仓版本文件读取 Go 与 Node.js 版本。Mani 和 Git 由开发者在本机自行安装，CI 直接在各仓库目录执行检查命令。

## 常规依赖更新

各仓库通过 `.github/dependabot.yml` 配置 GitHub Actions、npm 和 Go 依赖每周向 `develop` 提 PR：兼容的次版本与补丁可合并分组，主版本大升级单独评估并跑完单仓及跨仓联调检查。

安全漏洞通过 GitHub 依赖图与 Dependabot alerts 跟踪；修复 CVE 时先核实受影响版本、实际调用路径和修复版本号，更新锁文件后跑通完整测试。

### Koishi 官方 QQ 适配器

`koishi-plugin-adapter-qq-crack` 跟踪 npm `latest` 以适配上游协议变动。构建 Koishi 镜像时只重新解析该适配器及其子依赖，其余包严格按锁文件安装。

运行 Koishi 的节点每天自动检查更新：新版本构建并通过 OneBot 私聊验证码、官方 QQ 群归档和单聊静默回放测试后才切换生效；构建或回放失败则保留现运行版本并告警，详见 [Koishi 更新与故障处理](https://github.com/StuHelper/stuhelper-ops/blob/develop/services/koishi/README.md#每日更新与故障处理)。

## 工程工具包发布

跨仓检查器 CLI、共享 Actions 与工作流在 `stuhelper-tooling` 独立维护，通过带注释的 `v<版本>` tag 发布（需负责人授权，已发布的 tag 不可更改指向）。

升级工程工具包时：先在 `stuhelper-tooling` 合入改动、更新 `package.json` 版本号并在 `main` 打新 tag；随后修改根仓 `architecture/toolchains.yaml`，运行 `node scripts/workspace.mjs toolchains --write` 同步各仓依赖声明与工作流 tag。

同步后在更新了依赖的仓库执行 `pnpm install --no-frozen-lockfile` 刷新 `pnpm-lock.yaml`（日常与 CI 固定用 `--frozen-lockfile`）。生成锁文件时可加上 `GIT_SSH_COMMAND=false`，确保写入公开 HTTPS 地址。

PostgreSQL 主版本升级需同步核对 `stuhelper-tooling` 安装脚本、`stuhelper-ops` 自建 runner 预装软件源和线上数据库容器镜像，生产库按独立迁移演练流程升级。

## 第三方开源库选型要求

项目遵循 [ADR-0006](../adr/0006-standard-stack-and-admin-architecture.md) 的选型原则：通用技术需求直接选用生态内广泛使用、持续维护的成熟开源库，不在业务仓自行重写通用基础组件，同时全工作区对同一类功能只保留同一种库，避免多套同类库并存。

新增第三方库前核对四件事：属于该领域主流活跃方案且类型完备；许可证兼容并按需记入[第三方声明](https://github.com/StuHelper/stuhelper/blob/develop/THIRD_PARTY_NOTICES.md)；放入 `stuhelper-sdk-ts` 的依赖不引用浏览器 DOM 或微信 `wx` 且支持 ESM Tree-shaking；与现有其他仓库的同类选型保持一致。

## 前端与管理端依赖栈

Web 与 `stuhelper-admin` 统一使用同一版本的 TypeScript、`Vue 3`、`Vite`、`Vue Router`、`@tanstack/vue-query`、`Pinia`（只存本地界面状态）、`@vueuse/core`、`@vueuse/router` 与 `MSW`，并通过锁定版本的 `@stuhelper/sdk` 调用全部后端接口。

Web 基础交互组件统一使用 `reka-ui` 和 `vue-sonner`；`stuhelper-admin` 采用单包 `Vue 3 + Ant Design Vue + @tanstack/vue-query + AdminShell` 结构（见 [ADR-0006](../adr/0006-standard-stack-and-admin-architecture.md)）。
