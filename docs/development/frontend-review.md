---
type: development
status: Accepted
updated: 2026-12-09
---

# 前端审查处理

## 当前状态

下表记录 Web 审查缺陷的修复结果及回归位置。按 [ADR-0006](../adr/0006-standard-stack-and-admin-architecture.md)，前端契约统一收敛至 `@stuhelper/sdk`，离线开发原型与集成测试统一迁移至 `MSW`（Mock Service Worker），取代源码内遗留的 `src/demo/*` 内存假服务器。当前后端接入见[后端实施](backend-decisions.md)。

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

Web 和 Admin 对已接入能力判断的可选入口有浏览器回归，覆盖菜单隐藏、直接访问和能力发现失败后的页面行为。服务端仍须对业务请求执行授权。

Web 课程目录和评价详情按 `catalog.read`、`reviews.read` 控制路由，Admin 审核队列按 `moderation.tasks` 控制路由。 [Web #178](https://github.com/StuHelper/stuhelper-web/pull/178) · [Admin #96](https://github.com/StuHelper/stuhelper-admin/pull/96)

两端在 `tests/e2e/capabilities.spec.mjs` 登记 CAP-01。空能力列表下直接访问上述三个页面时，客户端显示暂不可用且不请求对应模块。2026-12-05 重跑定向回归，Web 和 Admin 各通过 16 项，覆盖八语言的桌面和移动视口。

## 已验证与待验证

管理端评课与目录浏览器用例使用可访问名称定位，覆盖键盘选择、Escape 关闭抽屉、八语言与 RTL。正式 Admin v0.1.11 的 `/admin/` 变体通过八语言桌面和移动端检查，覆盖深链接、刷新、学校权限范围和存储准入。

v0.1.31 的隔离组合已验证正式客户端的后端会话与管理权限。全量人工视觉复核、屏幕阅读器实机、大文件内存基准及生产真实账号流程待验收。组合记录见[框架实施](framework-bootstrap.md#统一业务组合验收)。
