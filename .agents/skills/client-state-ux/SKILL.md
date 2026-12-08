---
name: client-state-ux
description: Use when building or refactoring frontend or cross-platform client views, TanStack Query state, URL query deep links, DataLoader batching, idempotent mutations, or 403 challenge_required / 429 guard flows.
---

# 客户端状态管理、URL 深链与风控交互规范

面向 `stuhelper-web`、`stuhelper-admin`、`stuhelper-sdk-ts` 与 `stuhelper-miniprogram` 的统一客户端架构实施指南，禁止手写 SWR 缓存、禁止用 `history.state` 隐藏筛选条件、禁止在生产源码中保留本地 Mock 假服务器。

## 核心规则

1. **服务端状态与本地 UI 状态严格分离**：
   - 服务端数据统一交由 `@tanstack/vue-query`（底层 `@tanstack/query-core`）管理；`Pinia` 仅保存纯本地 UI 偏好（主题、侧栏折叠、临时草稿编辑态等），不得在 Pinia 中重复缓存接口列表或详情。
   - **QueryKey 作用域隔离铁律**：所有受保护查询的 QueryKey 顶层必须绑定当前主体与学校上下文 `[principalId ?? 'anon', schoolId ?? 'global', domain, ...params]`；用户退登、切换账号或切换学校作用域时原子清空/失效对应缓存，杜绝跨账号串数据。
2. **分层 `staleTime`、零闪烁切页与预注水**：
   - 按数据变动频次配置分层 `staleTime`（静态目录/配置长周期、列表中等周期、实时个人状态短周期），列表分页与筛选切换启用 `placeholderData: keepPreviousData`，消除切页与浏览器后退骨架屏闪烁。
   - 列表页跳转详情页时，先用已有摘要数据执行 Cache Seeding（`queryClient.setQueryData`）预注水，再由后台按 `ETag / If-None-Match` 协商补全完整字段。
3. **微批合并终结 N+1 请求**：
   - 课程名、教师名、学院标签、头像摘要等批量字典查询，统一经 `@stuhelper/sdk` 中基于 `@yornaath/batshit` 的 DataLoader 微批合并器在单帧时间窗内合并为单次批量请求，禁止组件循环各自发散碎 `lookup` 请求。
4. **URL `?query` 深链同步**：
   - 列表筛选、搜索词、排序、资料目录路径与详情页 Tab 统一通过 `@vueuse/router`（`useRouteQuery`）同步到规范化 URL `?query` 参数；高频输入防抖后调用 `router.replace`，层级钻取或切换主体视图调用 `router.push`。
   - 严禁使用 `history.state` 存储过滤条件；`#hash` 仅保留给页内段落或单条评价锚点定位。
5. **幂等写操作与无头交互原语**：
   - 所有可重试提交（发布评价、投票、提交审核、修改配置）统一封装 `useIdempotentMutation`，自动生成并锁定本次提交的 `Idempotency-Key`、提供防双击提交锁与一致的错误提示。
   - `stuhelper-web` 交互浮层与控件统一使用 `reka-ui`（Tooltip、DatePicker + `@internationalized/date`、Tabs、TagsInput、Dialog、DropdownMenu）与 `vue-sonner`，严禁手写 DOM 坐标浮层与焦点陷阱。
6. **风控 `403 challenge_required` 挂起重放与 `429` 恢复**：
   - `@stuhelper/sdk` 拦截层捕获 `403 challenge_required` 后，挂起当前并发请求队列并唤起天御 L1~L3 验证码（同一时刻仅弹出一个挑战实例）；校验通过换取 Guard 通行证后，自动无感重放原队列请求。
   - 捕获 `429 rate_limited` 时，读取响应退避秒数展示精确倒计时，倒计时结束前禁用重复提交，结束后恢复操作。
7. **测试 Mock 与多端能力门禁**：
   - 开发预览与集成测试统一通过 `MSW`（Mock Service Worker）在网络层拦截，禁止在业务源码中维护 `src/demo/*` 内存假服务器。
   - 客户端页面与入口严格以服务端 `capabilities` 返回为准，后端未启用对应模块时隐藏或展示未开通提示，绝不在生产构建中用本地假数据兜底。
