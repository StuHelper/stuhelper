---
type: design
status: Accepted
updated: 2026-12-09
---

# 平台架构

## 目标与范围

平台架构定义校园业务模块的协作方式、数据归属和服务拆分条件。模块的启停和扩展行为由[模块生命周期规格](../spec/module-lifecycle.md)定义，实施阶段见[重写计划](../development/rewrite-roadmap.md)。

完整业务见[业务范围](business-scope.md)。模块、仓库和数据归属以[多仓库设计](module-repositories.md)及机器可读清单为准。

## 系统边界与总体架构

StuHelper 采用独立身份服务、按模块分仓的业务系统、Web、管理端、共享 TS SDK 与微信小程序。公开和私有业务模块共同编译进私有 backend，各自维护数据访问权限与接口版本。Casdoor 独立运行，Koishi 按机器人能力开关部署。

后端以 Go 与 PostgreSQL 18 为唯一基线，全栈遵循[行业标准库优先与管理端架构决策](../adr/0006-standard-stack-and-admin-architecture.md)。文件通过 media 和 storage 交付，当前接入 BHpan。各组件依赖由工具链清单和锁文件固定。参见[通用文件与分布式存储](storage-architecture.md)。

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

SSO 可以独立登录、启动、更新和恢复。AI、Store 与现有 Payment 保留原有职责，身份使用 OIDC 接入。OIDC 是应用使用统一登录的协议，业务模块不访问 SSO 数据库。

## 模块与数据所有权

catalog 管理公共学校目录、课程、教师和课表，verification 管理学生资格与实名，campus-adapters 管理学校接入。三者通过接口协作，公共学校目录不保存认证材料或学校核验实现。

reviews 管理课程评价、导师评论及其回复、投票和草稿。favorites 管理收藏和收藏夹。教师评分由课程评价派生。校园墙动态与站内实时群聊归 `stuhelper-community` 模块，已建框架仓按阶段推进。

guard 管理内容访问额度、风险分、下载配额和复核案。backend 按 OpenAPI 标注统一挂载 guard，身份和内容准入先于风控判定，业务模块继续判定对象权限。 [全站访问风控](../spec/access-guard.md)

resources 管理资料、版本、访问与交付。billing 管理货币、交易及其产生的权益凭据。资料可以在未安装 billing 时提供免费能力，涉及收费的功能只有在所需能力可用时启用。

platform 管理模块能力、动作资格配置与授权范围，并提供接收事实输入的公共规则求值接口。各业务模块的 Service 获取当前配置和所需事实，完成最终业务判断。Casdoor 目标组织的有效 `IsAdmin` 仍为全局管理员身份的权威来源，学校与业务范围通过业务授权记录管理。不能把普通 provider roles 当成管理授权，也不能由某个插件绕过服务端权限检查。

qq-binding 拥有QQ 号码及 QQ 互联身份、验证码、OAuth 状态、审计和 outbox。Koishi 插件通过受权接口提交私聊验证码，开放平台和群服务通过公开接口读取当前整体状态。

## 业务协作与一致性

1. Go 模块按 `httpapi/ → 根包（或子域包）Service → postgres/` 单向分层：领域接口与 Service 放根包或子域包，HTTP 采用 `oapi-codegen v2` Strict Server 与 `ProblemDetails`，数据层采用 PG18 `pgx/v5` + `sqlc` + `Atlas`/`goose`；`backend` 仅做组装。
2. 每个逻辑模块拥有自己的 PostgreSQL 18 schema 与标准迁移脚本。独立模块仓独占运行账号，高内聚合仓子模块共享本仓运行账号与连接池（审计与清理走独立维护账号）。SSO 独立管理数据库。跨模块不共享 ORM 实体，不直接跨库查询。
3. 同步调用走公开接口；前端高频字典经 `@yornaath/batshit` 微批合并，管理端大盘使用后端轻量聚合端点。常规读接口执行 L1（`TanStack Query`）+ L2（鉴权前置 `private, no-cache` + 强 `ETag`）+ L3（`singleflight` + `expirable LRU`）。
4. 业务写入、操作审计和 outbox 在同一事务提交。跨模块 Outbox 统一复用 `stuhelper-platform` 基于 PG18 原生 `UUIDv7` + `FOR UPDATE SKIP LOCKED` 的标准实现（或 `River`），禁止业务仓复制粘贴 Outbox SQL。接收方按 event ID 去重并核对 `revision`，持续失败的事件进入人工处理队列。
5. 如果多个模块的操作必须一起成功或失败，设计明确的协调事务。允许分步完成的流程则记录进度，并为失败步骤设计补偿操作。文件先上传到隔离区，确认业务引用后发布，未被引用的文件由有处理上限的后台任务清理。
6. 搜索、计数和信息流由业务数据生成，可以有明确的短暂延迟。返回结果时仍要检查当前权限、屏蔽关系和下架状态，及时移除不可见内容。
7. Web BFF 是供浏览器使用的后端，可保存 OIDC 会话并组合页面数据。课程和审核规则继续由业务模块执行。移动端 API 单独定义公有客户端的认证方式。
8. 各模块独立测试。检查覆盖跨模块实现包导入、契约兼容、模块元信息和架构清单。数据库模块使用实际运行身份验证本模块访问与跨模块拒绝。

