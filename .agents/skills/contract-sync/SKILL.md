---
name: contract-sync
description: Use when adding, changing, or reviewing OpenAPI HTTP endpoints, oapi-codegen strict servers, @stuhelper/sdk typed clients, or cross-repo contract compatibility across StuHelper repositories.
---

# 跨仓接口契约与 `@stuhelper/sdk` 同步

修改任何模块的对外 HTTP 接口时，按以下顺序单向推进，不要手改自动生成的代码。

## 操作步骤

1. **修改提供方 OpenAPI 文件**：在接口所属模块仓库更新 `contracts/*.openapi.json` 或 `contracts/*.openapi.yaml`，写清字段类型、必填项、分页上限、时间格式、`ETag` / `If-None-Match` 缓存头，以及 RFC 9457 `ProblemDetails` 错误码。
2. **生成服务端代码并跑通模块检查**：在提供方工作树运行 `make generate` 生成 `oapi-codegen v2` Strict Server 接口、路由绑定和入参校验代码，然后执行 `GOWORK=off make check`（含隔离 PostgreSQL 集成测试）确认服务端实现与契约一致。
3. **更新 `@stuhelper/sdk`（`stuhelper-sdk-ts`）**：
   - 将提供方最新的 OpenAPI 定义、版本号与完整 40 位提交哈希同步到 `stuhelper-sdk-ts`。
   - 运行生成脚本更新 TypeScript 类型、`openapi-fetch` 请求客户端与 `Valibot`（或编译期静态校验函数）；不要把完整的 OpenAPI JSON 打包进运行时产物，也不要把 `dist/` 目录提交到 Git。
   - 在 `stuhelper-sdk-ts` 运行 `make check` 校验类型、ESM Tree-shaking 导出和运行环境隔离（不引用 `window`、`document` 或 `wx`）。
4. **升级客户端依赖**：
   - `stuhelper-web`、`stuhelper-admin`、`stuhelper-miniprogram` 通过锁定版本的 `@stuhelper/sdk` 调用接口、批量查询合并器与风控验证拦截器。
   - 在受影响的客户端仓库更新 `@stuhelper/sdk` 版本后，运行各自的 `make check` 和相关单测、浏览器测试。
5. **运行跨仓兼容性检查**：在根仓工作树执行以下命令，核对提供方提交来源、文件 SHA-256 摘要、场景映射及 `oasdiff` 接口兼容性：

```bash
node scripts/workspace.mjs contracts
```

## 兼容性处理

- 未对外部应用开放的内部接口重构时，直接将提供方与各客户端同步切到新定义，不保留多余的兼容字段。
- 涉及已发布的外部开放平台接口或跨槽滚动升级时，删除字段、收紧入参或修改错误码前需在跨仓 PR 中写清影响范围与合并顺序。
