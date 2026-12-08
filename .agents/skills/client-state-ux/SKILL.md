---
name: client-state-ux
description: Use when building or refactoring frontend or cross-platform client views, TanStack Query state, URL query deep links, DataLoader batching, idempotent mutations, or 403 challenge_required / 429 guard flows.
---

# 客户端状态管理、URL 参数与风控验证交互

适用于 `stuhelper-web`、`stuhelper-admin`、`stuhelper-sdk-ts` 与 `stuhelper-miniprogram`。

## 操作规范

1. **区分服务端数据与本地界面状态**：
   - 后端接口数据统一交给 `@tanstack/vue-query`（底层 `@tanstack/query-core`）管理；`Pinia` 只存纯本地界面偏好（主题、侧栏折叠、未提交草稿等），不在 Pinia 中重复缓存接口返回的数据。
   - **QueryKey 绑定账号与学校**：所有受保护查询的 QueryKey 前两项固定为 `[principalId ?? 'anon', schoolId ?? 'global', domain, ...params]`；用户退出登录、切换账号或切换学校时立即清空对应缓存，防止串数据。
2. **无闪烁切页与详情预填充**：
   - 按数据更新频率设置分层 `staleTime`（目录与配置设长周期、业务列表设中等周期、个人实时状态设短周期）；列表翻页和切换筛选条件开启 `placeholderData: keepPreviousData`，避免页面来回闪白。
   - 从列表页点进详情页时，先调用 `queryClient.setQueryData` 填入列表已有的摘要字段，同时在后台发起带 `If-None-Match` 的详情请求补全完整内容。
3. **批量合并字典查询**：
   - 课程名、教师名、学院标签、用户头像昵称等高频字典查询，统一调用 `@stuhelper/sdk` 中基于 `@yornaath/batshit` 的合并器，把同一事件循环内的多次单条查询合并成一次批量请求。
4. **筛选与标签页写入 URL `?query`**：
   - 列表筛选、搜索词、排序、资料目录路径和详情页当前 Tab 统一通过 `@vueuse/router` 的 `useRouteQuery` 同步到 URL `?query` 参数；输入框高频防抖更新用 `router.replace`，进入下级视图用 `router.push`。
   - 不要把筛选条件藏进 `history.state`；`#hash` 只用于页内标题或单条评价定位。
5. **幂等提交与交互组件**：
   - 发布评价、投票、提交审核、保存配置等可重试写操作统一使用 `useIdempotentMutation`，自动生成并锁定当次提交的 `Idempotency-Key`，请求未返回前锁定提交按钮。
   - `stuhelper-web` 统一使用 `reka-ui`（Tooltip、DatePicker + `@internationalized/date`、Tabs、TagsInput、Dialog、DropdownMenu）与 `vue-sonner`，不要自己手写 DOM 坐标计算浮层和焦点管理。
6. **风控 `403 challenge_required` 挂起重放与 `429` 倒计时**：
   - `@stuhelper/sdk` 收到 `403 challenge_required` 时，暂停当前并发受保护请求队列，只弹出一个对应等级的天御 L1~L3 验证码窗口；验证通过取得通行证后，自动重发刚才挂起的请求。
   - 收到 `429 rate_limited` 时，按响应中的退避秒数显示倒计时，倒计时结束前禁用重复提交并保留用户已填内容。
7. **网络层 Mock 与模块开关**：
   - 本地联调与自动化测试统一使用 `MSW`（Mock Service Worker）在网络层拦截请求，不在 `src/` 业务目录内维护模拟服务器代码。
   - 页面入口按 `/api/v1/system/capabilities` 返回的能力列表控制显隐；后端关闭对应模块时直接隐藏入口或提示未开放，生产构建不得回退到本地假数据。
