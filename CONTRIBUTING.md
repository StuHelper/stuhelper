# 贡献指南

参与贡献前，请先阅读 [开发约定](AGENTS.md) 与 [行为准则](CODE_OF_CONDUCT.md)。

## 本地开发与自检

请按 [README](README.md) 准备好本地工具链与隔离的 PostgreSQL 18 测试实例，并在提交前跑通全套生成与校验：

```sh
make setup
make generate
make check
make test-e2e
```

如需在浏览器中手动验证完整交互，可运行 `docker compose up`。

## AI 辅助开发说明

欢迎使用高推理能力的编码模型辅助编写代码、测试与文档，但提交者本人需对 PR 中的全部内容负责——提交前请逐行审阅生成代码，确保没有引入历史兼容死代码、重复造轮子、越权隐患或绕过真实环境的假测试。

## 提交 Pull Request

- 从 `develop` 分支切出独立的功能或修复分支。
- 保持每个 PR 聚焦单一主题，标题使用 `feat:`、`fix:`、`test:`、`docs:` 等常规前缀。
- 在描述中说明改动背景、对用户或接口的影响，以及本地验证命令与运行结果；涉及界面改动请附上截图，涉及数据库结构调整请说明迁移与回滚方案。
- 接口或查询变更请一并提交 `make generate` 重新生成的契约文件，合入前确保 GitHub Actions CI 全部通过。
