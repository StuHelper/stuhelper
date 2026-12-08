---
type: development
status: InReview
updated: 2026-12-09
---

# StuHelper 开发路线

## 当前交付

工程基础、模块启停、能力发现及 Web 与 Admin 已随正式组合交付；`stuhelper-sdk-ts` 与微信小程序 `stuhelper-miniprogram` 已启动实施，`stuhelper-community` 已建框架仓按阶段推进。全栈标准库、Admin 轻量化与三级缓存基线见 [ADR-0006](../adr/0006-standard-stack-and-admin-architecture.md)，组件和源码提交见[发行记录](https://github.com/StuHelper/stuhelper/releases)。

| 范围 | 当前交付与验收 |
| --- | --- |
| 工程与模块 | 仓库边界、版本、契约和组件依赖已有可检查的登记。各仓独立检查，正式组合固定版本并通过应用集成 |
| 账号与社区 | 独立 SSO、认证、课程、评课、资料、收藏与通知已接入生产。真实账号的认证、会话及写入流程由负责人在生产核验 |
| 后台与附加业务 | 审核、存储准入、信息查询、账务与 QQ 集成按部署启用。各操作的启用状态及真实机器人验收见私有生产基线 |
| 身份数据与恢复 | v0.1.31 完成身份与认证结构迁移，并在隔离 PostgreSQL 恢复生产加密备份。身份数据的保留、映射和回退遵循 [SSO 兼容规格](../spec/sso-compatibility.md) |

组件实现、隔离组合与生产验收见[框架实施](framework-bootstrap.md)、[后端实施](backend-decisions.md)及[私有 Ops 生产基线](https://github.com/StuHelper/stuhelper-ops/blob/develop/docs/development/production-baseline.md)。

## 后续与待确认

- 生产账号的核验项目由 Ops 维护，包含真实学生认证、QQ 互联、手机号短信、会话范围和资料审核下载。后台及客户端的后续实现记录在相应主题。
- SLO、可接受数据丢失时间、恢复时间和容量目标仍待业务规模及压力基准证据。
- 业务库与 SSO 日常备份的异地留存与恢复、备用服务器接管、吉林和北京 runner 接单及故障切换延后。运维范围见[私有 Ops 生产基线](https://github.com/StuHelper/stuhelper-ops/blob/develop/docs/development/production-baseline.md)。
- Android、iOS 与 HarmonyOS 原生客户端继续延期并规划端侧直连教务核验（`stuhelper-sdk-ts` 与 `stuhelper-miniprogram` 已启动实施，`stuhelper-community` 已建框架仓按阶段推进）。签名、商店账号与 HarmonyOS 工具链在启动对应原生端开发时验证。
- 会员、价格、奖励和真实支付继续按账务规格及运营配置安排。业务边界见[业务规则与延期事项](business-decisions.md)。
