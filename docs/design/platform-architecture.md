---
type: design
status: Accepted
updated: 2026-12-09
---

# 平台架构

## 目标与范围

本文说明 StuHelper 各业务模块的协作方式、数据归属与运行分层。模块启停规则见[模块生命周期规格](../spec/module-lifecycle.md)，开发排期见[开发路线](../development/rewrite-roadmap.md)，功能清单见[业务范围](business-scope.md)，仓库列表见[模块仓库划分](module-repositories.md)。

## 系统边界与总体架构

StuHelper 由独立部署的官方 Casdoor 身份服务、按业务分仓的 Go 后端模块、共享 TypeScript SDK，以及 Web、管理后台和微信小程序客户端组成。公开与私有 Go 业务模块统一编译进私有 `stuhelper-backend`，Casdoor 独立运行，Koishi 机器人按开关独立部署。

后端统一使用 Go 与 PostgreSQL 18，前后端技术选型遵循 [ADR-0006](../adr/0006-standard-stack-and-admin-architecture.md)。文件上传下载通过 `media` 和 `storage` 模块处理，当前接入北航云盘（BHpan），见[通用文件与分布式存储](storage-architecture.md)。

```mermaid
flowchart TB
  CLIENT[Web / Admin / 小程序] --> API[组合 API / 模块能力发现]
  CLIENT -. OIDC .-> SSO[独立官方 SSO]
  API --> CORE[公共业务模块]
  API --> PRIVATE[私有认证与账务模块]
  CORE -. 最小授权接口 .-> PRIVATE
  PRIVATE --> ADAPTER[私有学校适配]
  CORE --> DATA[(各模块自有数据)]
  PRIVATE --> PDATA[(私有模块自有数据)]
  CORE --> EVENTS[业务事件]
  EVENTS --> OPTIONAL[搜索 / 通知]
  AI[AI / Store 等独立应用] -. OIDC .-> SSO
  SSO --> SDB[(SSO 独立数据库)]
```

Casdoor 拥有独立的数据库和运维升级流程；AI、Store 与独立支付站点同样通过标准 OIDC 接入登录，任何业务模块都不直接连 Casdoor 数据库。

## 模块与数据所有权

`catalog` 管理公开学校目录、课程、教师、教师官网资料和本人课表；`verification` 管理学生与教师资格及独立实名；`campus-adapters`（位于 `stuhelper-verification/adapters`）负责高校协议接入。公共目录不保存个人认证材料。

`reviews` 管理课程评价、导师评价、回复、投票和草稿；`favorites` 管理跨类型收藏与收藏夹；教师评分由归属该教师的课程评价汇总计算。校园墙动态与站内实时群聊归 `stuhelper-community` 模块。

`guard` 管理 7 类受保护读取配额、风险分、天御验证码通行证、下载限额和风控案件。`backend` 按 OpenAPI 标注统一挂载 `guard` 中间件，先验登录会话和学校内容准入，再跑 `guard` 判定，最后由业务模块检查对象可见性，见[全站访问风控](../spec/access-guard.md)。

`resources` 管理学习资料、多级目录、版本和下载授权；`billing` 管理积分、Ivory 余额、充值、会员和退款。未启用 `billing` 时免费资料功能独立可用。

`platform` 管理模块生命周期、动作资格配置、管理员角色范围和跨模块操作记录查询。Casdoor 目标组织的有效 `IsAdmin` 是全站管理员身份的唯一来源，细分学校、群与模块权限由 `platform` 授权表维护。

`qq-binding`（位于 `stuhelper-verification/qqbinding`）维护 OneBot 私聊验证码、QQ 互联与官方机器人绑定关系，向群服务和开放平台提供受权查询接口。

## 业务协作与一致性

