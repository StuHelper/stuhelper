---
type: spec
status: Accepted
updated: 2026-12-09
---

# 社区评价读取限制

社区评价列表、详情、统计、摘要及受保护的教师评价读取使用 `review.read` 类别。服务端先实时核验当前会话、内容准入与 Guard 判定，Reviews 再核对学校范围、评价可见性和对象权限。GET 与 HEAD 共用规则。

鉴权通过后的常规评价读接口采用 `Cache-Control: private, no-cache` 与基于业务 `revision` 的强 `ETag`，命中 `If-None-Match` 时短路返回 `304 Not Modified`；错误响应、`403 challenge_required` 及含敏感个人状态的接口返回 `Cache-Control: no-store`。

`guard` 管理跨实例额度、风险分、天御挑战通行证、禁读、案件和申诉。[全站访问风控规格](access-guard.md)定义挑战挂起重放、`429` 倒计时恢复、后台风控指挥台、证据保留与验收场景。本人评价和草稿管理、评价发布与互动使用各自的动作资格与对象权限。

Web 与小程序通过 `@stuhelper/sdk` 从 Guard 读取本人状态、申诉入口和回执，遇到 `403 challenge_required` 时自动挂起队列完成验证重放。临时禁读展示用户时区内的解除时间，到期后重新读取。Admin 的 `/moderation/reading-cases` 复用 Guard 案件接口，并在复核侧栏提供 24 小时速率波形与账号风险画像。

评价网络响应的正文编码（`X-Review-Text-Encoding: v1`）与可由后台动态开关的轻量账号短码水印继续由评价功能维护，前端不再启用 `disable-devtool` 浏览器检测。已渲染的评价正文保留正常文本可读性。[课程、教师与评价](academic-content.md)
