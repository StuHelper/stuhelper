# StuHelper 开发约定

## 边界
- 采用双仓单向 Open-Core。扩展仓依赖此公开仓。此仓独立启动、生成、构建、测试和发布。
- COS、S3、BHpan 等所有存储适配器留在公开核心。
- 防滥用、水印、验证、计费、QQ 绑定、存储贡献、信息查询、博雅同步和运维仅在扩展侧实现。
- 按目标模型直接设计。旧数据用一次性离线 ETL 切换，业务代码不得引入旧模型兼容层。
- 项目统一使用 StuHelper 名称。保护未提交改动，禁止修改历史参考检出。

## 单一事实来源
- Huma 和 Chi 定义 HTTP 契约。服务层使用 pgx、sqlc 和 Goose。Fx 管理生命周期，River 负责作业。
- 所有接口经 Register 注册。启动检查每条路由的 Auth、Cache、Guard、Consent，缺失即失败。
- 私有强 ETag 绑定主体、学校、语言和响应体。敏感响应强制 no-store，401/403 立即清理 L1。
- PostgreSQL 18 的 core、identity、billing、guard、platform 按信任域隔离。
- 迁移所有者执行 print-grants 和原生 ALTER DEFAULT PRIVILEGES。真实目录门禁覆盖表、序列和函数。
- 运行角色只能追加和读取审计记录。策略、审计、幂等重放及通知同事务提交。
- 从 OpenAPI 生成唯一 TS 客户端，统一经 @stuhelper/client-core 和 @stuhelper/vue-core 访问。
- 菜单、标题和权限由 RouteMeta 推导。禁止旁路 HTTP、自建任务中继和重复异步组合函数。

## 产品与翻译
- 运营决策集中在管理端策略中心，长期预计约 30 至 40 项。增加策略先定义类型、作用域和校验。
- LRU 容量、缓存 TTL、连接池和超时采用代码默认值或环境配置，禁止进入管理界面或翻译包。
- 管理端仅 zh-CN 和 en-US。Web、小程序和未来原生端使用八种语言，阿拉伯语使用 RTL。
- 开发者编辑分域 zh-CN。用 pnpm run i18n:diff 输出差异，交给 AI 翻译流程同步其他语言并复核。
- 法律文本必须人工批准。CI 校验静态键、后端导出键、占位符和源码裸中文。

## 交付
- 修改契约后运行 make generate。禁止手改生成文件。
- 优先真实全栈 E2E。在 GitHub 公共运行器执行 make check 和 make test-e2e。
- 只能用迁移产生的真实表验证数据库权限。浏览器测试禁止拦截 API 伪造响应。
- 禁止提交密钥、令牌、个人数据或生产配置。开发账号只在隔离开发和测试库显式启用。
- 生产访问、迁移、部署、流量切换及回滚需要负责人对目标和动作明确授权。

## 文档
- 架构与流程真源见 [docs/architecture.md](docs/architecture.md) 与 [docs/workflow.md](docs/workflow.md)。
