# StuHelper

StuHelper 是开源校园服务基础平台。M0 提供账号会话、服务能力发现、业务策略和不可改写的运行时审计记录。

## 本地体验

在仓库根目录运行 `docker compose up`。首次启动会构建镜像、初始化 PostgreSQL 18、迁移、授权并写入演示账号。

| 入口 | 用户名 | 密码 |
| --- | --- | --- |
| [Web](http://localhost:5173) | member | demo-member |
| [Admin](http://localhost:5174) | admin | demo-admin |

两个入口共用同一主机的会话 Cookie。需要同时体验两个身份时，请使用不同浏览器配置文件。
Compose 仅供本地开发。停止服务运行 `docker compose down`，数据卷会保留。

## 开发与验收

使用 Go 1.27.5、Node 24、pnpm 12.6、PostgreSQL 18、sqlc 1.31.1、golangci-lint 2.16 和 actionlint 1.7。
将 `STUHELPER_TEST_PG_BIN` 指向包含 initdb 和 pg_ctl 的目录，或将 `TEST_DATABASE_URL` 指向可创建库和角色的隔离测试实例。

```sh
make setup
make generate
make check
make test-e2e
```

测试自动创建并回收数据库与运行角色。真实 E2E 使用本机 4310 至 4312 端口。
在 `bin/server` 中使用 migrate、print-grants、validate-config、serve、export-openapi 和 export-i18n-keys。
独立运行时设置 DATABASE_URL、STUHELPER_RUNTIME_ROLE、STUHELPER_CURSOR_KEY 和 STUHELPER_ORIGINS。
迁移使用所有者连接，服务使用被授权的运行角色。演示账号仅供隔离开发库使用。迁移时必须同时设置本地 STUHELPER_ORIGINS 和 STUHELPER_DEV_SEED=1，serve 禁止启用开发种子。

## 目录

```text
backend/   命令、公开装配接口、领域服务、迁移及查询
packages/  类型化客户端、Vue 运行时和语言包
apps/      Web、Admin 与后续客户端规划
assets/    品牌资源
docs/      架构总纲与研发流程文档
scripts/   语言包校验与差异工具
e2e/       PostgreSQL、Go、Vite 和 Chromium 集成验收
```

参阅 [贡献指南](CONTRIBUTING.md)、[安全说明](SECURITY.md) 和 [许可证](LICENSE)。
