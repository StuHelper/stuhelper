# 安全说明

如果发现安全或隐私相关漏洞，请通过 [GitHub 私密漏洞报告入口](https://github.com/StuHelper/stuhelper/security/advisories/new) 联系维护者，并附上受影响版本、最小复现步骤及脱敏后的验证信息。请勿在公开 Issue 或讨论区中贴出令牌、个人身份信息或可直接利用的攻击细节。

## 数据库与运行隔离要求

- PostgreSQL 18 按五个 Schema 划分信任域：`core` 存放通用公开业务，`identity` 存放账号身份与会话，`billing` 与 `guard` 分别隔离账务和风控数据，`platform` 存放业务策略、审计日志、幂等回放与任务队列。
- 数据库迁移所有者与线上服务运行账号必须分离：日常服务账号不得拥有表所有权或超级用户权限。通过 `print-grants` 与 `ALTER DEFAULT PRIVILEGES` 生成最小权限授权，并确保运行账号对审计日志表只有插入和查询权限。
- 除本地开发环境外，部署时必须启用 HTTPS、配置精确的 `STUHELPER_ORIGINS` 来源白名单与独立的随机游标签名密钥（`STUHELPER_CURSOR_KEY`），严禁在生产环境使用默认演示账号或开启 `STUHELPER_DEV_SEED`。
