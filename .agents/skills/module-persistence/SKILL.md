---
name: module-persistence
description: Use when adding or modifying PostgreSQL 18 tables, Atlas/goose SQL migrations, sqlc queries, database roles, audit logs, or standard UUIDv7 outbox tables inside a StuHelper module repository.
---

# PostgreSQL 18 模块持久化与事务实现

新增或修改模块的持久化存储时，统一遵循 PostgreSQL 18 基线、Schema 物理隔离与行业标准工具栈，禁止手写迁移解析器、字符串拼接 SQL 或跨仓复制 Outbox 模板。

## 操作步骤

1. **限定在模块自有 Schema 内**：表、索引、类型与序列只建在当前模块自己的 PostgreSQL schema 中，禁止跨模块外键引用、跨 schema 联表查询或共享 ORM 实体。
2. **使用单一标准迁移工具（`Atlas` 或 `goose`）**：
   - 所有模块统一使用工作区标准迁移工具，执行递增唯一版本号、SHA256 校验和与 `pg_advisory_lock` 并发保护。
   - 严禁手写 `-- +migration` 自定义解析器，严禁在同一模块出现重复编号迁移文件（如双 `002_*.sql`）。
3. **坚持 `pgx/v5` + `sqlc` 类型安全查询**：
   - 数据库连接池统一使用 `pgxpool` 并挂载 `otelpgx` 链路追踪。
   - 常规查询与写入一律编写 `.sql` 交由 `sqlc` 生成编译期类型安全代码；仅在多条件动态筛选确实需要时引入 `squirrel` 参数化构建，严禁字符串拼接 SQL。
4. **物理分离迁移、运行与维护账号**：
   - DDL 迁移由独立迁移账号执行；业务运行账号仅授予本仓所属 schema 的最小 `SELECT`、`INSERT`、`UPDATE`、`DELETE` 及序列 `USAGE` 权限（独立模块仓独占运行账号，高内聚合仓子模块共享该仓运行账号与连接池）。
   - 审计只读、合规留存清理与数据归档任务使用独立维护账号。
5. **同事务写入业务、审计与标准 Outbox**：
   - 本地业务变更、敏感查看或管理操作审计记录以及跨模块待发事件，必须在同一 PostgreSQL 事务内提交。
   - 跨模块 Outbox 统一复用 `stuhelper-platform` 提供的 PostgreSQL 18 原生 `UUIDv7` + `FOR UPDATE SKIP LOCKED` 标准实现（或标准队列 `River`），禁止在业务仓库复制粘贴 Outbox 表结构与轮询 SQL。
6. **落实写接口幂等与事件去重**：
   - 可重试写接口核对 `Idempotency-Key` 与请求摘要，相同请求返回原结果，同键异参返回冲突错误。
   - 事件消费者在同一事务内按 event ID 去重并核对业务对象修订号（`revision`），旧修订不得覆盖新状态。
7. **编写真实 PostgreSQL 18 集成测试**：
   - 在模块测试中通过 `bash scripts/check-with-postgres.sh` 以真实受限运行账号验证正常读写、并发唯一约束、乐观锁冲突、以及越界访问其他模块 schema 被数据库拒绝的场景。
   - 将对应测试函数名登记到 `module.yaml` 的 `scenario_tests`。
