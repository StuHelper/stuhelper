---
type: spec
status: Accepted
updated: 2026-12-09
---

# 社区评价读取限制

社区评价列表、详情、评分统计、摘要以及受保护的教师评价读取统一归入 `review.read` 风控类别。每次请求先由服务端实时校验登录会话、学校内容准入和 `guard` 配额风险，通过后再由 `reviews` 模块核对学校范围、评价可见状态和对象权限；`GET` 与 `HEAD` 执行相同检查。

鉴权通过的正常评价读响应返回 `Cache-Control: private, no-cache` 和基于业务 `revision` 的强 `ETag`，客户端带 `If-None-Match` 命中时直接返回 `304 Not Modified`；各类错误响应、`403 challenge_required` 以及返回本人风控案件状态的接口固定使用 `Cache-Control: no-store`。

`guard` 模块统一管理跨实例读取配额、风险分、天御验证码通行证、暂停读取、复核案件与用户申诉，具体规则与验收场景见[全站访问风控规格](access-guard.md)。本人已发评价管理、草稿读写、发布新评价和点赞回复分别走各自的动作资格与归属权限。

Web 与小程序通过 `@stuhelper/sdk` 查询本人风控案件状态并提交申诉，遇到 `403 challenge_required` 时自动暂停并发请求、完成天御验证并重发原请求；遇到临时禁读时按用户当前时区展示恢复时间。管理后台的 `/moderation/reading-cases` 调用 `guard` 案件管理接口，在案件右侧同步展示该账号近 24 小时请求速率曲线与风险分明细。

评价接口响应保留 `X-Review-Text-Encoding: v1` 传输编码，页面评价卡片叠加可由后台配置开关的当前读者短账号标识水印，前端不运行浏览器开发者工具检测脚本；解码渲染后的评价正文保持正常阅读体验，详见[课程、教师与评价](academic-content.md)。
