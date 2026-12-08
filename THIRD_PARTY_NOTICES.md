# 第三方声明

StuHelper 自身的代码与文档采用 [AGPL-3.0-only](LICENSE) 许可证发布。下面列出工作区直接参考、集成或随仓保留的外部作品；各仓库普通 Go、Node.js 与 Python 依赖包及其许可证以锁文件（`go.sum`、`pnpm-lock.yaml`、`requirements.txt`）为准。

## 文档模板与社区准则

- **工程文档分类**：`docs/` 的五类目录结构参考 [lihaotong0712/project-docs-starter](https://github.com/lihaotong0712/project-docs-starter/tree/1c4c6bb1bd401b803ea986b404932926cfc95eb0)。
- **社区行为准则**：[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) 改编自 Contributor Covenant 2.1 简体中文版，按 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/deed.zh-hans) 许可使用。

## 外部框架与独立服务

| 组件或仓库 | 来源与使用方式 | 许可证说明 |
| --- | --- | --- |
| `stuhelper-admin` | 架构决策 [ADR-0006](docs/adr/0006-standard-stack-and-admin-architecture.md) 已确定剥离 Vben Admin `v5.7.0` 重壳并转向轻量自研 `AdminShell`；现存 Vben 壳层待代码重构批次移除 | 现存 Vben 壳层移除前，暂按原状保留 `vendor/vben.json` 与 `LICENSES/Vben-MIT.txt`；待代码重构批次彻底清除相关文件后，同步移除本条声明。本项目业务代码按 AGPL-3.0-only 发布 |
| Casdoor SSO | 独立部署官方 `casbin/casdoor` 发行镜像，后端通过标准 OIDC 与官方 HTTP API 接入，不修改或重打包上游源码 | 上游采用 Apache-2.0 许可证 |
| Koishi 机器人 | 开启机器人功能时作为独立进程运行，通过受权 HTTP 接口调用平台模块 | 上游采用 MIT 许可证 |

## 品牌设计参考图形

[assets/brand-studies/2026-09-25/](assets/brand-studies/2026-09-25) 保存了子品牌图标比例设计稿与文件校验清单（[snapshot-manifest.json](assets/brand-studies/2026-09-25/snapshot-manifest.json)）。其中 `reference/openai.svg` 与 `reference/claude-color.svg` 用于核对 `StuHelper AI` 图标的显示比例，相关第三方商标与图形权利归各自所有者。

## 子仓库独立声明

其他模块仓库若包含协议参考、上游代码副本或驱动补丁（例如私有仓 `stuhelper-verification/adapters` 中的 `go-ora` 与 `bbolt` 声明），均在该仓库根目录的 `NOTICE.md` 和许可证目录中单独记录完整版权信息与文件摘要。
