# StuHelper 移动端混合架构规范索引

本目录定义 StuHelper 公开核心仓在移动端（Flutter 原生应用、微信原生小程序）以及共享跨端纯计算内核（Rust FFI 与 WebAssembly，供原生应用、小程序与 Web 共同调用）上的架构约束、接口规范、构建基线与验收方法。

本目录仅覆盖公开核心仓自身的能力边界与通用扩展契约，不依赖任何下游仓库或外部扩展模块；公开核心仓必须能够脱离下游代码独立启动、生成、构建、测试和发布。

## 状态标签与指标类别定义

本目录与 `spec/mobile/` 中的每条架构约束和能力条目均须标注唯一实施状态，严禁混用复合状态或将尚未实现的代码、尚未建立的构建产物或未经真机实测的性能数字描述为当前已交付事实：

| 实施状态（`status`） | 含义 | 校验要求 |
| --- | --- | --- |
| `current` | 已在当前仓库实现并通过对应自动化检查或测试验证 | 在 `spec/mobile/gates.json` 中指向仓内真实存在的普通文件，并校验文件中实际存在的测试或检查锚点（`verifierAnchors`） |
| `required` | 已确定的正式架构决策，须随对应实施阶段落地并转为 `current` | 明确标注目标阶段与前置条件，不得冒充当前已完成 |
| `experimental` | 允许在受控范围内验证的试验能力，默认不面向全量用户开启 | 须限定开启条件、回退方式与独立观测指标 |
| `deferred` | 已记录演进方向与准入触发条件，当前阶段不实施 | 达到触发条件并提交设计卡后方可转入 `required` |

`spec/mobile/performance.json` 中的性能与体积条目额外通过独立的 `metricKind` 字段区分指标类别，不与实施状态 `status` 混用：

- `enforced_limit`：当前已有自动化门禁强制执行的硬性上限；
- `baseline`：已完成真机或正式构建实测并登记的基线数据；
- `target`：尚未完成实测或待后续阶段达成的工程目标预算。

## 架构层次总览

| 架构层次 | 唯一选型 | 职责与边界 | 当前状态 |
| --- | --- | --- | --- |
| 原生应用 UI / 导航 / 状态 | Flutter（`3.50.4`）+ Riverpod + GoRouter | 业务界面、设计令牌主题、8 语种与阿拉伯语 RTL、表单与无障碍；不引入第二套跨端 UI 框架 | `current` |
| 原生应用渲染引擎 | iOS Impeller/Metal · Android 默认 Impeller（Vulkan/OpenGLES 自动回退） · OpenHarmony NEXT 双制品实测 | 保持平台默认能力与可观测帧时间，禁止全局关闭 Android Impeller 或照搬 Android 自动回退假设至鸿蒙 | `required` |
| 原生应用网络与契约 | 现有 Dio + Retrofit + OpenAPI 3.1 生成客户端 | 唯一传输链路；统一管理认证、刷新轮换、`401/403`、私有强 ETag、`no-store` 与撤权 | `current` |
| 共享纯计算内核 | 公开核心独立 Cargo Workspace（AGPL-3.0）+ 薄版本化 C ABI + 裸 `wasm32-unknown-unknown` 线性内存接口 | 承担经准入的跨端纯计算逻辑；拒绝 `flutter_rust_bridge` 与 `wasm-bindgen`；日常开发与 Linux CI 不依赖移动原生 SDK | `required`（Phase 1A/1B） |
| 小程序与 Web WebAssembly | 统一算法实现：小程序置于专用普通异步分包（`pages: []`，禁止 `independent: true`）`.wasm.br`；Web 采用 Vite 内容哈希 `.wasm` | 主包二进制增量为 `0 B`；网络加载失败可重试且不缓存失败 Promise，环境不支持或二进制校验失败严格拒绝继续执行 | `required`（Phase 1A/1B） |
| 原生系统能力接口 | Kotlin + Swift（Pigeon 生成）+ ArkTS（受控操作清单与序列化向量） | `PushPort`、`LocalAuthenticationPort`、`SecureVault` 扩展；零明文推送、隐私同意后延迟初始化、硬件密钥保护本地凭证；Linux 测试使用内存替身 | `required`（Phase 2） |
| 微信小程序工程与渲染 | 原生 WXML/WXSS/TypeScript + `weapp-vite` + TDesign `1.18.1` + 逐页 `glass-easel`/Skyline | 保持主包 `< 1.2 MiB` 与 `≥ 100 KiB` 预留；先完成 `glass-easel` 前置修复，再逐页试点 Skyline 并保留低版本 WebView 回退 | `required`（Phase 0B–2） |
| 后端与数据事实来源 | Go + Huma v2 / Chi + pgx / sqlc + Goose + River + PostgreSQL 18 | 权限、事务、审核、`SHCE v1` 存储加密与审计的唯一裁决层；禁止使用 Rust 重写 Go 后端 | `current` |

