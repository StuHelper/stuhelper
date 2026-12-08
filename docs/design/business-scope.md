---
type: design
status: Accepted
updated: 2026-12-09
---

# 项目定位与业务范围

## 项目定位

StuHelper 提供校园信息查询、课程评价、学习资料共享与学生资格认证。下表列出已确认的业务范围，各部署按能力配置提供入口。

## 已确认的业务

| 主题 | 用户需要完成的事情 | 行为规则 |
| --- | --- | --- |
| 课程、教师与评价 | 查课程、历次开课、任课教师、教师开课列表和评价；贡献与讨论评课 | [课程与评价](../spec/academic-content.md) |
| 学生认证与实名认证 | 证明学生资格，查看认证结果；按支持的方法完成可选实名认证 | [学生与实名](../spec/student-verification.md) |
| 资料共享 | 查找、上传、更新学习资料，按访问条件下载，申请下架 | [资料共享](../spec/resource-sharing.md) |
| 个人中心 | 查看个人资料、各项认证、账号绑定和本人贡献 | [个人中心](../spec/personal-center.md) |
| 通知中心 | 获知互动、认证与管理处理结果，查看和处理未读通知 | [通知](../spec/notifications.md) |
| 我的课程与课表 | 查看本人课程、教师、上课时间和地点 | [我的课程](../spec/my-courses.md) |
| QQ 绑定与入群认证 | 关联 QQ，按群要求完成认证并查看入群进度 | [QQ 与群管理](../spec/qq-group-services.md) |
| 群管理 | 管理群名片、提醒、黑名单与资格失效后的群成员处理 | [QQ 与群管理](../spec/qq-group-services.md) |
| 第三方开放平台 | 开发者申请接入，用户选择向应用授权哪些业务信息 | [开放平台](../spec/open-platform.md) |
| 存储贡献 | 自愿贡献云盘容量，查看占用、续期、暂停或退出 | [存储贡献](../spec/storage-contribution.md) |
| 内容运营 | 审核内容、处理举报和作者申请，隐藏或恢复内容并反馈结果 | [内容管理](../spec/content-management.md) |
| 目录与教务维护 | 维护课程和教师资料，查看教务导入来源、任务与结果 | [目录维护](../spec/catalog-operations.md) |
| 内容发现 | 查看热门课程、热门教师、评价趋势和我的投票 | [发现与统计](../spec/discovery-and-statistics.md) |
| 信息查询 | 从学号、姓名或 QQ 关联查看用户的全站业务记录 | [信息查询](../spec/information-query.md) |
| 娱乐功能 | 使用和管理骰子、自助禁言等机器人命令 | [娱乐功能](../spec/bot-entertainment.md) |

Web 与 stuhelper-admin 已交付，`stuhelper-sdk-ts` 与微信小程序 `stuhelper-miniprogram` 已启动实施，`stuhelper-community` 已建框架仓按阶段推进。独立官方 Casdoor SSO 负责登录，AI、Store 等消费方独立接入。参见[独立 SSO](independent-sso.md)。

生产组合已启用 QQ 管理与互联，群服务、机器人、开放平台及本人课表保持关闭。实际开关、运行版本和真实账号验收由[私有 Ops 生产基线](https://github.com/StuHelper/stuhelper-ops/blob/develop/docs/development/production-baseline.md)维护。

机器人相关菜单统一分为群聊管理、信息查询和娱乐功能。群聊管理包含关键词、防复读、防撤回与 AI 举报分析。信息查询由管理后台提供完整入口，机器人能力按权限配置。

## 贯穿业务的概念

登录账号、学生资格、实名认证、手机号绑定和 QQ 绑定是不同的用户状态。个人中心集中展示这些状态，课程发布、群准入与资料访问分别使用自己已经确认的条件。通过某一学校的学生认证，不自动意味着完成所有认证方式。

普通认证长期有效，校友和有效期内的临时新生均享有评课与资料基础资格。群是否接纳这些身份按群规则单独判断。

课程、教师、开课和资料通过明确的对象标识关联。用户从课表进入某门课后，可以继续找到对应教师、历年评价和学习资料；从个人中心可以回到自己发布、收藏或尚未完成的内容。

资料下载默认要求内容准入。受限资料另需当前访问权，管理员可在获授权的管理范围内下载。动作资格与内容准入见[资格配置](../spec/action-eligibility.md)，会员和逐用户授权见[资料规格](../spec/resource-sharing.md)。

## 品牌、延期范围与非目标

产品使用 StuHelper 名称和纸飞机品牌资产。各客户端使用已核对的品牌源文件及导出物，规范见[品牌与 Logo 设计规范](brand-logo-system.md)。

贡献榜、存储贡献奖励与 Android、iOS、HarmonyOS 原生客户端延期；社交模块 `stuhelper-community` 已建框架仓按阶段推进。参见[存储贡献规格](../spec/storage-contribution.md)、[社交说明](../spec/social-content.md)和[原生多端设计](native-clients.md)。

继续定位为校园信息平台，不建设作业、实验、提交批改或教学成绩申诉系统，也不向学校系统执行选课、退课、排课、调课或成绩修改。个人课表更正仅影响本人的展示记录。

## 确认边界

各业务规格维护权限、保留期、公开行为与可配置参数。跨业务的延期事项和实施覆盖见[业务当前规则与延期事项](../development/business-decisions.md)。
