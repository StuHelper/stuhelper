---
type: development
status: InReview
updated: 2026-12-09
---

# StuHelper 开发路线

## 当前交付

工程检查、模块启停、能力发现以及 Web 与 Admin 已上线运行；跨端 SDK `stuhelper-sdk-ts` 与微信小程序 `stuhelper-miniprogram` 已启动开发，`stuhelper-community` 已建框架仓按阶段建设。前后端开源库选型、管理端单包结构与三级缓存方案见 [ADR-0006](../adr/0006-standard-stack-and-admin-architecture.md)，各版本组件与源码提交见[发行记录](https://github.com/StuHelper/stuhelper/releases)。

| 范围 | 当前交付与验收 |
| --- | --- |
| 工程与模块 | 仓库边界、版本号、OpenAPI 接口和模块依赖均由自动化脚本校验；各仓库独立测试，联合发布通过锁文件记录具体提交 |
| 账号与社区 | 独立 Casdoor SSO、学生认证、课程目录、评课、资料、收藏与通知已上线；真实账号登录、认证及发布流程由负责人在生产环境验收 |
| 后台与附加业务 | 审核队列、访问风控、存储准入、信息查询、账务与 QQ 绑定按线上配置开放，实际开关与机器人验收见线上运行记录 |
| 身份数据与恢复 | v0.1.31 完成身份与认证表结构迁移，并在隔离 PostgreSQL 中完成生产加密备份恢复校验，遵循 [SSO 兼容规格](../spec/sso-compatibility.md) |

详细实现与测试记录见[框架实施](framework-bootstrap.md)、[后端实施](backend-decisions.md)及[私有 Ops 线上运行记录](https://github.com/StuHelper/stuhelper-ops/blob/develop/docs/development/production-baseline.md)。

## 后续与待确认

- 生产环境真实账号验收项由 Ops 跟踪，包括学生认证、QQ 互联、短信验证码、多设备退出和资料审核下载。
- 服务可用性目标（SLO）、允许的数据丢失窗口（RPO）、故障恢复时间（RTO）和容量上限待压测后确定。
- 业务库与 SSO 日常备份的异地留存演练、备用主机接管、多站点 runner 故障切换按运维排期推进，见[私有 Ops 线上运行记录](https://github.com/StuHelper/stuhelper-ops/blob/develop/docs/development/production-baseline.md)。
- Android、iOS 与 HarmonyOS 原生手机客户端暂缓，预留手机直连教务系统的核验架构；证书签名、应用商店账号与鸿蒙编译环境在启动原生客户端开发时配置。
- 会员定价、奖励发放和正式支付渠道按账务规格与运营安排逐步开放，功能边界见[业务规则与延期事项](business-decisions.md)。
