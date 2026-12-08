---
type: adr
status: Accepted
updated: 2026-12-09
---

# 0006：全栈行业标准库、管理端轻量化、三级缓存与风控边界

## 背景与设计条件

前期迭代中，部分仓库出现重复造轮子与沉重依赖并存的问题：`stuhelper-sdk-ts` 受限于“零运行时依赖”教条而手搓校验与状态机，Web 与 Admin 分别复制两份 `contracts/` 目录并在源码内维护 `src/demo/*` 假服务器，部分筛选条件藏于 `history.state` 无法深链分享。

同时，`stuhelper-admin` 承载的 Vben Admin v5.7.0 Monorepo 底座体积超过 4 MiB 且引入 TypeScript 5.9、6、7 三套编译器混装，实际业务未使用其绝大多数内建套件；服务端存在手写迁移解析器、重号迁移、复制粘贴 Outbox、一刀切 `Cache-Control: no-store` 以及前端 `disable-devtool` 嗅探补丁等反模式。

## 决策与确认依据

1. **确立“成熟工业标准库优先（Adopt over Build）”并废除“零运行时依赖”教条**：
   - 通用基础设施一律采用生态内高星、活跃维护、经生产验证的行业事实标准开源库，未经负责人书面豁免禁止手写超过 30 行的通用解析器、缓存淘汰/锁调度、限流器、原生 DOM 坐标浮层或山寨 Mock 服务器。
   - 引入第三方库须满足事实标准、许可证登记（[第三方声明](https://github.com/StuHelper/stuhelper/blob/develop/THIRD_PARTY_NOTICES.md)）、跨端宿主无关与 Tree-shaking 边界以及同层唯一选型（One Standard per Concern）。
   - **跨端 SDK**：`@stuhelper/sdk` 宿主无关且支持 ESM Tree-shaking，承载 OpenAPI 类型、`openapi-fetch`、`Valibot`（不塞完整 OpenAPI JSON）、`query-core`、`batshit` 与 `403 challenge_required` 挂起重放，禁提交 `dist/`，废止双份 `contracts/`。
   - **Vue 双端**：统一用 `@tanstack/vue-query`（QueryKey 绑定 `(principalId, schoolId)`）、`Pinia`（仅本地 UI）、`@vueuse/router`（`?query` 深链）与 `MSW`；Web 保留 Apple Liquid Glass 与 5 维 SVG，原语收口至 `reka-ui` 与 `vue-sonner`。
   - **Go 数据与契约（PG18）**：统一用 `pgx/v5`（`pgxpool`）+ `sqlc` + `squirrel`（仅动态筛选，严禁拼接 SQL）与标准迁移工具（`Atlas`/`goose`，递增版本号、SHA256 与 `pg_advisory_lock`）；HTTP 用 `oapi-codegen v2` Strict Server 与 `ProblemDetails`。
   - **Go 运行设施**：缓存与限流用 `singleflight` + `expirable LRU` 与 `x/time/rate`；Outbox 复用 `platform` PG18 `UUIDv7` + `SKIP LOCKED`（或 `River`）；观测接入 `OpenTelemetry Go SDK`（`otelhttp`、`otelpgx`、`Prometheus`），废除私有 `DiagnosticHook`。
2. **剥离 `stuhelper-admin` 的 Vben 5 重壳并升级全景运营架构**：
   - 移除未使用的 Vben v5.7.0 Monorepo 子包（`packages/@core`、`packages/effects`、`internal/*`、`vendor/VBEN-UPSTREAM.md`）与多 TS 编译器混装，收口为轻量化单包 `Vue 3 + Ant Design Vue + @tanstack/vue-query + 自研 AdminShell`。
   - 确立全系统“业务参数零硬编码”铁律，管理端围绕后端聚合态势大盘、User 360° 全景检视台（`/users/:principal`）、主从双栏全键盘流审核工作台与 Schema-Driven 统一配置中心组织。
3. **确立实时鉴权前置的前后端三级缓存联动**：
   - **L1（客户端 `TanStack Query`）**：分层 `staleTime` 实现零闪烁切页与并发去重；退登或切校原子清空作用域缓存。
   - **L2（HTTP `ETag / 304`）**：敏感凭据、实名原值与挑战码保留 `no-store`；常规受保护读接口返回 `Cache-Control: private, no-cache` + 基于 `revision` 的强 `ETag`，实时鉴权通过后比对 `If-None-Match` 短路返回 `304`。
   - **L3（服务端防击穿）**：`singleflight` + `expirable LRU` + PG18 投影保护高并发热点读取不穿透数据库。
4. **废除前端 `disable-devtool` 嗅探补丁**：
   - 移除内容页开发者工具检测与压缩包补丁，全站防爬安全边界完全立足服务端 `stuhelper-guard` 原子配额、风险分、天御 L1~L3 挑战通行证与页面动态可控的轻量账号短码水印。

## 备选与取舍

继续维持“零运行时依赖”或保留 Vben 5 Monorepo 会持续放大维护成本、编译分裂与隐蔽边界缺陷。采用行业标准库会引入受控锁文件依赖，但换来类型安全、内存安全、无障碍兼容与长期升级确定性。

对常规受保护读接口改用 `private, no-cache` 与强 `ETag` 后，仍强制服务端每次实时鉴权，避免缓存绕过权限，同时在内容未变时消除大表 Join 与重复 JSON 传输。

## 后果与验证

- 全工作区按本决策先完成文档、`AGENTS.md`、`.agents/skills/` 与检查器基线统一，随后分批次在各代码仓执行重构迁移并清理遗留 Vben 许可声明、局部 `contracts/` 快照与 `src/demo/*` 假服务器。
- 跨仓契约检查收敛到提供方 OpenAPI → `@stuhelper/sdk` 单一出口，客户端通过锁定版本消费并由 `oasdiff` 校验兼容性。

## 关联

- [平台架构](../design/platform-architecture.md)
- [框架运行与应用入口](../design/framework-runtime.md)
- [原生多端设计](../design/native-clients.md)
- [全站访问风控设计](../design/access-guard.md)
- [管理角色与配置操作](../spec/admin-operations.md)
