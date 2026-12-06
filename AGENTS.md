# StuHelper 工程约定

更新日期：2026-12-06。

开发贡献见 [CONTRIBUTING.md](CONTRIBUTING.md)，安全漏洞报告见 [SECURITY.md](SECURITY.md)，文档写法见 [docs/authoring.md](docs/authoring.md)。

## 硬性规定

1. **保密与脱敏**：生产配置、密钥、Cookie、Token、学校核验细节、原始学籍、支付报文、真实测试账号和数据库备份只放在获准的私有环境；公开代码、日志与测试夹具必须脱敏，防止泄露凭据和个人隐私。
2. **模块与数据库隔离**：每个逻辑模块独占自己的 PostgreSQL schema 与迁移脚本；独立模块仓独占数据库运行账号，高内聚合仓内的子模块共享该仓的数据库运行账号与连接池（审计与清理仍走独立维护账号）；禁止跨模块直接查表、共用 ORM 实体或导入其他模块的内部包。
3. **代码分层**：模块内按 `Handler → Service → Repository` 单向调用，Handler 只负责解析请求和返回响应，业务判断写在 Service，SQL 只写在 Repository；私有 `stuhelper-backend` 只做程序组装和宿主适配，不要把具体业务规则写进去。
4. **服务端实时鉴权**：详情、列表、搜索、导出、下载和缓存返回前，都由服务端按当前登录人、学校范围和内容状态检查权限；认证或资格服务故障时直接拒绝请求，不得放宽条件放行。
5. **事务与防重**：本地业务写入、操作审计和 outbox 待发事件放在同一个数据库事务提交；可重试写接口必须幂等，事件消费按 event ID 去重并核对修订号（revision）；调用外部写接口超时后先查询结果，禁止盲目自动重发。
6. **接口与正式构建**：改接口先改 OpenAPI，再用生成命令更新 SDK 和前端类型，禁止手改生成文件；正式 Go 构建与检查必须带上 `GOWORK=off`。
7. **工作树与分支**：根仓和 `workspace/<仓库名>` 主目录常驻干净的 `develop` 分支；开发任务统一在 `workspace/worktrees/<任务>/<仓库名>` 新建短期分支，保留其他在途任务的改动；PR squash 合入 `develop` 后，立即运行 `git worktree remove` 并删掉已合并的本地分支。
8. **临时文件放仓库外**：本地检查工具放在 `.tools/`，测试报告放在 `test-results/` 与 `playwright-report/`；一次性脚本、调试日志、截图、虚拟环境和回执统一放在工作区上层的 `../.stuhelper_local/<任务>/`（权限 `0700`），用完清理大文件，不在任何仓库内乱放临时文件。
9. **多语言与品牌源文件**：界面默认中文，新增文案补齐八种语言并支持阿拉伯语从右向左（RTL）排版；主站图标只改 `assets/logo/hxb.svg` 和 `assets/logo/wordmark.svg`，再用 `assets/generate_icons.py` 生成和校验。
10. **发布与真实验证授权**：Casdoor 直接使用官方镜像；打版本 tag、推正式镜像、调整云服务付费额度、改动生产环境或用真实账号测试，每次都须先拿到项目负责人对具体范围的授权。

## 常用命令与检查

```bash
make setup && make hooks && make check                         # 安装依赖、挂载 git hook 并运行根仓检查
mani sync && mani run fetch --all && mani run ff --all         # 补齐子仓并将干净的主目录快进到最新 develop
mani run prune --all                                           # 清理各仓失效的 worktree 记录
mani run check --tags code                                     # 运行所有已检出代码仓各自的检查
node scripts/workspace.mjs contracts                           # 检查跨仓 OpenAPI 快照、来源提交与兼容性
pnpm run test:e2e                                              # 运行公开应用八语言浏览器联调
```

- **改代码与修 Bug**：先写能复现问题或覆盖边界的测试，再改实现；关键业务场景在 `architecture/modules.yaml`、`module.yaml` 或 `module.json` 的 `scenario_tests` 登记真实测试函数名。
- **暂存与汇报**：按具体文件路径执行 `git add <文件>`，不用 `git add .`；汇报结果时把本地单测、隔离数据库/浏览器测试、远端 CI、真实账号验证和线上部署分开写清楚。

## 按需查阅

只读与当前任务相关的文件；跨仓改接口、写数据库迁移或准备发版时，优先读取 `.agents/skills/` 下对应的 `SKILL.md`：

| 任务内容 | 查阅位置 |
| --- | --- |
| 模块划分、依赖与数据归属 | [architecture/modules.yaml](architecture/modules.yaml)、[模块仓库划分](docs/design/module-repositories.md)、[平台架构](docs/design/platform-architecture.md) |
| 跨仓改接口、数据库迁移、联合发版 | [.agents/skills/contract-sync](.agents/skills/contract-sync/SKILL.md)、[module-persistence](.agents/skills/module-persistence/SKILL.md)、[joint-release](.agents/skills/joint-release/SKILL.md) |
| 模块事件、幂等与启停 | [模块通信协议](docs/spec/module-protocol.md)、[模块生命周期](docs/spec/module-lifecycle.md) |
| 评课、学生认证与信息查询 | [课程评价规格](docs/spec/academic-content.md)、[学生认证接口](docs/spec/student-verification.md)、[全站信息查询](docs/spec/information-query.md) |
| 登录会话与 SSO 迁移 | [SSO 兼容规格](docs/spec/sso-compatibility.md) |
| 多语言、业务术语与品牌图标 | [国际化规格](docs/spec/internationalization.md)、[术语表](docs/spec/terminology.md)、[品牌设计规范](docs/design/brand-logo-system.md) |
| 工作树、本地检查、CI 与依赖维护 | [开发工作区](docs/guide/development-workspace.md)、[检查指南](docs/guide/repository-checks.md)、[CI 规格](docs/spec/ci-runners.md)、[依赖维护](docs/guide/dependency-maintenance.md) |
| 编写和修改文档 | [文档维护约定](docs/authoring.md)（长文加载写作技能；`docs/` 单段不超过 200 个可见字符，同步更新 `updated` 日期与导航） |

## 沟通与写作

- 先说结论或结果，再给关键证据、风险和下一步安排；证据不足时直接说明缺什么，省掉客套、夸奖和过程流水账。
- 用自然、直白的现代汉语和准确的技术名词，直接写出具体对象、操作、条件和结果，少用代词，不用“赋能”“闭环”“抓手”“归口”这类空话。
- 直接写现在怎么做，只在容易混淆或防止误操作时才用对比；句子之间用连接词或拆成短句，少用分号堆叠。
- 还没拍板的产品选择标 `InReview`，已授权的事项在同任务范围内直接推进；Goal Mode 下减少打扰，自主完成排查和验证。
