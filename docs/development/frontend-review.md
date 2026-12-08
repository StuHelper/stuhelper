---
type: development
status: Accepted
updated: 2026-12-09
---

# 前端审查处理

## 当前状态

下表记录 Web 审查缺陷的修复结果及回归测试位置。前端接口客户端统一使用 `@stuhelper/sdk`，本地离线联调与集成测试使用 `MSW`（Mock Service Worker）在网络层拦截请求（见 [ADR-0006](../adr/0006-standard-stack-and-admin-architecture.md)）。后端接入进展见[后端实施](backend-decisions.md)。

## 已修复的缺陷

| 编号 | 问题 | 回归测试 |
| --- | --- | --- |
| F01 | 切换语言丢失未保存评价 | `tests/demo/prototype.spec.mjs` |
| F02 | 认证路由切换保留错误流程 | `tests/e2e/page-state-regressions.spec.mjs` |
| F03、F14 | 课程列表不跟随地址，忽略教师条件 | `tests/demo/prototype.spec.mjs` |
| F04 | 同一教师评分来源不一致 | `src/demo/server.test.ts` |
| F05 | 游客可打开模拟通知 | `tests/demo/prototype.spec.mjs` |
| F06 | 无访问权入口误接投诉 | 代码移除入口，未单独加测试 |
| F07 | 超时不覆盖响应正文 | `src/shared/api/http.test.ts` |
| F08 | 重试成功后未应用结果 | `tests/e2e/page-state-regressions.spec.mjs` |
| F09 | 切换标签丢失草稿输入 | `tests/demo/prototype.spec.mjs` |
| F10 | 切换编辑对象后写入旧对象 | `tests/e2e/page-state-regressions.spec.mjs` |
| F11 | 切换标签丢失未决申请恢复入口 | `tests/e2e/custody.spec.mjs` |
| F12 | 退出登录不清理最近浏览 | `src/shared/session.test.ts` |
| F13 | 动态选项字段绑定错误 | `tests/e2e/page-state-regressions.spec.mjs` |
| F15 | 手机课程详情横向溢出 | `tests/demo/prototype.spec.mjs` |

## 学术页面的部署能力

Web 和 Admin 对受能力开关控制的可选入口配有浏览器回归测试，覆盖菜单隐藏、输入地址直达以及能力发现接口失败时的页面反馈；服务端同时独立检查每次接口请求权限。

Web 课程目录和评价详情按 `catalog.read`、`reviews.read` 控制路由，Admin 审核队列按 `moderation.tasks` 控制路由。[Web #178](https://github.com/StuHelper/stuhelper-web/pull/178) · [Admin #96](https://github.com/StuHelper/stuhelper-admin/pull/96)

两端在 `tests/e2e/capabilities.spec.mjs` 登记 `CAP-01`。能力列表为空时直接访问上述三个页面，客户端提示暂未开放且不再请求对应模块接口。2026-12-05 重跑定向回归，Web 和 Admin 各通过 16 项，覆盖八种语言的桌面和移动视口。

## 已验证与待验证

管理端评课与目录浏览器用例按无障碍名称定位元素，覆盖键盘操作、`Escape` 关闭抽屉、八种语言与阿拉伯语 RTL。正式 Admin v0.1.11 的 `/admin/` 构建通过八语言桌面和移动端检查，覆盖链接直达、刷新恢复、学校权限过滤和存储准入。

v0.1.31 的隔离组合已验证正式客户端的后端会话与管理权限。全量人工视觉复核、屏幕阅读器实机、大文件内存占用及生产真实账号流程待验收。组合记录见[框架实施](framework-bootstrap.md#统一业务组合验收)。