## 运行与质量

业务模块可以在 backend 的 API 与 worker 中运行，也可以按实际需要注册为独立服务。每个模块拥有健康检查、配置验证、任务停止与排空流程。安装方式不改变数据所有权。worker 是处理后台任务的进程，Outbox 是与业务写入同事务保存的待发送事件。

运行质量包括结构化脱敏日志、请求追踪、分别检查存活与就绪、可取消任务、有容量上限的队列，以及重复请求不重复产生业务结果的幂等 API。数据库恢复需要实际演练，恢复不得覆盖切换后已经完成的新写入。

服务质量目标 SLO、可接受数据丢失时间 RPO 和恢复时间 RTO，在业务优先级与基准测试明确后确定。

## 仓库内结构与发布

每个业务模块仓库按需包含 `docs/`、`contracts/`、`httpapi/`、根包或子域 Service、`postgres/` 与模块检查。提供方 OpenAPI 生成服务端代码并同步至 `@stuhelper/sdk` 单一契约出口，各端锁定版本消费。跨仓库版本组合和生产配置由私有部署仓库维护。

Web、Admin 与微信小程序分仓，统一通过 `@stuhelper/sdk` 共享协议与客户端内核；Android、iOS 与 HarmonyOS 原生端延期并规划端侧直连教务核验架构。SSO 运维工具与候选检查由私有 ops 仓库维护。

## 实施状态与后续设计

应用运行方式见[框架运行与应用入口](framework-runtime.md)，实际接入、验证和待办见[框架工作记录](../development/framework-bootstrap.md)。是否引入 OpenFGA 待具体授权用例验证。

模块边界遵循[多仓库决策](../adr/0004-modular-multi-repository.md)。

## 上游线路选择

跨进程上游使用显式配置的有序候选：本机 loopback 或同机网络优先，其次云私网，最后公网域名。程序不扫描网络、不猜测地址。新增上游登记正式身份、候选名称、地址和故障阈值，并提供不携带凭据的身份探测。

backend 的共享内部 upstream 包负责选择与传输，Casdoor 是第一个使用者。同进程模块继续通过函数和公开服务接口调用，不为线路选择引入额外网络层。

每条 HTTPS 线路都验证正式域名的 TLS 证书，连接私网 IP 时仍使用正式域名作为 ServerName。明文 HTTP 仅接受 loopback IP，跨主机私网和 Docker 地址必须使用 TLS 或 mTLS。OIDC issuer 固定为公开 HTTPS 身份。

配置示例为 upstream.candidates 数组，每项包含 name、url。顺序代表成本；failure_threshold 默认 3，可设为 1–10。最多八条候选，拒绝重复名称、地址、嵌入凭据、路径、查询参数和不安全明文地址。

启动时逐条探测，每条最多一秒，选中最靠前的可用线路后固定使用。运行期间没有周期探测。当前线路连续出现连接、超时或 TLS 错误达到阈值时，检查后续候选并切换；上游业务错误和 HTTP 5xx 不触发切换。

切走后不自动切回。下次重启重新从首条选择，运维也可通过私有 Unix socket 执行 upstream-routes --reselect。普通 upstream-routes 查询当前线路、选择结果、连续失败数和原因，不产生上游请求。

自动重试仅用于没有请求体的 GET、HEAD 和 OPTIONS。POST 等写入不自动重放，即使传输失败也交由业务流程查询结果后处理。选择日志只含候选名称和固定原因，不记录凭据或请求载荷。

学校同步中继与普通上游统一遵循“配置候选、按成本排序、验证远端身份、失败后向后尝试、不周期探测”。学校同步以整批为单位切换并保留旧完整副本；普通 HTTP 上游按请求语义决定能否重试。
