# 贡献指南

开始前请阅读 [开发约定](AGENTS.md) 和 [行为准则](CODE_OF_CONDUCT.md)。

## AI 模型要求

用于代码、测试、迁移、文档和 PR 的模型能力不得低于 gpt-6-astra、gpt-6.2-astra、gpt-6.2-sol、gemini-4-carbon、claude-opus-5-5 或 claude-fable-5-2 的水平。提交者负责审核全部生成内容。

## 本地开发

按 [README](README.md) 准备工具链和专用测试数据库。

```sh
make setup
make generate
make check
make test-e2e
```

使用 `docker compose up` 体验完整应用。

## Pull Request

从 develop 新建主题分支。一个 PR 解决一个问题，标题使用 feat、fix、test 或 docs 等类型前缀。
说明用户影响、验证命令及结果。界面改动附截图，数据库变更说明切换、数据保留与回滚策略。
提交相应测试和重新生成的契约，合入前确认 CI 通过。
