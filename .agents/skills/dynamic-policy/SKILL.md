---
name: dynamic-policy
description: Use when adding or modifying any business threshold, quota, retention period, cooldown, feature flag, or scoring weight so it is exposed through the Schema-Driven unified admin configuration center instead of hardcoded constants.
---

# 动态业务策略与 Schema-Driven 配置中心接入

全系统执行“业务参数零硬编码”铁律。严禁在 Go 或 TypeScript 源码中写死业务阈值、配额、保留期、冷却期、起始学期、注销冷静期、草稿/收藏/打包上限或榜单 TTL。

## 接入步骤

1. **定义策略 Schema 与安全边界**：
   - 在所属模块的策略 Schema 注册表中声明配置键、数据类型（整数、时长秒数、字节上限、布尔开关、枚举或结构化列表）、安全上下界（`min`/`max`）、单位元数据、生效范围（全站 / 指定学校 / 特定能力）以及经评审的初始默认值。
   - 默认值仅作为数据库初始化种子或安全回退值存在，运行时业务读取必须以持久化策略表为唯一真相源。
2. **持久化策略、乐观锁与同事务审计**：
   - 策略写入表包含 `policy_key`、`scope`、`value_json`、`revision`（单调递增）、`updated_by`、`updated_at` 与 `change_reason`；同时保留完整不可变修订历史表，支持一键回滚到任意历史修订。
   - 更新接口必须校验 `Idempotency-Key` 与预期 `revision`（乐观锁防覆盖），在同一个数据库事务内完成策略更新、历史版本落盘、操作审计记录与配置变更 Outbox 事件写入。
3. **服务端热读取与防击穿失效**：
   - 业务热路径通过 `golang.org/x/sync/singleflight` + `hashicorp/golang-lru/v2/expirable` 读取当前生效策略，设定合理短 TTL，并在策略提交或收到配置变更事件时主动失效本地缓存条目。
   - 策略读取或校验失败时遵循 fail-closed 原则拒绝高敏操作，不得静默降级为宽松放行。
4. **更新 OpenAPI 与 `@stuhelper/sdk` 契约**：
   - 按 [contract-sync](../contract-sync/SKILL.md) 暴露策略 Schema 查询、现网值查询、变更预检/提交与修订历史回滚接口，并同步至 `@stuhelper/sdk`。
5. **接入 `stuhelper-admin` 统一配置中心**：
   - 管理端依据后端返回的策略 Schema 自动渲染对应控件，提供可视化单位换算（如秒 ↔ 天/小时、字节 ↔ MB/GB）、生效范围标签、草稿与现网的字段级 Diff 对比、必填变更理由以及历史修订一键回滚入口。
6. **补充回归验证**：
   - 在提供方模块测试越界值拒绝、乐观锁 `revision` 冲突、缓存失效生效与一键回滚，并登记到 `module.yaml` 的 `scenario_tests`。
   - 在 `stuhelper-admin` 验证 Schema 控件渲染、Diff 展示、八语言文案与回滚交互。
