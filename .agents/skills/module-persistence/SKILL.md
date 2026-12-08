---
name: module-persistence
description: Use when adding or modifying PostgreSQL 18 tables, Atlas/goose SQL migrations, sqlc queries, database roles, audit logs, or UUIDv7 outbox tables inside a StuHelper module repository.
---

# PostgreSQL 18 模块存储与事务实现

新增或修改模块的数据库表结构与查询时，统一使用 PostgreSQL 18、独立 Schema 和项目标准工具链，不要自己写 SQL 迁移解析器、字符串拼接查询或跨仓库复制粘贴 Outbox 代码。

## 操作步骤

1. **只操作本模块自己的 Schema**：表、索引、类型与序列只建在当前模块专属的 PostgreSQL schema 内，禁止建跨模块外键、跨 schema 联表查询或共用 ORM 结构体。
2. **使用统一迁移工具（`Atlas` 或 `goose`）**：
   - 所有模块使用工作区统一的迁移工具管理 DDL，保证迁移版本号递增唯一、校验文件 SHA256，并通过 `pg_advisory_lock` 防止多实例并发执行迁移。
   - 不要自写 `-- +migration` 注释解析脚本，同一模块内不得出现重复编号的迁移文件。
3. **使用 `pgx/v5` + `sqlc` 编写查询**：
   - 数据库连接池统一使用 `pgxpool`，并挂载 `otelpgx` 记录 SQL 追踪指标。
   - 固定结构的读写查询一律写 `.sql` 文件并用 `sqlc` 生成类型安全的 Go 代码；只有可选筛选条件组合较多时才用 `squirrel` 生成参数化查询，禁止手动拼接 SQL 字符串。
4. **分离迁移、运行与维护数据库账号**：
   - 表结构变更使用独立的迁移账号；业务运行账号只授予当前仓库所属 schema 的 `SELECT`、`INSERT`、`UPDATE`、`DELETE` 和序列 `USAGE` 权限（独立模块仓独占运行账号，合仓内的多个子模块共用该仓运行账号与连接池）。
   - 审计只读查询和过期数据清理任务使用独立的维护账号。
5. **同事务写入业务数据、审计与 Outbox**：
   - 本地业务修改、操作审计记录以及跨模块待发事件，必须在同一个 PostgreSQL 事务里提交。
   - 跨模块事件发送直接复用 `stuhelper-platform` 提供的 PostgreSQL 18 `UUIDv7` + `FOR UPDATE SKIP LOCKED` 公共 Outbox 包（或 `River`），不要在各业务仓库重复建一套私有的轮询代码。
6. **写接口幂等与消费端去重**：
   - 可重试写接口校验 `Idempotency-Key` 与请求参数摘要：相同请求直接返回原结果，同一幂等键传入不同参数返回 `409` 冲突。
   - 事件消费端在同一事务内记录已处理的 event ID 并比对业务对象的 `revision`，防止迟到的旧事件覆盖新数据。
7. **跑通真实 PostgreSQL 18 集成测试**：
   - 运行 `bash scripts/check-with-postgres.sh`，用真实的受限运行账号测试正常读写、唯一约束并发冲突、乐观锁冲突，以及跨 schema 越权访问被数据库拒绝的场景。
   - 将测试函数名登记到 `module.yaml` 的 `scenario_tests`。