1. **单向代码分层**：Go 模块内部按 `httpapi/ → 根包（或子域包）Service → postgres/` 单向调用；HTTP 层用 `oapi-codegen v2` Strict Server 和 RFC 9457 `ProblemDetails`，数据层用 `pgx/v5` + `sqlc` + `Atlas`/`goose`；`stuhelper-backend` 只做依赖组装。
2. **Schema 与账号隔离**：每个逻辑模块独占 PostgreSQL 18 schema 和迁移脚本。独立模块仓库使用独立数据库运行账号，合仓内的多个子模块共用该仓运行账号与连接池（审计只读与过期清理使用独立维护账号），禁止跨模块查表或共用 ORM 结构体。
3. **批量合并与三级缓存**：前端字典查询通过 `@stuhelper/sdk` 中的 `@yornaath/batshit` 自动合并为批量请求，管理后台首页使用后端只读聚合接口；常规受保护读接口结合客户端 `TanStack Query`（L1）、实时鉴权后的 `private, no-cache` + 强 `ETag`（L2）以及服务端 `singleflight` + `expirable LRU`（L3）。
4. **同事务 Outbox 与幂等消费**：业务修改、操作审计与待发事件在同一数据库事务提交。跨模块事件发送统一复用 `stuhelper-platform` 的 PostgreSQL 18 `UUIDv7` + `FOR UPDATE SKIP LOCKED` Outbox 实现（或 `River`）；消费端按 event ID 去重并校验业务对象 `revision`，连续重试满 24 小时未成功的事件转入人工重试列表。
5. **分步补偿与文件隔离**：跨模块长流程按步骤持久记录状态并提供失败补偿；上传文件先进入隔离区校验实际类型与哈希，业务审核批准且副本达标后才对外发布引用，未被引用的临时文件由后台定时限量清理。
6. **读投影二次验权**：搜索与热门排行由异步事件更新读投影，接口返回结果前仍须向来源模块核对当前用户的访问权限与内容上下架状态。
7. **会话隔离**：浏览器使用后端 BFF Cookie 会话并校验 CSRF；小程序与后续手机端使用独立的公有客户端授权流程和 Bearer 会话。
8. **真实数据库权限测试**：各模块测试使用真实的受限数据库运行账号，验证正常读写和越界访问其他 schema 被 PostgreSQL 拒绝。

## 运行与监控

各模块统一接入 `OpenTelemetry Go SDK`（`otelhttp`、`otelpgx` 与 `Prometheus` `/metrics`），输出脱敏的结构化日志和追踪链路，区分存活探针 `/healthz` 与就绪探针 `/readyz`，所有后台轮询任务均支持超时取消与优雅停机排空。

数据库备份恢复须定期在隔离环境实测演练，恢复流程不得覆盖切槽后新产生的业务数据。正式 SLO、RPO 与 RTO 指标在压测完成后敲定。

## 仓库结构与发布

每个 Go 业务仓库按需包含 `docs/`、`contracts/`、`httpapi/`、核心 `Service`、`postgres/` 与测试脚本。提供方修改 OpenAPI 后生成服务端代码并同步更新 `@stuhelper/sdk`，Web、管理端与小程序按锁定版本引入 `@stuhelper/sdk`，跨仓版本组合与生产配置由私有 `stuhelper-ops` 维护。

## 上游线路选择

跨进程访问外部或内部上游服务（如 Casdoor、学校同步中继）使用显式配置的有序候选地址列表：优先本机 loopback 或同机内网，其次云私网，最后公网域名。程序不自动扫描网段或猜测地址。

`stuhelper-backend` 内部的 `upstream` 包统一处理线路选择。除本机 loopback 地址外，所有跨机连接一律要求 TLS/mTLS 并校验正式域名的证书（连接私网 IP 时显式指定 `ServerName`）；OIDC `issuer` 固定使用公开 HTTPS 域名。

配置文件中的 `upstream.candidates` 按访问成本从低到高排列 `name` 和 `url`，最多 8 条；`failure_threshold` 默认 3（范围 1–10）。启动时按顺序逐条探测（每条限时 1 秒），选中第一条可用线路后固定使用，运行期间不做定时轮询探测。

当前线路连续出现连接失败、超时或 TLS 握手错误达到阈值时，才向后探测并切换到下一条可用线路；上游返回正常的业务错误码或 HTTP `5xx` 不触发切线。切走后不会自动切回，待下次重启或由运维通过私有 Unix socket 执行 `upstream-routes --reselect` 重选。

自动重试仅限无请求体的 `GET`、`HEAD` 和 `OPTIONS`；`POST` 等写请求遇到网络中断绝不自动重发，统一交由上层按原幂等键或查询接口确认结果。
