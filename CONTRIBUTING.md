# 贡献指南

参与贡献前，请先阅读 [开发约定](AGENTS.md) 与 [行为准则](CODE_OF_CONDUCT.md)。

## 本地开发与自检

从 [开发与测试](README.md#开发与测试)核对 Go、Node、pnpm、Flutter、Rust、libclang 和隔离 PostgreSQL 18。首次开发先安装检查工具，在根目录运行下列命令。

```sh
make setup
make generate
make check
make test-e2e
```

如需在浏览器中手动验证完整交互，可运行 `docker compose up`。

## AI 辅助开发说明

可以使用 AI 协助编写代码、测试和文档。提交者须逐行审阅生成内容，并对整个 PR 负责。检查是否重复实现现有能力、遗留旧模型兼容代码或改变访问权限。用真实服务验证关键路径，并写清失败后如何复现和恢复。

## 提交 Pull Request

- 从 `develop` 分支切出独立的功能或修复分支。
- 保持每个 PR 聚焦单一主题，标题使用 `feat:`、`fix:`、`test:`、`docs:` 等常规前缀。
- 说明要解决的问题、对用户和接口的影响，以及实际执行的验证命令与结果。界面变更附截图，数据库变更写明迁移与回滚方案。
- 接口或查询变更请一并提交 `make generate` 重新生成的契约文件，合入前确保 GitHub Actions CI 全部通过。

## 贡献者许可协议（CLA）

本仓库源码按 [GNU AGPL v3.0](LICENSE) 开源发布。向本仓库提交 Pull Request、补丁或文档，即表示你确认自己对该贡献享有合法权利，并授予 StuHelper 项目维护者一项全球范围内、永久、不可撤销、免版税的许可，允许将你的贡献既以 AGPL-3.0 协议在本开源仓库中发布，也可包含在 StuHelper 官方组合发行版与在线服务中运营和分发。
