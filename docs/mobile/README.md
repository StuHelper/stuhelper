# StuHelper 移动端开发索引

| 要解决的问题 | 先看这里 |
|---|---|
| 跑起应用或复现构建失败 | [Flutter](../../apps/native/README.md)、[微信小程序](../../apps/miniprogram/README.md)、[工具链和制品](toolchain.md) |
| 登录恢复、切校、图片预览、文件导出、推送 | [会话与媒体生命周期](runtime.md) |
| 滚动卡顿、页面引擎、RTL 或鸿蒙打包 | [渲染与设备检查](rendering.md)、[OpenHarmony 构建](../../apps/native/docs/openharmony.md) |
| 修改百科索引或上传摘要 | 从[计算边界](kernel.md)开始。Flutter 读 [C ABI](abi.md)，Web 和小程序读 [WASM](wasm.md) |
| 查选型理由或准备发行 | [架构决策](decisions.md)、[设计卡和设备验收](acceptance.md) |

公开核心独立生成、构建、测试和发布。Flutter、Riverpod 和 GoRouter 负责原生端。微信小程序使用 WXML、WXSS、TypeScript、weapp-vite 和 TDesign。两端共享 OpenAPI 契约、设计令牌和八语种词典，业务授权由 Go 服务与 PostgreSQL 裁决。

## 当前实现和待验项目

[规则清单](../../spec/mobile/gates.json)中 42 条规则有 37 条为 `current`。按规则编号检查实现与测试入口，阶段名只用于追溯计划。

| 已有实现和检查 | 发布时还要核对 |
|---|---|
| 启动恢复、刷新协调、交付用途、图片降采样和缓存限额 | 真机冷启动、滚动和内存基线，特别是低内存设备与敏感解码峰值 |
| Rust 工作区、版本化 C ABI、`wasm32v1-none`、Web 静态资源与微信普通异步分包 | 分平台链接、宿主装配、运行时加载和设备结果。逐平台完成验收后再移除旧实现 |
| 43 个微信核心页面均为 WebView，已启用 JS 压缩和模板检查 | Skyline 试点的组件及间接依赖、低版本回退、双面板与阿拉伯语 RTL |
| Kotlin、Swift 的 Pigeon 桥、ArkTS 操作清单与推送绑定接口 | 实际宿主注册、同意前零初始化、在线解绑和设备投递。硬件密钥与生物识别另验 |

## 如何阅读状态

- `current` 表示仓内已有实现和对应的检查入口。`make check-mobile-spec` 核对 `verifierAnchors` 指向的文件与源码片段。测试是否通过要查看实际运行结果。
- `required` 标记已决定、待完成的工作。`experimental` 限定试验范围和回退条件。`deferred` 等待触发条件和设计卡。每个条目只取一个状态。
- `metricKind` 单独说明指标用途。`enforced_limit` 应对应可执行的阈值断言，`baseline` 需有可追溯的测量记录，`target` 是验收目标。只检查模块位置时不能据此推断已经量出字节数。

## 规格与开发约定

### 机器可读规格（`spec/mobile/`）

| 规格文件 | 权威内容 |
| --- | --- |
| [gates.json](../../spec/mobile/gates.json) | 全部移动端约束编号、实施状态、权威文档、自动校验文件与源码锚点以及负例定义 |
| [performance.json](../../spec/mobile/performance.json) | 冷启动、帧率、图片内存、小程序包体、WASM 体积与持续集成耗时预算（区分实施状态 `status` 与指标类别 `metricKind`） |
| [renderers.json](../../spec/mobile/renderers.json) | 公开核心全部 43 个小程序页面的当前渲染模式、演进阶段与 TDesign 组件允许列表及试点前置要求 |
| [platforms.json](../../spec/mobile/platforms.json) | Android、iOS、OpenHarmony NEXT、微信小程序与 Web 的运行基线、版本要求（含 Skyline 实际启用基线）与必测维度 |
| [kernel.json](../../spec/mobile/kernel.json) | 公开核心 Rust 纯计算内核模块清单、阶段划分、特性开关与禁止迁入列表 |
| [abi.json](../../spec/mobile/abi.json) | C ABI 与 WASM 线性内存 ABI 版本、操作参数与上限布局、不透明取消句柄、错误码、内存限制与并发调用约束 |
| [wasm.json](../../spec/mobile/wasm.json) | 公开核心 WASM 分包路径、严格 MVP 禁用提案清单、体积预算、失败策略与 Node VM 完整故障矩阵 |
| [artifacts.json](../../spec/mobile/artifacts.json) | 构建目标三元组、产物形态、完整缓存键要素与校验要求 |

另见[架构说明](../architecture.md)、[研发流程](../workflow.md)和[第三方组件清单](../../THIRD_PARTY_NOTICES.md)。

## 阶段记录

Phase 0A 建立规格与检查时有 36 个页面。Phase 0B 区分生产压缩与真机基线。Phase 1A 和 1B 涉及计算、交付、启动与制品。Phase 2 涉及平台能力和渲染试点。判断某个功能能否发布，须查对应规则和候选包的验收记录。

## 实现边界

1. 禁止引入第二套跨端 UI 框架替代 Flutter 或微信原生小程序。
2. 禁止将 `SHCE v1` 存储解密、HTTP 客户端、Tokio 异步运行时、认证刷新状态机、五维评分聚合、宿主 ICU 日期/本地化格式化、通用图像编解码库（如 `image` crate）、UI 视图层或 Go 后端领域逻辑迁入 Rust。
3. 禁止为微信小程序 WASM 分包设置 `independent: true`，禁止将 `.wasm`/`.wasm.br` 放入主包或通过 Base64 内联到 JavaScript。
4. 禁止全局切换小程序至 Skyline，禁止为迁移兼容性删除权限检查、双 Sheet 约束、RTL 支持或低版本 WebView 回退。
5. 禁止在 Flutter 业务层绕过 `StuHelperApiClient` 发网络请求、直接使用未限制解码尺寸的 `Image.memory` / `MemoryImage`、将 `no-store` 响应写入可复用缓存、将 `memory_only` 或受保护媒体写入明文磁盘（`explicit_export` 仅限已经授权且由用户主动触发的本次受控文件交付并须按规范清理，普通预览、缓存与后台预取一律不得利用该例外），或将本地生物识别当作服务端登录凭据。
6. 禁止要求日常 Dart/TypeScript 开发或标准 Linux CI 安装 Android NDK、Xcode 或 OpenHarmony SDK，禁止应用在运行时从网络下载并执行原生二进制或非随包 WASM 代码。