## 分域文档与机器规格对照表

### 文档清单（`docs/mobile/`）

| 文档 | 覆盖主题 |
| --- | --- |
| [runtime.md](runtime.md) | Flutter 冷启动五阶段与刷新协调、惰性时区与词典、四级媒体缓存信任域与 `no-store` 优先级、`401/403` 与 `304 + no-store` 矩阵、交付用途契约、图片降采样与内存配额、Wiki 语义块虚拟化与原生能力接口 |
| [rendering.md](rendering.md) | Flutter 三端 Impeller 渲染策略与帧时间观测；微信小程序 `glass-easel` 前置、基础库与 Skyline 启用基线分离、逐页 Skyline 试点顺序、验证组件及其全部传递依赖、WXSS/WXML 规则与阿拉伯语 RTL 验收 |
| [kernel.md](kernel.md) | 共享 Rust 纯计算内核的职责边界、独立 Cargo Workspace、`ffi-exports` 防符号冲突、Phase 1A/Phase 2 公开核心模块以及永久禁止迁入的模块 |
| [abi.md](abi.md) | 薄版本化 C ABI（`cbindgen` + `ffigen` + `dart:ffi`）与裸 WASM 线性内存 ABI 设计规范、错误码、不透明取消句柄、内存所有权、Worker Isolate 调用约束与大整数编码约定 |
| [wasm.md](wasm.md) | Web 与微信小程序统一算法实现、专用普通异步分包（禁设 `independent: true`）、`packOptions.include`、最终二进制 MVP 校验、失败分层处理与 Node VM 执行真实 `.wasm.br` 门禁 |
| [toolchain.md](toolchain.md) | 工具链版本锁定、日常零移动 SDK 开发流程、`Makefile` 目标分工、按内容摘要索引的制品缓存、构建目标与三端原生交叉编译矩阵、容器镜像构建同步与第三方许可证管理 |
| [decisions.md](decisions.md) | 架构决策记录（ADR-001 至 ADR-008）：背景、唯一决定、备选方案放弃原因与变更触发条件 |
| [acceptance.md](acceptance.md) | 真机性能测试口径、设备验收记录字段模型、功能设计卡 12 项必填模板与两轮独立代码审查清单 |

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

### 关联现有文档

- [架构说明](../architecture.md) 与 [研发流程](../workflow.md)
- [原生端说明](../../apps/native/README.md) 与 [OpenHarmony NEXT 构建和验收](../../apps/native/docs/openharmony.md)
- [微信小程序说明](../../apps/miniprogram/README.md) 与 [第三方组件清单](../../THIRD_PARTY_NOTICES.md)

## 分阶段实施路线图

各阶段与既有业务发布解耦。Phase 0 显式拆分为 **Phase 0A**（规范与机器校验，当前提交完成）与 **Phase 0B**（真机性能基线与生产小程序压缩配置，尚待执行）；本提交仅交付 Phase 0A，不宣称完整 Phase 0 已全部完成。

