---
name: module-persistence
description: Use when adding or modifying PostgreSQL tables, SQL migrations, database roles, audit logs, or outbox event tables inside a StuHelper module repository.
---

# 模块数据库迁移与事务实现

新增或修改模块的持久化存储时，保持数据归属独立并验证最小运行权限。

## 操作步骤

1. **限定在模块自有 schema 内**：表、索引与序列只建在当前模块自己的 PostgreSQL schema 中，禁止跨模块外键引用或直接查询其他模块的表。
2. **区分迁移身份与运行身份**：DDL 迁移由独立迁移账号执行；业务服务运行账号只授予当前模块业务所需的 `SELECT`、`INSERT`、`UPDATE`、`DELETE` 及序列 `USAGE` 权限。
3. **同事务写入业务、审计与待发事件**：需要同时生效的本地业务变更、敏感查看或管理操作审计记录、以及 outbox 待发事件，必须在同一个数据库事务内提交。
4. **实现写操作幂等与去重**：可重试写接口核对幂等键，相同请求返回原结果，同一幂等键对应不同参数时拒绝写入；事件消费者按 event ID 去重并核对业务对象修订号（revision）。
5. **编写真实 PostgreSQL 集成测试**：在模块测试中用实际运行账号验证正常读写、并发唯一约束，以及越界访问其他模块 schema 被数据库拒绝的场景，并在 `module.yaml` 的 `scenario_tests` 登记测试函数名。
