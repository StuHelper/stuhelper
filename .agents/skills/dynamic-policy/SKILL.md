---
name: dynamic-policy
description: Use when adding or modifying any business threshold, quota, retention period, cooldown, feature flag, or scoring weight so it is exposed through the schema-driven admin configuration center instead of hardcoded constants.
---

# 动态业务参数与后台配置中心接入

可调业务阈值、配额、保留期、冷却期、起始学期、注销冷静期、草稿/收藏/打包上限和榜单缓存时间，统一通过数据库配置表和后台配置中心管理，不要在 Go 或 TypeScript 代码中写死常量。

## 接入步骤

1. **注册参数 Schema 与安全范围**：
   - 在所属模块的配置 Schema 注册表中声明参数名、类型（整数、秒数、字节数、布尔开关、枚举或列表）、允许的上下界（`min` / `max`）、单位说明、作用范围（全站 / 指定学校 / 指定功能）以及初始默认值。
   - 代码里的初始默认值只用于数据库首次初始化种子；运行时业务逻辑一律读取数据库中的当前生效配置。
2. **乐观锁更新与同事务审计**：
   - 配置表记录 `policy_key`、`scope`、`value_json`、`revision`（单调递增）、`updated_by`、`updated_at` 和 `change_reason`，并保留不可修改的历史版本记录以便随时回退。
   - 更新接口校验 `Idempotency-Key` 和传入的 `revision`（防止并发覆盖），在同一个数据库事务里完成配置写入、历史版本保存、操作审计和变更 Outbox 事件提交。
3. **服务端读取缓存与主动失效**：
   - 高频读取路径使用 `golang.org/x/sync/singleflight` + `hashicorp/golang-lru/v2/expirable` 缓存当前配置（设置短过期时间），并在收到配置更新后主动清除本地旧缓存。
   - 配置读取失败时直接返回服务不可用错误拒绝敏感操作，不要静默降级成无限制放行。
4. **同步 OpenAPI 与 `@stuhelper/sdk`**：
   - 按 [contract-sync](../contract-sync/SKILL.md) 暴露配置 Schema 读取、当前值查询、修改提交和历史版本回退接口，并更新 `@stuhelper/sdk`。
5. **接入 `stuhelper-admin` 配置中心**：
   - 管理端根据后端返回的 Schema 渲染表单控件，提供直观的单位换算（如秒与天/小时、字节与 MB/GB）、作用范围标识、修改前后字段对比、必填修改原因，以及历史版本一键回退按钮。
6. **补充测试**：
   - 在后端模块测试越界值拦截、`revision` 并发冲突、缓存失效和版本回退，并将测试函数登记到 `module.yaml` 的 `scenario_tests`。
   - 在 `stuhelper-admin` 验证控件渲染、差异对比、八语言文案和回退操作。