| 阶段 | 核心目标（公开核心范围） | 关键退出条件 |
| --- | --- | --- |
| **Phase 0A（规范与门禁，当前已交付）** | 建立 `docs/mobile/`、`spec/mobile/`、`scripts/check-mobile-spec.mjs` 及其单元测试、`Makefile` 目标与轻量 CI 工作流；冻结当时 36 个小程序页面基线与真实 `current` 验证锚点 | `make check-mobile-spec` 与单元测试全部通过；全部 `current` 规则映射到仓内真实普通文件及源码锚点；`AGENTS.md` 严格控制在 4 KiB 内；不新增移动原生 SDK 或 Rust 工具链强制要求 |
| **Phase 0B（性能基线采集，尚待执行，`required`）** | 在 Android、iOS、OpenHarmony NEXT 与微信真机按 [acceptance.md](acceptance.md) 采集冷启动、帧率与内存基线并写入 `baseline` 验收记录；配合发行侧落地小程序生产 JS 压缩配置与未压缩来源归属报告 | 产出与提交哈希及制品摘要绑定的脱敏基线验收记录；真机性能对比具备可复现基线，不以目标值充当基线 |
| **Phase 1A（安全修复与计算内核基础实现，`required`）** | 修复 Flutter `304 + no-store` 缺陷，落地 Tier 0 直接解码与统一降采样组件 `ShScopedImage`、`ImageCache` 上限与交付用途契约；落地公开核心 Rust Workspace（Wiki Flat-AST 结构校验/索引/切块 + SHA-256 原语）、薄 C ABI、小程序普通异步分包 `subpackages/core-wasm`、Web 静态 `.wasm` 与 Node VM 执行真实 `.wasm.br` 门禁；为三端原生目标完成至少真实目标链接与最小宿主装配；修复小程序 3 处循环内 `<include>`、`app.wxss` 全局属性选择器与 `ScrollHost` 抽象 | 跨端黄金向量 100% 一致；小程序主包 WASM 二进制增量 `0 B`；冷启动计算内核加载 `0 次`；Node VM 执行真实 `.wasm.br` 与完整故障矩阵负例全部通过；**任一目标平台仅在完成对应原生库或 WASM 制品的真实链接、宿主装配、加载与设备验收后，方可删除该平台原有的 TS/Dart 生产算法副本**；`401/403` 与 `no-store` 敏感内容重显次数为 `0` |
| **Phase 1B（冷启动、虚拟化与正式原生制品流水线，`required`）** | Flutter 冷启动五阶段并行化与单一刷新协调器、`timezone/data/latest_10y.dart` 惰性初始化、词典合并缓存与延迟加载、Android 暗色启动页与 Baseline Profiles、基于 Rust `WikiStructureIndex` 的 `SliverList.builder` 虚拟化与两步锚点定位；上线正式按需 `rust-mobile-artifacts.yml`（Android 16 KiB ELF / iOS XCFramework / OHOS `aarch64-unknown-linux-ohos`）并完成三端性能验收 | 冷启动、帧率与长文档内存满足 `performance.json` 目标口径；正式三端移动原生制品流水线与真机性能验收全部通过；日常 Linux CI 增量耗时满足预算 |
| **Phase 2（原生系统能力、Skyline 试点与内核扩展，`required`）** | 落地 Pigeon（Dart/Kotlin/Swift）与 ArkTS 受控操作清单；按需接入 `PushPort`、`LocalAuthenticationPort` 与受认证 `SecureVault` 扩展；逐页试点微信小程序 Skyline（完成试点页组件前置后按 `votes` → `recent` → `wiki/wiki` → 分块后 `wiki/page` → 根标签页推进）；按需扩展可重读文件契约下的流式上传 `expected_sha256` 预检、当前已授权 Wiki 内存查找与教学周冲突区间投影 | 隐私同意前推送初始化与取号调用次数为 `0`、推送载荷敏感明文为 `0 B`、在线解绑后服务端不再新增投递且本地停止展示并清除角标（明确离线与在途残余风险边界）；生物特征变更 100% 使硬件包装密钥失效；Skyline 试点页帧率改善且低版本 WebView 回退与 `ar-EG` RTL 全部通过 |

## 禁止迁入或引入的事项

以下事项超出本架构允许范围，审查或持续集成阶段出现即拒绝合并：

1. 禁止引入第二套跨端 UI 框架替代 Flutter 或微信原生小程序。
2. 禁止将 `SHCE v1` 存储解密、HTTP 客户端、Tokio 异步运行时、认证刷新状态机、五维评分聚合、宿主 ICU 日期/本地化格式化、通用图像编解码库（如 `image` crate）、UI 视图层或 Go 后端领域逻辑迁入 Rust。
3. 禁止为微信小程序 WASM 分包设置 `independent: true`，禁止将 `.wasm`/`.wasm.br` 放入主包或通过 Base64 内联到 JavaScript。
4. 禁止全局切换小程序至 Skyline，禁止为迁移兼容性删除权限检查、双 Sheet 约束、RTL 支持或低版本 WebView 回退。
5. 禁止在 Flutter 业务层绕过 `StuHelperApiClient` 发网络请求、直接使用未限制解码尺寸的 `Image.memory` / `MemoryImage`、将 `no-store` 响应写入可复用缓存、将 `memory_only` 或受保护媒体写入明文磁盘（`explicit_export` 仅限已经授权且由用户主动触发的本次受控文件交付并须按规范清理，普通预览、缓存与后台预取一律不得利用该例外），或将本地生物识别当作服务端登录凭据。
6. 禁止要求日常 Dart/TypeScript 开发或标准 Linux CI 安装 Android NDK、Xcode 或 OpenHarmony SDK，禁止应用在运行时从网络下载并执行原生二进制或非随包 WASM 代码。
