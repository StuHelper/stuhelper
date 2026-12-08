---
type: design
status: Accepted
updated: 2026-12-09
---

# 按模块划分仓库

## 划分原则

项目按业务领域拆分仓库。每个逻辑模块独立维护代码、PostgreSQL schema、OpenAPI 接口和版本号，模块之间只通过公开接口或 Outbox 事件通信。

仓库边界与部署进程解耦：公开和私有业务 Go 模块既可以一起静态编译进私有 `stuhelper-backend` 单体二进制，也可以按需拆成独立进程运行。Casdoor 独立部署；开启群机器人时，Koishi 作为独立进程通过受权 HTTP 接口接入。公开仓库的 CI 检查不读取任何私有仓库源码。

本架构根仓维护跨模块总体设计、公共业务规格、模块依赖清单和开发路线；具体模块内部实现与测试维护在各自仓库，认证核验、学校协议、账务和生产部署配置保留在私有仓库。

## 仓库与数据归属

下表对应 [Mani 工作区清单](https://github.com/StuHelper/stuhelper/blob/develop/mani.yaml)中的 20 个子仓库（加上本根仓共 21 个活跃仓库）。`stuhelper-backend` 包含应用入口、`identity` 和 `legal`。

早期拆散的支撑与存储小仓已按关联度合并进 `stuhelper-services`、`stuhelper-storage` 和 `stuhelper-verification`，合并后各逻辑模块仍保留独立的 PostgreSQL 18 schema 和 OpenAPI 文件。

| 模块 | 仓库 | 可见性 | 拥有的数据与职责 |
| --- | --- | --- | --- |
| platform | stuhelper-platform | public | 模块注册、能力发现、动作资格规则、管理员角色授权、公共 Outbox 与 OpenTelemetry 中间件 |
| identity | stuhelper-backend | private | Casdoor OIDC 接入、账号映射与本地会话管理 |
| legal | stuhelper-backend | private | 法律协议正文、模板变量、发布版本与同意记录审计，见[法律文件规格](../spec/legal-documents.md) |
| 应用装配 | stuhelper-backend | private | `main` 启动入口、模块依赖注入、正式二进制与容器镜像构建 |
| Web | stuhelper-web | public | 面向桌面与移动浏览器的学生端 Web 应用 |
| TypeScript SDK | stuhelper-sdk-ts | public | 跨端共享 TypeScript SDK（`@stuhelper/sdk`），提供全模块接口类型、`openapi-fetch`、`Valibot`、`query-core`、`batshit` 批量合并与风控验证重放 |
| 微信小程序 | stuhelper-miniprogram | public | 企业主体原生微信小程序客户端（TypeScript + WXML/WXSS），面向手机端高频查课、课表与轻社交场景 |
| Admin | stuhelper-admin | public | 单包结构的运营管理后台（Vue 3 + Ant Design Vue + TanStack Query + AdminShell） |
| 工程工具 | stuhelper-tooling | public | 跨仓检查器 CLI、共享 GitHub Actions 与 Lefthook 预设 |
| profiles | stuhelper-profiles | public | 昵称、头像引用、个人简介、公开与群名片展示偏好、业务账号注销流程 |
| verification | stuhelper-verification | private | 学生与教师资格核验、独立实名、审核材料（同仓包含 `adapters/` 学校适配与 `qqbinding/` QQ 绑定） |
| campus-adapters | stuhelper-verification（`adapters/`） | private | 高校认证协议、教务数据同步与字段映射 |
| storage | stuhelper-storage | public | 存储实例、准入与容量预占、副本账本、巡检修复与云盘托管申请（同仓包含 `media/`、`contribution/`、`bhpan/`） |
| storage-contribution | stuhelper-storage（`contribution/`） | public | 用户云盘容量贡献协议、额度与保留空间、期限、暂停退出与统计 |
| storage-bhpan | stuhelper-storage（`bhpan/`） | public | 北航云盘登录、目录与分片文件传输协议适配 |
| catalog | stuhelper-catalog | public | 学校、院系、学期、课程、教师、教师官网资料与个人课表 |
| reviews | stuhelper-reviews | public | 课程评价、导师评价、五维评分统计、回复、投票与草稿 |
| guard | stuhelper-guard | private | 按读取类别计数、风险分、天御验证码核验、通行证、下载限额、潮汐时间段与风控复核案件 |
| resources | stuhelper-resources | public | 学习资料分类与扩展字段、课程关联、资料版本、审核流转、多级目录与访问权限 |
| billing | stuhelper-billing | private | 积分与 Ivory 账本、充值、会员套餐、资料购买、奖励发放与退款 |
| moderation | stuhelper-services（`moderation/`） | public | 待审队列、违规举报、申诉与邮件反馈收件箱 |
| media | stuhelper-storage（`media/`） | public | 逻辑文件、不可变版本、分片上传会话、业务引用、受控下载网关与过期清理 |
| qq-binding | stuhelper-verification（`qqbinding/`） | private | OneBot 私聊验证码、QQ 互联与官方机器人身份绑定、审计与变更事件 |
| favorites | stuhelper-services（`favorites/`） | public | 课程、教师、资料收藏与收藏夹管理 |
| groups | stuhelper-groups | public | 校园 QQ 群准入核查、群名片同步、消息规则、举报与群娱乐命令 |
| community | stuhelper-community | public | 校园墙动态（`posts/`）与站内实时群聊（`chat/`），已建框架仓分阶段开发 |
| information-query | stuhelper-services（`informationquery/`） | public | 管理后台按学号、QQ、手机号等线索跨模块关联查人与查看审计 |
| open-platform | stuhelper-open-platform | public | 第三方开发者应用审批、OAuth 用户授权、令牌与撤回通知 |
| search | stuhelper-services（`search/`） | public | 可重建的全文搜索投影、每日热度汇总与排行榜查询 |
| notifications | stuhelper-services（`notifications/`） | public | 站内通知列表、互动提醒开关与事件去重投递 |
| 运维仓库 | stuhelper-ops | private | 生产与预发布部署脚本、槽位记录、官方 Casdoor/Koishi 运维与备份恢复演练 |

社交模块规格见[社交与内容治理](../spec/social-content.md)。文件上传与下载按“业务模块 → `media` → `storage` → 云盘适配器”单向调用，云盘账号凭据由私有 `stuhelper-backend` 加密保管。

## 存储架构与代码归属

[通用存储设计](storage-architecture.md#模块职责)中的各项职责对应下表代码位置，验证进展见[存储实施状态](../development/storage-module.md)。

| 架构职责 | 模块与仓库位置 | 职责边界 |
| --- | --- | --- |
| 课程资料业务 | `resources`（调用 `catalog`、`moderation` 公开接口） | 维护课程关联、资料审核状态、多级目录与用户下载权限 |
| 其他带附件的业务 | 对应业务模块 | 只保存 `media` 文件引用 ID，不接触物理副本或云盘账号 |
| 通用文件服务 | `media` / `stuhelper-storage`（`media/`） | 管理逻辑文件、版本和引用计数，通过 `storage` 接口读写字节 |
| 通用存储服务 | `storage` / `stuhelper-storage` | 管理存储实例、容量账本、多副本放置、定期巡检修复与清理 |
| 平台存储账号管理 | `storage` + 私有 `backend`；Admin 提供管理页 | `storage` 存实例状态与额度，`backend` 加密保存登录凭据 |
| 用户云盘托管 | `storage/custody` + 私有 `backend` | `custody` 记录用户授权与绑定状态，`backend` 执行加密存储与登录 |
| 用户容量贡献 | `storage-contribution` / `stuhelper-storage`（`contribution/`） | 在已托管实例上设置贡献空间与期限，协调启用与退出排空 |
| 北航云盘适配器 | `storage/drivers/bhpan` + `stuhelper-storage`（`bhpan/`） | 将通用存储接口适配为北航云盘协议，由 `backend` 注入 |
| 对象存储兜底适配 | `storage` 通用驱动接口与私有配置 | 按同一存储端口接入 S3/COS 兼容存储 |
| 贡献激励与账务 | `billing`（后续按需扩展） | 贡献排行榜与奖励发放暂缓，不影响文件上传下载功能 |

“平台存储账号”指用于存放平台文件的云盘或对象存储账号；普通用户的登录身份归 `identity`，个人昵称头像归 `profiles`。后续接入新的存储供应商时，上层业务持有的文件引用 ID 不变，只需新增对应的存储驱动和凭据适配。

## 客户端与外部系统

AI、Store、独立支付网关沿用各自系统，通过 Casdoor OIDC 统一登录；站内积分与会员账本见[账务设计](wallet-and-points.md)。

Web 与 `stuhelper-admin` 已上线，`stuhelper-sdk-ts` 与微信小程序 `stuhelper-miniprogram` 已开始建设；Android、iOS、HarmonyOS 原生客户端暂缓并预留手机直连教务同步方案，见[原生多端设计](native-clients.md)。

## 依赖与降级规则

模块之间只依赖公开接口。这里的“公开接口”指模块对外承诺兼容的 Go 接口或 HTTP OpenAPI 契约，运行时每次调用仍要验证调用方身份、权限和学校范围。

必需依赖不可用时模块拒绝启动；可选依赖不可用时仅停用对应的子功能：

- 未启用 `community` 时，课程评价自身的回复、投票和收藏仍由 `reviews` 与 `favorites` 正常提供。
- 未启用 `billing` 时，免费学习资料正常上传下载，付费解锁、会员购买和充值入口自动隐藏。
- `verification` 暂时故障时，需要核验学生资格的写操作返回 `503` 暂不可用，绝不放宽为免认证放行。
- `notifications` 或 `search` 暂时故障时，主业务写入照常提交，待消费者恢复后从 Outbox 补投事件。
- 停用任何业务模块都不会影响独立 Casdoor 登录，也不会自动删库。

私有模块只向调用方返回布尔资格结论、学校范围、脱敏状态和稳定 ID，不把证件材料、教务抓取细节、支付原始报文或生产密钥放进跨模块事件、公开 SDK 或公开 CI 日志。

## 数据隔离、版本与部署

每个逻辑模块独占 PostgreSQL 18 schema、标准迁移脚本（`Atlas` 或 `goose`）与 `sqlc` 查询代码，禁止跨模块直接查表或共用 ORM 结构体。

独立模块仓库使用专属数据库运行账号；`stuhelper-services`、`stuhelper-storage`、`stuhelper-verification`、`stuhelper-community` 这类合仓内的子模块共用该仓运行账号与连接池，审计只读和过期清理使用独立维护账号。跨模块组合展示通过公开接口调用、后端只读聚合接口或搜索读投影完成。

业务写入、审计记录与待发 Outbox 事件在同一数据库事务内提交；事件消费端按 event ID 去重并校验 `revision`。

各仓库独立打 tag 发版，后端二进制的模块版本由 `stuhelper-backend` 的 `go.mod` / `go.sum` 锁定，联合发版组合记录在根仓 `workspace.lock.json`，线上活动槽位与回退脚本由私有 `stuhelper-ops` 维护。

## 文档分工

[architecture/modules.yaml](https://github.com/StuHelper/stuhelper/blob/develop/architecture/modules.yaml) 以机器可读格式登记全部模块、依赖关系、能力名称、规格归属与验收测试映射；[框架实施状态](../development/framework-bootstrap.md)和[存储实施状态](../development/storage-module.md)记录开发与测试进展。
