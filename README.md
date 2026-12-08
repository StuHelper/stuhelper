# StuHelper

StuHelper 是高校校园信息平台，后端采用 Go 和 PostgreSQL 18，客户端包含 Vue 3 网页端、管理后台和微信小程序，代码按业务拆分为多个独立仓库。登录统一使用官方 Casdoor 镜像，各业务通过 OIDC 和官方 API 接入。

线上启用的功能、部署版本和验收进展在私有 Ops 仓库维护。已发布的源码组合见[发行记录](https://github.com/StuHelper/stuhelper/releases)，线上当前状态见[线上运行记录](https://github.com/StuHelper/stuhelper-ops/blob/develop/docs/development/production-baseline.md)。

`stuhelper-platform` 提供公共 Go 运行框架与跨模块 Outbox，`stuhelper-backend` 组装各业务模块，`stuhelper-sdk-ts` 提供跨端共享的接口类型与请求客户端，Web、管理端与微信小程序支持八种界面语言。各仓库职责见[模块仓库划分](docs/design/module-repositories.md)，开发进度见[开发工作](docs/development/README.md)。

## 常用入口

| 入口 | 内容 |
| --- | --- |
| [贡献指南](CONTRIBUTING.md) | 允许使用的模型、环境搭建、目录用法、开源库选型要求与 PR 流程 |
| [文档导航](docs/README.md) | design、spec、development、guide、adr 五类文档总入口 |
| [开发工作区](docs/guide/development-workspace.md) | Mani 多仓同步、工作树与跨仓联调操作 |
| [检查指南](docs/guide/repository-checks.md) | 本地检查、git hooks 和浏览器联调说明 |
| [依赖维护](docs/guide/dependency-maintenance.md) | 工具链升级、Dependabot 与第三方开源库选型维护 |
| [业务范围](docs/design/business-scope.md) | 当前已确认、开发中与暂缓开发的功能范围 |
| [技术栈与管理端决策](docs/adr/0006-standard-stack-and-admin-architecture.md) | 前后端开源库选型、管理端结构、三级缓存与风控规则 |
| [品牌规范](docs/design/brand-logo-system.md) | 纸飞机与子品牌 SVG 源文件及图标生成方法 |
| [术语表](docs/spec/terminology.md) | 业务概念、接口字段名与翻译用词约定 |

## 快速开始

先按 [architecture/toolchains.yaml](architecture/toolchains.yaml) 装好本机工具，在根仓跑通检查：

```bash
make setup
make hooks
make check
```

跨模块开发时，用 `mani sync` 克隆 [Mani 清单](mani.yaml)中的 20 个子仓库，日常用 `mani run fetch --all && mani run ff --all && mani run prune --all` 同步最新 `develop`。

各仓库主目录位于 `workspace/<仓库名>`，任务工作树放在 `workspace/worktrees/<任务>/<仓库名>`，一次性脚本、日志和截图统一放到上层的 `../.stuhelper_local/<任务>/`。

本地预览文档站（`http://127.0.0.1:8000`）：

```bash
make docs
```

## 核心约定

- 每个模块独立维护 HTTP 接口、PostgreSQL 18 schema、数据库迁移脚本和受限运行账号，模块之间只通过公开接口或 Outbox 事件通信。
- 通用基础设施优先采用成熟的开源库，可调业务阈值和开关统一放入后台配置中心；常规受保护读接口每次先由服务端实时鉴权，再结合 `ETag` 与客户端缓存减少重复传输。
- Casdoor 独立部署，业务服务用 `issuer` 和 `subject` 识别用户并保存本地绑定；评课、学习资料与社区功能由各自模块管理。
- Web、管理端与微信小程序默认中文，支持八种语言及阿拉伯语 RTL 布局；自动检查覆盖翻译键、占位符、复数、未翻译硬编码文本和区域格式。
- 公开仓库的 Linux 检查和镜像发布使用 GitHub 托管 runner，私有作业使用 `stuhelper-arc` 组，规则见 [CI 规格](docs/spec/ci-runners.md)。
- 日常改动从最新 `origin/develop` 切短期分支，经 PR squash 合入 `develop` 后清理本地工作树；正式发版由 `develop` 向 `main` 合并，经负责人授权后打 tag、发镜像并上线。

## 目录结构

```text
.agents/skills/      跨仓改接口、数据库迁移、后台配置、前端状态与联合发版指南
architecture/        模块依赖、多语言和工具链版本清单
assets/              主品牌与子品牌 SVG 源文件、站点图标及生成脚本
docs/                五类工程文档
public/              公开法律与协议文件快照
scripts/             架构、文档与跨仓契约检查脚本
tests/               跨仓与评课业务浏览器联调用例
mani.yaml            多仓库工作区配置（登记 20 个子仓库）
workspace.lock.json  联合发行的组件 tag 与源码提交记录
```

## 开源协议与联系方式

本项目代码与文档采用 [AGPL-3.0-only](LICENSE) 许可，第三方组件声明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)，安全漏洞请按 [SECURITY.md](SECURITY.md) 私密报告。
