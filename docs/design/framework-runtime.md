---
type: design
status: Accepted
updated: 2026-12-09
---

# 框架运行与应用入口

## 当前范围

platform 提供模块组合、HTTP 边界、PostgreSQL 18 标准 Outbox、OpenTelemetry 可观测性与远程服务连接。backend 装配持久化业务服务与 Casdoor 会话，`stuhelper-sdk-ts` 统一承载跨端契约，Web、stuhelper-admin 与微信小程序按服务端能力展示八语言入口和错误恢复。各业务的进度和验证见[框架状态](../development/framework-bootstrap.md)。

## 服务端组合与依赖

平台使用 Go、标准 HTTP 服务和 Uber Fx。模块导出 Definition，声明模块标识、接口主版本、必需依赖、可选依赖和能力。私有 backend 的 main 显式导入模块并交给 application.New；platform 的 examples/server 提供公开示例。

Registry 校验业务依赖并确定顺序，Fx 管理启动、回退、停止和进程退出。两者分别处理模块规则与进程生命周期。初始化检查重复标识、能力归属、依赖版本和必需依赖环。存在的可选依赖也须满足声明的接口版本。

必需依赖影响模块基础可用性。可选依赖缺失或暂时不可用时，仅停止在 CapabilityRequires 中声明需要它的能力。例如评价浏览可以继续运行，需要资格结论的发布操作返回暂不可用。

启动失败时 Fx 逆序停止已经启动的模块，失败模块清理自己的部分初始化。停止时先关闭 HTTP 监听并排空请求，再逆序停止模块。启停通过配置和重启生效，数据生命周期由各模块规格管理。

## 健康与远程服务

远程服务连接核对 `/internal/v1/module` 的标识、接口主版本和已批准能力。首轮探测最多等待 200 毫秒；配置、凭据或已识别的协议不兼容使启动失败，网络超时和服务暂时不可达使相关能力进入不可用状态。后台探测继续确认初次超时的服务。

后台默认每 3 秒探测一次，连续失败时退避至最多 30 秒。请求读取健康快照，快照有效期为两倍探测间隔加单次超时。服务凭据文件由探测过程重新读取，支持文件替换后的凭据轮换。探测和服务停止共享可取消的生命周期，公开流量不会增加远程探测次数。

生命周期状态与健康状态分别报告。`/readyz` 检查组合显式声明为 Critical 的模块及其必需依赖；platform 为关键模块。业务服务故障通过能力列表和管理状态呈现，需要该服务的路由返回 `module_unavailable`。

远程连接除 loopback IP 外使用 HTTPS，固定服务地址，拒绝重定向，限制响应大小与等待时间。远端元信息只能确认本地已批准能力。

## HTTP 与身份接口

路由声明模块、所需能力与访问类型。受保护路由使用 Authenticator 和 Authorizer，资源权限由业务 Service 检查。正式 backend 注入 Casdoor OIDC 本地会话。公开示例缺少身份适配器时，受保护入口返回 `identity_unavailable`。

平台生成 request ID 并接入 `OpenTelemetry Go SDK`（`otelhttp`、`otelpgx` 与 `Prometheus` `/metrics`），废除各模块私有 `DiagnosticHook`。错误响应统一采用 RFC 9457 `ProblemDetails`，隐藏原始异常、凭据和远程响应。

响应开始前的 panic 返回结构化 500，开始后的 panic 中止连接。默认监听 `127.0.0.1:8080`，由 `STUHELPER_LISTEN` 调整；`STUHELPER_MODULES` 声明启用模块。

常规受保护读接口在实时鉴权后返回 `Cache-Control: private, no-cache` 与强 `ETag`，命中返回 `304`；热点由 `singleflight` 与 `expirable LRU` 保护。敏感凭据、实名原值与挑战码保留 `no-store`。

启动与停止预算各为 15 秒，读取请求头为 5 秒、请求为 15 秒、写响应为 30 秒。普通 JSON 请求体上限为 1 MiB。能力检查共享最多 2 秒预算，本地 Ready 钩子应为快速内存检查，远程钩子读取缓存。文件上传使用独立接口。

## 契约与应用

提供方维护 OpenAPI 3.1，服务端通过 `oapi-codegen v2` Strict Server Interface 生成路由绑定与入参校验。工作区通过 `oasdiff` 核验跨仓兼容性。

跨端契约与强类型客户端统一收口至 `@stuhelper/sdk`（`stuhelper-sdk-ts`），承载 `openapi-fetch`、`Valibot` 静态校验、`@tanstack/query-core`、`@yornaath/batshit` 与 `403 challenge_required` 挂起重放，废止 Web 与 Admin 双份 `contracts/` 复制。

Web 与 Admin 统一采用 `Vue 3 + TypeScript + Vite + @tanstack/vue-query + Pinia + @vueuse/router + MSW`。Web 原语收口至 `reka-ui` 与 `vue-sonner`；Admin 按 [ADR-0006](../adr/0006-standard-stack-and-admin-architecture.md) 剥离 Vben 重壳，收口为单包 `Ant Design Vue + AdminShell`，详见[依赖维护](../guide/dependency-maintenance.md)。

两端的语言、格式和 RTL 规则由[国际化规格](../spec/internationalization.md)统一管理。页面使用宿主认证传输，并根据能力发现与当前 API 结果展示业务状态。

## 工作区与验证

Mani 统一管理本地独立仓库。Go Workspace 按已检出的 Go 模块生成，各 Go 仓库独立构建。公开应用集成默认使用 develop，手动候选显式传入完整提交 SHA，每轮记录实际组合。backend 正式构建使用 `GOWORK=off`。部署组合和活动版本由 ops 维护。

框架检查覆盖依赖、能力降级、生命周期回退、远程恢复、身份拒绝和契约兼容。浏览器检查使用共享用例验证两端行为和八语言。数据库、会话、事件和迁移按各业务模块验收。
