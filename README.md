# StuHelper

StuHelper 是校园信息平台，采用 Go（PostgreSQL 18 基线）、Vue 3、微信小程序与按业务拆分的独立仓库。登录统一使用官方 Casdoor 发行版，各业务通过 OIDC 和官方 API 接入。

线上启用的功能、运行版本和验收进展在私有 Ops 仓库维护。已发布的源码组合见[发行记录](https://github.com/StuHelper/stuhelper/releases)，线上当前状态见[生产运行记录](https://github.com/StuHelper/stuhelper-ops/blob/develop/docs/development/production-baseline.md)。

platform 提供公共应用框架与标准 Outbox，backend 组装各业务模块，`stuhelper-sdk-ts` 统一承载跨端契约客户端，Web、stuhelper-admin 与微信小程序提供八种界面语言。各模块仓库职责见[模块仓库划分](docs/design/module-repositories.md)，开发与验证进度见[开发工作](docs/development/README.md)。

## 常用入口

| 入口 | 内容 |
| --- | --- |
| [贡献指南](CONTRIBUTING.md) | 允许使用的模型、环境搭建、目录用法、依赖选型铁律与 PR 流程 |
| [文档导航](docs/README.md) | design、spec、development、guide、adr 五类文档总入口 |
| [开发工作区](docs/guide/development-workspace.md) | Mani 多仓同步、工作树与跨仓联调操作 |
| [检查指南](docs/guide/repository-checks.md) | 本地检查、git hooks 和浏览器联调说明 |
| [依赖维护](docs/guide/dependency-maintenance.md) | 工具链升级、Dependabot、同层唯一选型与标准库维护 |
| [业务范围](docs/design/business-scope.md) | 当前已确认、进行中与延期规划的功能范围 |
| [标准栈与管理端决策](docs/adr/0006-standard-stack-and-admin-architecture.md) | 前后端标准库选型、Admin 轻量化、三级缓存与风控边界 |
| [品牌规范](docs/design/brand-logo-system.md) | 纸飞机与子品牌 SVG 源文件及图标生成方法 |
| [术语表](docs/spec/terminology.md) | 业务概念、接口字段名与翻译用词约定 |

## 本地开发

本机安装 Git 和 Mani，Go、Node.js、pnpm、actionlint 等工具版本见 [architecture/toolchains.yaml](architecture/toolchains.yaml)。在根仓执行以下命令安装依赖并运行检查：

```bash
make setup
make hooks
make check
```

跨模块开发时，用 `mani sync` 克隆 [Mani 清单](mani.yaml)中的 20 个配套子仓库，日常用 `mani run fetch --all && mani run ff --all && mani run prune --all` 同步最新 `develop`。

主目录位于 `workspace/<仓库名>`，任务工作树放在 `workspace/worktrees/<任务>/<仓库名>`，一次性脚本、日志和截图统一放到上层的 `../.stuhelper_local/<任务>/`。

根仓负责检查模块依赖关系、文档、Mani 配置和 GitHub Actions。跨仓契约检查需要检出提供方与消费方源码，浏览器联调还需构建前端并安装 Chromium，具体步骤见[检查指南](docs/guide/repository-checks.md)和[公开应用联调工作流](.github/workflows/applications.yml)。

公开联调使用 platform 示例服务、Web 和 stuhelper-admin；正式后端使用 `GOWORK=off` 按自身 `go.mod` 独立构建。[workspace.lock.json](workspace.lock.json) 记录每次联合发布的组件 tag 与提交哈希。

## 核心约定

- 每个模块独立维护接口、PostgreSQL 18 schema、标准迁移脚本和受限运行账号，模块之间只通过公开接口或标准 Outbox 事件协作。
- 全栈遵循行业标准库优先（Adopt over Build）与业务参数零硬编码原则，常规受保护读接口执行实时鉴权前置的三级缓存与 `ETag` 协商。
- Casdoor 独立部署，业务服务用 `issuer` 和 `subject` 识别用户并保存本地绑定；评课、共享资料与社区功能由各自模块管理。
- Web、stuhelper-admin 与微信小程序默认中文，支持八种语言及阿拉伯语 RTL 布局；机器检查覆盖翻译键、占位符、复数、裸文本禁令与区域格式，译文语义由人工审阅。
- 公开仓库的 Linux 检查和镜像发布使用 GitHub 托管 runner，私有作业使用 `stuhelper-arc` 组，规则见 [CI 规格](docs/spec/ci-runners.md)。
- 日常改动从最新 `origin/develop` 切短期分支，经 PR squash 合入 `develop` 后清理本地工作树；正式发版由 `develop` 向 `main` 合并，经负责人授权后打 tag、发镜像并上线。

## 目录结构

```text
.agents/skills/      跨仓改接口、数据库迁移、动态策略、客户端交互与联合发版指南
architecture/        模块依赖、多语言和工具链版本清单
assets/              主品牌与子品牌 SVG 源文件、站点图标及生成脚本
docs/                五类工程文档
public/              公开法律与协议文件快照
scripts/             架构、文档与跨仓契约检查脚本
tests/               跨仓与评课业务浏览器联调用例
mani.yaml            多仓库工作区配置（登记 20 个配套子仓库）
workspace.lock.json  联合发行的组件 tag 与源码提交记录
```

文档目录结构参考 [project-docs-starter](https://github.com/lihaotong0712/project-docs-starter/tree/1c4c6bb1bd401b803ea986b404932926cfc95eb0)。本项目代码与文档采用 [AGPL-3.0-only](LICENSE) 许可，外部组件说明见[第三方声明](THIRD_PARTY_NOTICES.md)。协作请遵守[行为准则](CODE_OF_CONDUCT.md)，安全漏洞请按[安全策略](SECURITY.md)私密反馈，工程细则见 [AGENTS.md](AGENTS.md)。
