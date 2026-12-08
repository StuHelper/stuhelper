---
type: design
status: Accepted
updated: 2026-12-09
---

# 项目定位与业务范围

## 项目定位

StuHelper 提供高校校园信息查询、课程评价、学习资料共享与学生身份核验。下表列出已确认的业务功能，具体部署按能力配置开放对应入口。

## 已确认的业务

| 主题 | 用户需要完成的事情 | 行为规则 |
| --- | --- | --- |
| 课程、教师与评价 | 查课程、历次开课、任课教师、教师开课列表和评价；发表与讨论评课 | [课程与评价](../spec/academic-content.md) |
| 学生认证与实名认证 | 完成学生资格认证，查看审核进度；按需完成独立实名认证 | [学生与实名](../spec/student-verification.md) |
| 资料共享 | 查找、上传、更新学习资料，按访问条件下载，申请下架 | [资料共享](../spec/resource-sharing.md) |
| 个人中心 | 查看个人资料、各项认证、账号绑定和本人发布内容 | [个人中心](../spec/personal-center.md) |
| 通知中心 | 查看回复互动、认证审核与管理处理通知 | [通知](../spec/notifications.md) |
| 我的课程与课表 | 查看本人课程、任课教师、上课时间和地点 | [我的课程](../spec/my-courses.md) |
| QQ 绑定与入群认证 | 绑定 QQ，按群要求校验资格并查看入群状态 | [QQ 与群管理](../spec/qq-group-services.md) |
| 群管理 | 管理群名片、提醒、黑名单与资格到期后的群成员处理 | [QQ 与群管理](../spec/qq-group-services.md) |
| 第三方开放平台 | 开发者申请接入，用户逐项选择向第三方应用授权的信息范围 | [开放平台](../spec/open-platform.md) |
| 存储贡献 | 自愿提供云盘空间，查看占用、续期、暂停或退出 | [存储贡献](../spec/storage-contribution.md) |
| 内容运营 | 审核待发内容、处理举报和作者申请、隐藏或恢复内容 | [内容管理](../spec/content-management.md) |
| 目录与教务维护 | 维护课程和教师档案，查看教务导入任务与采集结果 | [目录维护](../spec/catalog-operations.md) |
| 内容发现 | 查看热门课程、热门教师、评价统计和本人投票 | [发现与统计](../spec/discovery-and-statistics.md) |
| 信息查询 | 按学号、手机号、姓名或 QQ 查找关联用户的全站业务记录 | [信息查询](../spec/information-query.md) |
| 娱乐功能 | 使用和管理骰子、自助禁言等群机器人命令 | [娱乐功能](../spec/bot-entertainment.md) |

Web 与 `stuhelper-admin` 已上线，`stuhelper-sdk-ts` 与微信小程序 `stuhelper-miniprogram` 已启动开发，`stuhelper-community` 已建框架仓按阶段建设。官方 Casdoor SSO 独立负责统一登录，AI、Store 等外部系统通过 OIDC 接入，见[独立 SSO](independent-sso.md)。

线上环境已开启 QQ 绑定管理与 QQ 互联，群服务、机器人、开放平台及本人课表保持关闭。当前线上开关、运行版本和真实账号验收记录见[私有 Ops 线上运行记录](https://github.com/StuHelper/stuhelper-ops/blob/develop/docs/development/production-baseline.md)。

机器人相关菜单分为群聊管理、信息查询和娱乐功能三块。群聊管理包含关键词提醒、防复读、撤回留档与举报摘要；完整信息查询入口放在管理后台，机器人渠道按单独权限控制。

## 贯穿业务的概念

登录账号、学生资格、独立实名、手机号绑定和 QQ 绑定彼此独立。个人中心统一展示这些状态，发布评课、申请入群与下载资料各自按后台配置的动作资格检查，不会因为通过了某校学生认证就自动视同已完成实名或绑定。

普通学生认证在读期间有效，已认证校友和有效期内的临时新生同样具备评课与基础资料访问资格；具体 QQ 群是否接纳校友或新生由该群规则单独设置。

资料下载默认要求具备学校内容准入；受限资料还需检查该用户的资料访问权，管理员仅在获授的管理范围内可查看审核原件。详见[资格配置](../spec/action-eligibility.md)与[资料规格](../spec/resource-sharing.md)。

## 品牌、分期范围与非目标

全端统一使用 StuHelper 名称与纸飞机品牌源文件，图标规范见[品牌与 Logo 设计规范](brand-logo-system.md)。

社交模块 `stuhelper-community` 按阶段开发校园墙动态与站内实时群聊；贡献排行榜、存储贡献奖励、关注私信以及 Android、iOS、HarmonyOS 原生手机客户端暂缓。参见[存储贡献规格](../spec/storage-contribution.md)、[社交与内容治理](../spec/social-content.md)和[原生多端设计](native-clients.md)。

平台定位为校园信息与社区服务，不做作业提交批改或成绩申诉系统，也不向学校教务系统发起选课、退课、调课或改分写操作。用户在个人课表里的手动修改只影响自己看到的课表。

## 确认边界

各模块的详细权限、数据保留期、对外接口与后台可调参数在对应 `docs/spec/` 文档维护。跨模块的分期安排见[业务规则与延期事项](../development/business-decisions.md)。
