---
name: contract-sync
description: Use when adding, changing, or reviewing OpenAPI HTTP endpoints, SDK types, or client contract snapshots across StuHelper provider and consumer repositories.
---

# 跨仓接口与客户端快照更新

修改模块对外 HTTP 接口或前端 SDK 类型时按以下顺序执行，禁止手改自动生成文件。

## 操作步骤

1. **先改提供方接口定义**：在提供方仓库修改 `contracts/*.openapi.yaml`，写清字段含义、必填条件、分页上限、时间格式和错误码。
2. **重新生成提供方代码并自检**：在提供方工作树运行 `make generate` 与 `GOWORK=off make check`，确认生成代码一致且测试通过。
3. **同步消费方快照**：在需要调用新接口的消费方仓库（如 `web`、`admin` 或 `backend`）更新契约快照、提供方版本号与完整 commit SHA，重新运行消费方的生成命令和 `make check`。
4. **运行跨仓兼容性检查**：在根仓执行以下命令，核对提供方提交来源、文件 SHA-256 摘要、场景映射与 `oasdiff` 兼容性：

```bash
node scripts/workspace.mjs contracts
```

## 兼容性要求

- 新增可选响应字段时，确认仍使用旧版契约的客户端能正常解析响应。
- 删除字段、收紧入参、修改错误码或改变默认排序属于不兼容变更，须在跨仓 PR 说明影响范围、合并顺序和迁移步骤，并按候选提交组合完成联调。
