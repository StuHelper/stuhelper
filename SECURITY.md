# 安全说明

发现安全或隐私漏洞，请通过 [GitHub 私密漏洞报告入口](https://github.com/StuHelper/stuhelper/security/advisories/new) 联系维护者。请附受影响版本、最短复现步骤和脱敏后的验证结果。公开 Issue 和讨论区请勿发布令牌、个人信息或可直接利用的细节。

## 数据库与运行隔离要求

PostgreSQL 18 的五个业务 Schema 分别管理通用业务（`core`）、身份与会话（`identity`）、账务（`billing`）、风控（`guard`）及策略、审计、幂等和任务队列（`platform`）。`pg_trgm` 安装在独立的 `extensions` 中。

1. 先建立受限运行角色，与迁移所有者分开。运行角色不得拥有业务表、超级用户权限、建库或建角色权限。
2. 迁移后，如果迁移者无权管理扩展函数，由函数所有者通过已配置的数据库连接运行下列命令。示例使用默认运行角色，按实际角色名调整。迁移者同时能处理扩展授权时可省略此步。

   ```sh
   psql -v ON_ERROR_STOP=1 -c 'SET stuhelper.runtime_role = "stuhelper_runtime"' -f backend/db/migrations/offline/extension_grants.psql
   ```

3. 按 `STUHELPER_RUNTIME_ROLE` 运行 `bin/server print-grants` 生成 SQL，再由迁移所有者执行。输出已有事务和 `ALTER DEFAULT PRIVILEGES`，使用 `psql -v ON_ERROR_STOP=1` 时不要再加 `-1`。
4. 用运行角色连接真实迁移库，通过 `Builder.VerifyCatalogGrants` 核对表、列、序列和函数。`platform.audit_logs` 只允许 `SELECT` 和 `INSERT`。拒写测试在隔离库的回滚事务中执行。

除本地开发外，部署必须启用 HTTPS、精确配置 `STUHELPER_ORIGINS`，并使用独立随机的 `STUHELPER_CURSOR_KEY`。生产环境禁止使用演示账号或启用 `STUHELPER_DEV_SEED`。
