---
type: design
status: Accepted
updated: 2026-12-09
---

# 课程、教师与内容关系

## 目标与范围

学生需要从一门课程找到历次开课、授课教师、评价和学习资料，也需要从教师反查开课列表。社交动态可以引用这些对象。具体规则见[课程与评价](../spec/academic-content.md)、[资料共享](../spec/resource-sharing.md)和[社交与内容治理](../spec/social-content.md)。

## 核心概念与关联

`Course` 是学校内可长期识别的课程。`TermCourse` 是这门课程在某学期的开课（`Course + Term`），同一课程与学期组合只对应一个对象。`TeachingClass` 表示该学期开课下的教学班，各班通过 `TeachingAssignment` 关联教师，支持多人合授和同一教师跨学期授课。

```mermaid
erDiagram
  School ||--o{ Department : contains
  School ||--o{ Course : owns
  School ||--o{ Term : defines
  Course ||--o{ TermCourse : offered_as
  Term ||--o{ TermCourse : schedules
  TermCourse ||--o{ TeachingClass : contains
  TeachingClass ||--o{ TeachingAssignment : has
  Teacher ||--o{ TeachingAssignment : teaches
  Course ||--o{ CourseReview : receives
  TermCourse |o--o{ CourseReview : contextualizes
  TeachingClass |o--o{ CourseReview : contextualizes
  Teacher ||--o{ MentorReview : receives
  Course ||--o{ Resource : has
  Resource ||--o{ ResourceVersion : versions
  User ||--o{ CourseReview : writes
  User ||--o{ MentorReview : writes
  User ||--o{ Resource : contributes
  User ||--o{ Post : publishes
  Post ||--o{ ContentReference : references
```

上图表达业务概念之间的关联，各模块在数据库中仍然各自建表并通过公开接口通信。图中的 `Post` 和 `ContentReference` 属于 `stuhelper-community` 模块。

同一课程在秋季开设两个教学班时，`catalog` 建立一个 `TermCourse` 和两个 `TeachingClass`，分别保存任课教师。合授通过多条授课关系表达，下一学期建立新的开课记录。

课程列表以长期课程为单位，不展示学期，筛选和排序条件写入 URL `?query` 参数。课程主页固定提供「课程评价 · 教师对比 · 课程资料」三个标签页，汇总带学期的评价、同课多教师评分对比表、考核方式标签分布和本课资料列表。教务开课和教学班作为选课状态与授课关系的来源对象保存。

教师主页固定提供「授课评价 · 导师评价 · 主讲课程」三个标签页，展示授课记录、归属该教师的评价统计和导师评价。课程或教学班信息缺失时显示未知值，已发布的评价保留发布时的归属记录。

## 内容发现与发布流程

用户按学校、开课学院、课程类别和教师查找课程，从课程进入评价和资料，也能从教师查看其开课列表。缺失的课程字段明确标为“未提供”，避免把未知学分或年份误读为真实数值。

通过内容准入的用户可以阅读评价全文。发表课程评价默认要求有效校园资格和已绑定手机号。本人学校数据认证有效且有选课记录时，优先从本人任课记录选择教师，其余情况按该学期公开任课关系列出候选项。课程评价使用五个维度的文字和表情评分，导师评价提供可编辑的六段推荐模板。

资料上传要求作者标明原创或转载；转载需填写来源说明或选择来源未知。作品许可、资料是否公开、具体用户能否下载分别判断：平台获得作品展示许可不代表所有用户都可免费下载，用户购买下载权也不附带对外商业使用授权。

## 关联入口

[我的课程与课表](../spec/my-courses.md)可跳入对应课程和教师；[个人中心](../spec/personal-center.md)汇总本人评课、收藏、草稿与上传资料；[通知中心](../spec/notifications.md)推送回复、内容处理和申请结果。社交动态引用的目标下架或无权限时，界面展示占位提示，不泄露原内容。

## 取舍与业务边界

教师档案与登录账号分开维护，未入驻的教师也可先导入档案和开课信息。教师综合评分由归属该教师的课程评价计算得出。

评价默认匿名，作者也可以选择用平台昵称和头像署名。首次发布五分钟内支持删除和撤回重编，撤回草稿保留 24 小时；根评价删除或草稿过期时同步清理整条讨论并隐藏外部入口。详细规则见[评价规格](../spec/academic-content.md)。

社交模块 `stuhelper-community` 按阶段建设校园墙动态与站内实时群聊；QQ 群管理继续保留。完整功能边界见[业务范围](business-scope.md)。
