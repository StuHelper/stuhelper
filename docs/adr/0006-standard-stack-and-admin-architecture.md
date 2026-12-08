---
type: adr
status: Accepted
updated: 2026-12-09
---

# 0006：统一前后端开源库栈、管理端单包结构、三级缓存与服务端风控

## 背景与设计条件

早期开发中，`stuhelper-sdk-ts` 为了追求无外部依赖，自行编写了运行时参数校验与请求状态代码；`stuhelper-web` 和 `stuhelper-admin` 各自保存了一份后端 `contracts/` 副本，并在业务目录里放了 `src/demo/*` 模拟服务，部分页面还把筛选条件存在 `history.state` 里导致链接无法直接分享。

此外，`stuhelper-admin` 引入的 Vben Admin v5.7.0 多包工程体积超过 4 MiB，混装了 TypeScript 5.9、6、7 三套编译器，而实际页面只用到了其中少量组件；后端部分模块各自写了 SQL 迁移解析器和 Outbox 轮询表，对普通受保护读接口统一返回 `no-store`，并在前端加载了 `disable-devtool`。

## 决策与确认依据

1. **通用功能直接采用成熟开源库**：
   - 网络请求、缓存、参数校验、数据库迁移、SQL 生成、限流、队列、日期处理、UI 交互原语、国际化、监控和测试 Mock，直接采用生态内广泛使用、持续维护的主流开源库；未经负责人书面同意，不再自行编写超过 30 行的通用解析器、缓存淘汰、限流器、DOM 坐标浮层或源码内模拟服务器。
   - 引入外部库需满足四项条件：主流活跃且类型完整；许可证合规并记入[第三方声明](https://github.com/StuHelper/stuhelper/blob/develop/THIRD_PARTY_NOTICES.md)；`stuhelper-sdk-ts` 内的依赖不引用浏览器 DOM 或微信 `wx` 且支持 ESM Tree-shaking；同类功能全工作区只选一种库。
   - **跨端 SDK（`@stuhelper/sdk`）**：提供全模块 OpenAPI 生成类型、`openapi-fetch`、`Valibot`（或编译期校验函数，不打入完整 OpenAPI JSON）、`@tanstack/query-core`、`@yornaath/batshit` 批量合并与 `403 challenge_required` 挂起重放；`dist/` 不入库，前端不存 `contracts/` 副本。
   - **Web 与 Admin 前端栈**：使用 `Vue 3 + TypeScript + Vite + @tanstack/vue-query`（QueryKey 绑定 `(principalId, schoolId)`）、`Pinia`（只存界面状态）、`@vueuse/router`（`?query` 同步）与 `MSW`；Web 保持液态玻璃风格，交互原语用 `reka-ui` 和 `vue-sonner`。
   - **Go 数据层与接口（PG18）**：使用 `pgx/v5`（`pgxpool`）+ `sqlc` + `squirrel`（仅动态筛选，禁拼 SQL）与统一迁移工具（`Atlas` 或 `goose`，带递增版本、SHA256 与 `pg_advisory_lock`）；HTTP 用 `oapi-codegen v2` Strict Server 与 RFC 9457 `ProblemDetails`。
   - **Go 运行设施**：防击穿与限流用 `singleflight`、`expirable LRU` 和 `x/time/rate`；Outbox 复用 `stuhelper-platform` 的 PG18 `UUIDv7` + `FOR UPDATE SKIP LOCKED`（或 `River`）；监控统一接入 `OpenTelemetry Go SDK`（`otelhttp`、`otelpgx`、`Prometheus`）。
2. **简化 `stuhelper-admin` 工程结构并补齐后台管理能力**：
   - 移除未使用的 Vben v5.7.0 多包目录与多版本 TypeScript 混装，改为单包 `Vue 3 + Ant Design Vue + @tanstack/vue-query + AdminShell` 结构。
   - 所有可调业务阈值、配额、保留期与开关移出代码常量，统一放入数据库配置表；管理端围绕首页后端聚合概览、用户详情总览（`/users/:principal`）、双栏全键盘审核台（`J/K/A/R/Space`）与 Schema 驱动的配置中心建设。
3. **采用每次实时鉴权的前后端三级缓存**：
   - **L1（客户端 `TanStack Query`）**：按数据变化频率设置 `staleTime` 与 `keepPreviousData` 实现无闪烁切页；退出登录或切校时立即清空对应缓存。
   - **L2（HTTP `ETag / 304`）**：凭据、实名原值、挑战码和错误响应保留 `no-store`；常规受保护读接口返回 `Cache-Control: private, no-cache` 和基于业务 `revision` 的强 `ETag`，服务端每次先校验会话和权限，内容未变时直接返回 `304 Not Modified`。
   - **L3（服务端防击穿）**：用 `singleflight` + `expirable LRU` + PostgreSQL 18 读投影抵挡突发并发查询。
4. **移除前端 `disable-devtool` 检测脚本**：
   - 前端去掉浏览器开发者工具嗅探代码与依赖补丁；防爬完全依靠服务端 `stuhelper-guard` 的原子配额、风险分、天御 L1~L3 验证码通行证，以及页面上可由后台开关的轻量账号短码水印。

## 备选与取舍

采用主流开源库会增加锁文件中的第三方依赖数量，需要定期通过 Dependabot 跟进安全更新，但能省去大量自研基础代码的维护与排查成本，保证多端类型一致、并发安全和无障碍键盘兼容。

常规受保护读接口改用 `private, no-cache` 加 `ETag` 后，客户端复用缓存前仍会发请求到服务端做实时权限校验，确保撤权或下架立即生效，同时省掉了未变更数据的数据库重复联查和响应体传输。

## 后果与验证

- 各仓库先按本决策统一架构文档、`AGENTS.md`、`.agents/skills/` 与文档检查规则，随后按模块分批推进代码改造，清理管理端多余子包、前端局部 `contracts/` 副本与 `src/demo/*` 目录。
- 接口定义统一按“提供方 OpenAPI → `@stuhelper/sdk` → 各客户端锁定版本安装”流转，由根仓 `oasdiff` 检查跨仓兼容性。

## 关联

- [平台架构](../design/platform-architecture.md)
- [框架运行与应用入口](../design/framework-runtime.md)
- [原生多端设计](../design/native-clients.md)
- [全站访问风控设计](../design/access-guard.md)
- [管理角色与配置操作](../spec/admin-operations.md)
