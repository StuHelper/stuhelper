---
type: spec
status: Accepted
updated: 2026-12-04
---

# 社区评价读取限制

社区评价列表、详情、统计、摘要及受保护的教师评价读取使用 `review.read` 类别。用户先通过当前会话和内容准入。Reviews 再核对学校范围、评价可见性和对象权限。GET 与 HEAD 共用规则，响应使用 `Cache-Control: no-store`。

`guard` 管理跨实例额度、风险分、禁读、案件和申诉。[全站访问风控规格](access-guard.md)定义规则模式、错误、证据保留与验收场景。本人评价和草稿管理、评价发布与互动使用各自的动作资格与对象权限。

Web 从 Guard 读取本人状态、申诉入口和回执。临时禁读展示用户时区内的解除时间，到期后重新读取。Admin 的 `/moderation/reading-cases` 使用 Guard 的案件权限与接口。

评价网络响应的正文编码与卡片水印继续由评价功能维护。已渲染的评价正文保留文本搜索和复制能力。 [课程、教师与评价](academic-content.md)
