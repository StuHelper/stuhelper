---
type: design
status: Accepted
updated: 2026-12-09
---

# 框架运行与应用入口

## 当前范围

`stuhelper-platform` 提供模块注册、HTTP 路由中间件、PostgreSQL 18 公共 Outbox、OpenTelemetry 监控接入和远程模块健康检查。

`stuhelper-backend` 组装各业务服务与 Casdoor 本地会话，`stuhelper-sdk-ts` 提供跨端共享接口客户端，Web、`stuhelper-admin` 与微信小程序按服务端开放能力渲染八语言界面。开发进展见[框架状态](../development/framework-bootstrap.md)。

## 服务端组合与依赖

后端使用 Go 标准 `net/http` 和 Uber Fx。每个模块导出 `Definition`，声明模块 ID、接口主版本、必需依赖、可选依赖和对外能力。私有 `stuhelper-backend` 的 `main` 显式导入所需模块并传给 `application.New`；`stuhelper-platform` 的 `examples/server` 提供公开演示入口。

`Registry` 校验模块依赖关系并计算启动顺序（拦截重复 ID、能力冲突、接口版本不兼容和循环依赖），Fx 负责启动、失败回退和优雅停机。

必需依赖未就绪时模块无法启用；可选依赖缺失或临时故障时，只关闭 `CapabilityRequires` 中声明依赖它的子能力（例如资格服务故障时仍可浏览已有评价，仅暂停新发评价）。

启动中途出错时 Fx 按相反顺序停止已启动模块；收到停机信号时先停止接收新 HTTP 连接并等待在途请求完成，再逆序关闭各模块。模块启停通过修改配置并重启进程生效。

## 健康与远程服务

远程模块连接通过 `/internal/v1/module` 核对模块 ID、接口主版本和已批准能力。启动首轮探测最多等待 200 毫秒：配置错误或协议版本不兼容直接中止启动，网络超时则先将该能力标为暂不可用并由后台继续探测。

后台默认每 3 秒探测一次，连续失败时指数退避至最长 30 秒，每次探测重新读取凭据文件以支持热轮换。业务请求直接读取内存中的健康快照，外部流量不会放大内部探测请求量。

`/healthz` 表示进程存活，`/readyz` 检查标记为 `Critical` 的核心模块（如 `platform`）及其必需依赖是否就绪。普通业务模块故障通过 `/api/v1/system/capabilities` 和管理后台呈现，访问对应路由返回 `module_unavailable`。

远程模块连接除本机 loopback 地址外一律要求 HTTPS，禁止跟随重定向，并严格限制响应体大小与超时时间。

## HTTP 与身份接口

路由统一声明所属模块、所需能力和访问级别。受保护路由先过 `Authenticator` 和 `Authorizer`，具体对象归属由业务 `Service` 检查。正式 `backend` 注入 Casdoor OIDC 本地数据库会话；公开演示服务未配置身份源时，受保护路由返回 `identity_unavailable`。

平台为每个请求生成 `X-Request-ID`，挂载 `OpenTelemetry Go SDK`（`otelhttp`、`otelpgx` 与 `Prometheus` `/metrics`），错误响应统一返回 RFC 9457 `ProblemDetails` 格式，不向外暴露内部堆栈、凭据或上游原始报错。

响应头写出前发生 panic 返回结构化 `500`，响应已开始写出后发生 panic 直接断开连接。服务默认监听 `127.0.0.1:8080`（可通过 `STUHELPER_LISTEN` 覆盖），由 `STUHELPER_MODULES` 指定启用模块。

常规受保护读接口在实时校验会话与权限后，返回 `Cache-Control: private, no-cache` 和基于业务 `revision` 的强 `ETag`（命中 `If-None-Match` 返回 `304`），服务端热点查询通过 `singleflight` 与 `expirable LRU` 合并防击穿；凭据、实名原值、一次性挑战码和错误响应使用 `Cache-Control: no-store`。

启动和停机总时限各为 15 秒，HTTP 读请求头超时 5 秒、读请求体超时 15 秒、写响应超时 30 秒，普通 JSON 请求体上限 1 MiB；大文件上传走独立流式路由。

## 契约与客户端应用

后端模块各自维护 OpenAPI 3.1 文件，用 `oapi-codegen v2` Strict Server Interface 生成服务端路由绑定和入参校验代码，并由根仓 `oasdiff` 检查跨仓接口兼容性。

所有客户端共用 `@stuhelper/sdk`（`stuhelper-sdk-ts`），其中包含全模块生成的 TypeScript 类型、`openapi-fetch` 请求封装、`Valibot` 参数校验、`@tanstack/query-core`、`@yornaath/batshit` 批量查询合并，以及 `403 challenge_required` 验证码挂起重放。

Web 与 `stuhelper-admin` 共用 `Vue 3 + TypeScript + Vite + @tanstack/vue-query + Pinia + @vueuse/router + MSW`。Web 交互原语用 `reka-ui` 和 `vue-sonner`；`stuhelper-admin` 为单包 `Ant Design Vue + AdminShell`（见 [ADR-0006](../adr/0006-standard-stack-and-admin-architecture.md)）。

各端多语言、日期数字格式和阿拉伯语 RTL 排版统一遵守[国际化规格](../spec/internationalization.md)。

## 工作区与验证

本地开发用 Mani 同步多仓库，正式 Go 构建和 CI 检查固定带 `GOWORK=off`。线上部署组合与槽位状态在私有 `stuhelper-ops` 仓库维护。

自动化检查覆盖模块依赖、能力降级、启动回退、远程恢复、未登录拦截、接口兼容与八语言桌面/移动端浏览器回归测试。
