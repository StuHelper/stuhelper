---
name: contract-sync
description: Use when adding, changing, or reviewing OpenAPI HTTP endpoints, oapi-codegen strict servers, @stuhelper/sdk typed clients, or cross-repo contract compatibility across StuHelper repositories.
---

# 跨仓接口契约与 `@stuhelper/sdk` 同步

修改任何模块的对外 HTTP 接口时，严格按以下单向契约流转顺序执行，禁止手改自动生成文件，废止向 `stuhelper-web` 和 `stuhelper-admin` 分别复制两份 `contracts/` 目录的旧做法。

## 操作步骤

1. **先改提供方 OpenAPI 契约**：在提供方仓库修改 `contracts/*.openapi.json` 或 `contracts/*.openapi.yaml`，写清字段类型、必填条件、分页上限、时间格式、缓存协商头（`ETag` / `If-None-Match`）以及 RFC 9457 `ProblemDetails` 错误码。
2. **生成 `oapi-codegen v2` Strict Server 并自检**：在提供方工作树运行 `make generate` 生成强类型服务端接口、路由绑定与边界校验代码，再运行 `GOWORK=off make check`（含真实 PostgreSQL 集成测试）确认服务端契约与实现完全一致。
3. **同步单一契约出口 `@stuhelper/sdk`（`stuhelper-sdk-ts`）**：
   - 将提供方最新的 OpenAPI 定义、提供方版本号与完整 40 位 commit SHA 同步至 `stuhelper-sdk-ts`。
   - 运行生成脚本更新全模块 OpenAPI TypeScript 类型、`openapi-fetch` 强类型客户端与 `Valibot`（或编译期生成的静态校验器）；严禁在生产包内嵌完整 OpenAPI JSON，严禁将编译产物 `dist/` 提交进 Git。
   - 在 `stuhelper-sdk-ts` 运行 `make check` 核验类型、ESM Tree-shaking 导出与宿主无关边界（不耦合 `window`/`document`/`wx`）。
4. **消费方锁定 `@stuhelper/sdk` 版本消费**：
   - `stuhelper-web`、`stuhelper-admin`、`stuhelper-miniprogram` 及未来原生多端统一通过锁定版本的 `@stuhelper/sdk` 消费接口类型、客户端、微批 `lookup` 与风控拦截器。
   - 消费方更新 `@stuhelper/sdk` 依赖后，运行各自 `make check` 与受影响的浏览器/单测回归。
5. **运行根仓跨仓兼容性检查**：在根仓工作树执行以下命令，核对提供方提交来源、文件 SHA-256 摘要、场景映射与 `oasdiff` 兼容性：

```bash
node scripts/workspace.mjs contracts
```

## 兼容性与重构约定

- 系统处于未正式运营阶段时，按项目约定直接推进提供方与消费方同批切换至最终干净契约，不保留冗余过渡字段或双份快照。
- 若存在已发版组件或外部开放平台消费者，删除字段、收紧入参、修改错误码或调整默认排序前须在跨仓 PR 写明影响范围、合并顺序与联调提交组合。
