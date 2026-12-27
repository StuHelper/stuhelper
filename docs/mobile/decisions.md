# 移动端混合架构决策记录（ADR）

本文以架构决策记录形式固化公开核心仓移动端混合架构的 8 项核心决定、备选方案放弃原因与后续变更触发条件。每条记录明确标注当前实施状态（`current` / `required` / `experimental` / `deferred`）。

---

## ADR-001：保留 Flutter 与微信原生小程序双端分工，不引入第二套跨端 UI 框架

- **状态**：`current`
- **背景**：公开核心仓已经完成基于 Flutter `3.50.4`（Riverpod + GoRouter）的原生应用以及基于原生 WXML/WXSS/TypeScript + `weapp-vite` + TDesign `1.18.1` 的微信小程序，两者共享 OpenAPI 3.1、设计令牌与八语种词典。
- **唯一决定**：继续以 Flutter 承担 Android、iOS、OpenHarmony NEXT 三端移动应用 UI，以微信原生工程承担微信小程序，围绕现有架构深化性能、安全与计算能力统一。
- **备选方案与放弃原因**：
  - 引入 UniApp / Taro / Wevu 等跨端编译框架重写小程序：增加非原生运行时体积、破坏现有原生分包与 AST/VM 门禁，并引入额外维护面。
  - 使用 Kotlin Multiplatform UI / React Native / 为 Android、iOS、OpenHarmony NEXT 分别维护三套独立原生业务 UI：需同时维护多套独立的界面代码与状态逻辑，并破坏现有单一路由元数据与 Golden 布局测试体系。
- **后续变更触发条件**：仅当目标平台终止对现有框架的官方支持且无社区维护分支时重新评估。

---

## ADR-002：Flutter 三端分层 Impeller 渲染策略

- **状态**：`required`（Phase 1A–1B 完善观测与双制品验证）
- **背景**：iOS 在 Flutter `3.50.4` 下已强制 Impeller/Metal；Android 在 API 29+ 自动选择 Impeller/Vulkan 并在驱动异常时自动回退 Impeller/OpenGLES；OpenHarmony NEXT 锁定预览分支 `oh-3.50.0-preview` 同时包含 Impeller/Vulkan 与 Skia/OpenGLES 两条路径，但不具备与 Android 等价的自动回退保证。
- **唯一决定**：iOS 固定采用 Impeller/Metal（当前 SDK 已无受支持的 Skia 切换路径）；Android 维持引擎官方默认选择，禁止在 `AndroidManifest.xml` 全局关闭 Impeller 或在 Dart 维护 GPU 黑名单；OpenHarmony NEXT 产出一份 Impeller/Vulkan 候选 HAP 与一份 Skia/OpenGLES 诊断 HAP 分别实测，所有 UI 视觉效果以 OpenGLES 安全子集为设计下限。
- **备选方案与放弃原因**：
  - 全平台退回 Skia：iOS 已无受支持的 Skia 路径，且会丧失 Impeller 预编译着色器对首帧与滚动抖动的优化能力。
  - 在应用层手写机型/GPU 黑名单：滞后于引擎驱动数据库、维护成本高且容易误判真实渲染后端。
- **后续变更触发条件**：OpenHarmony NEXT 上游正式稳定版确认提供经实测验证的 Vulkan 自动回退机制后，可简化双 HAP 诊断要求。

---

## ADR-003：在 Phase 1A 建立独立 Cargo Workspace 的共享 Rust 纯计算内核并限定严格边界

- **状态**：`required`（Phase 1A / 1B）
- **背景**：源码核查表明 Wiki Flat-AST 结构校验在 Web、小程序与 Flutter 间已存在重复代码及真实校验漂移（Web 遗漏 20,000 节点与 64 层深度硬限制），同时多端存在标准 SHA-256 哈希计算需求；而服务端存储加密 `SHCE v1`、HTTP 传输、会话状态机、五维评分聚合（`reviews/read.go:253-315`）与宿主 ICU 本地化展示与信任域或同步渲染强耦合。
- **唯一决定**：在公开核心建立遵循 `AGPL-3.0` 协议的独立 Cargo Workspace（`crates/stuhelper-core-rs` 等），Phase 1A 优先落地 Wiki Flat-AST 校验/索引/语义块切分与统一 SHA-256 原语，并以 `ffi-exports` 默认特性结合最终导出符号检查避免下游静态链接符号重复；永久禁止将 `SHCE v1` 解密、HTTP/Tokio、认证刷新状态机、五维评分聚合、`display.ts` 宿主 ICU 本地化、图像编解码库（`image` crate）、UI 视图与 Go 后端领域逻辑迁入 Rust。
- **备选方案与放弃原因**：
  - 将 Rust 推迟至远期并在各端继续维护 TypeScript 与 Dart 副本：无法根治跨端校验漂移，且 Wiki 大文档虚拟化仍需重复实现结构索引。
  - 将网络层、状态机或图像编解码一并迁入 Rust：破坏既有单一客户端契约、可能同时保留额外的完整 RGBA 缓冲区从而增加峰值内存，并引入小程序沙箱不兼容风险。
- **后续变更触发条件**：新增其他公开核心纯计算模块（如当前已授权 Wiki 内存检索、教学周冲突区间投影）须提交设计卡并给出跨端重复、安全边界与测试向量证明。

---

## ADR-004：采用薄版本化 C ABI 与裸 WASM 线性内存 ABI，拒绝 `flutter_rust_bridge` 与 `wasm-bindgen`

- **状态**：`required`（Phase 1A）
- **背景**：公开核心计算接口数量少、输入输出边界清晰，需同时支持 Android、iOS、OpenHarmony NEXT、Linux CI、Web 与微信小程序六类运行环境。
- **唯一决定**：原生侧采用 `extern "C"` + 固定宽度类型 + 显式长度缓冲区 + 不透明取消句柄 + 统一整型错误码，配合 `cbindgen` 生成 `.h` 头文件与 `ffigen` 生成 `dart:ffi` 绑定；Web 与小程序侧采用裸 `wasm32-unknown-unknown` 线性内存接口（仅导出纯 `i32` 函数与单一线性内存，零 `imports` 表，零导出 `Global`，64 位整数采用小端字节或双 32 位编码避免依赖 `BigInt`）。
- **备选方案与放弃原因**：
  - `flutter_rust_bridge`：构建钩子与预览版 OHOS/Hvigor 兼容性风险高，增加运行时二进制体积与跨版本升级维护负担。
  - `wasm-bindgen`：默认胶水引入 `URL`、`TextDecoder`、`import.meta.url` 与非 MVP 提案假设，违背微信小程序 AST/JSCore 约束并分裂原生与 WASM 两套接口定义。
- **后续变更触发条件**：仅当跨端共享内核演变为需要高频复杂对象图双向同步、且三端原生与微信基础库生态均稳定兼容高层桥接框架时再评估。

---

## ADR-005：按平台验收后删除纯 TypeScript / Dart 重复副本，采用分层失败处理

- **状态**：`required`（Phase 1A / 1B）
- **背景**：为每个已迁入 Rust 的模块长期保留一套纯 TypeScript 或 Dart 降级副本，会导致新特性与安全边界在双套实现间再次漂移，且增加小程序主包体积与测试矩阵维护成本。
- **唯一决定**：任一目标平台在完成对应原生库或 WASM 制品的真实链接、宿主装配、运行时加载、黄金向量一致性与设备验收后，删除该平台对应的 TypeScript 或 Dart 生产算法副本。失败处理按原因分层：网络/分包拉取失败清除加载中 Promise 并允许用户重试；平台不支持、系统安全策略拦截（如 iOS 锁定模式）、文件损坏或 ABI 不匹配时给出明确诊断提示并严格拒绝继续执行，不接受未校验数据。
- **备选方案与放弃原因**：
  - 保留纯 TypeScript/Dart 自动降级实现：导致持续的双份算法维护成本、主包体积反弹与测试难以证明生产真实执行了 WASM 路径。
- **后续变更触发条件**：若真实设备验收表明某一目标主流用户群体因平台限制大面积无法运行严格 MVP 指令集 WASM，须以实测覆盖率数据提交新 ADR 调整策略。

---

## ADR-006：微信小程序 WASM 置于专用普通异步分包、强制最终二进制 MVP 校验与 Node VM 执行真实二进制

- **状态**：`required`（Phase 1A）
- **背景**：源码核查证实 `weapp-vite@7.16.0` 原生跨分包动态导入明确排除 `independent: true`；微信项目配置开启了 `ignoreUploadUnusedFiles: true`；较新 Rust 工具链与预编译 `std` 可能生成非 MVP WASM 指令；iOS 微信不支持导出 `WXWebAssembly.Global`。
- **唯一决定**：公开核心注册专用普通异步分包 `{ "root": "subpackages/core-wasm", "pages": [] }`（严禁 `independent: true`）；调用方先经 `require.async` 加载分包 `loader.js`，再由包内校验 `WXWebAssembly.instantiate` 后调用 `WXWebAssembly.instantiate('/subpackages/core-wasm/wiki.wasm.br', {})`；在 `project.config.json` 的 `packOptions.include` 保留 `.wasm.br`；最终二进制必须通过 `wasm-tools validate --features=mvp`（必要时采用 `#![no_std]` + `alloc` 路径）；Node VM 门禁屏蔽标准 `WebAssembly` 并使用 Node 原生 Brotli 真实解压运行 `.wasm.br`。
- **备选方案与放弃原因**：
  - 将 `.wasm.br` 放入主包或以 Base64 内联：直接突破主包体积与预留预算。
  - 使用配置 `independent: true` 的分包：与当前 `weapp-vite@7.16.0` 原生 `require.async` 转换条件冲突。
  - 在 Node VM 中用 TypeScript 替身模拟 WASM 计算：无法验证真实二进制、压缩解压、ABI 版本与零导入表约束。
- **后续变更触发条件**：若上游 `weapp-vite` 与微信基础库机制变更或需要启用经过全平台实机验证的新 WASM 特性提案，须先更新 `spec/mobile/wasm.json` 与真机矩阵再调整校验配置。

---

## ADR-007：微信小程序先完成 `glass-easel` 前置，再逐页试点 Skyline

- **状态**：`required`（Phase 1A–2）
- **背景**：公开核心当前 36 个小程序页面全部运行在 WebView；源码扫描确认 3 处 `wx:for` 循环内 `<include>` 会阻塞 `glass-easel`，`app.wxss:242` 包含全局属性选择器，且 TDesign `1.18.1` 复杂表单组件与 Skyline 兼容尚不完整；微信官方将 WebView `glass-easel` 起始版本定为 `3.8.12`，将 Skyline 启用基线定为 Android/iOS 微信 `8.0.40+`（基础库 `3.0.2+`）与鸿蒙微信 `1.0.10+`（基础库 `3.11.3+`）。
- **唯一决定**：分离各项微信基础库与客户端基线；先修复 3 处循环 `<include>`、清理全局 `app.wxss:242` 属性选择器、迁移 `styleIsolation` 至 `.json` 并抽象 `ScrollHost`；再在完成每批试点页的组件替换或真机批准后，按 `votes` → `recent` → `wiki/wiki` → 分块后 `wiki/page` → 根标签页逐页试点 Skyline，保留低版本 WebView 回退且不全局禁用灰度测试；复杂表单与编辑页维持 WebView。
- **备选方案与放弃原因**：
  - 全局在 `app.json` 开启 Skyline：导致 TDesign 表单组件、页面滚动监听、网格布局与阿拉伯语 RTL 出现兼容回归。
  - 放弃全部页面渲染优化：长列表与长篇 Wiki 难以借助按需回收滚动容器改善帧率与内存表现。
- **后续变更触发条件**：当 TDesign 官方发布经真机全量验证的 Skyline 表单组件兼容版本，且 RTL、双 Sheet 与深色模式均通过真机验收后，方可评估表单页迁移。

---

## ADR-008：原生系统能力采用 Pigeon + ArkTS 受控清单，鸿蒙原生库采用显式目标装配

- **状态**：`required`（Phase 1B–2）
- **背景**：Pigeon 支持 Dart、Kotlin、Swift 代码生成，但目前不包含 ArkTS 生成器；同时锁定预览提交的 OHOS Flutter `native_assets/targets.dart` 向构建钩子传递 `targetOS: OS.linux`。
- **唯一决定**：`PushPort`、`LocalAuthenticationPort` 与 `SecureVault` 扩展在 Dart/Kotlin/Swift 侧由锁版本 Pigeon 生成，在 ArkTS 侧由同源受控操作清单与序列化测试向量校验；Linux CI 全部通过内存替身测试 Dart 状态机；OpenHarmony NEXT 的 Rust 动态库绕过默认钩子 OS 探测，显式使用 OHOS SDK Clang/sysroot 编译 `aarch64-unknown-linux-ohos` 并经 `readelf`/`nm` 校验后装配进 HAP。
- **备选方案与放弃原因**：
  - 三端全部继续手写 `MethodChannel`：随着推送与生物识别接口扩展，跨语言字段与错误码更容易发生漂移。
  - 依赖 Dart Native Assets 默认钩子为鸿蒙自动打包 `.so`：受上游 `targetOS: OS.linux` 兼容处理影响，存在错配普通 Linux ARM64 库的实质风险。
- **后续变更触发条件**：当上游 Pigeon 正式支持 ArkTS 或 OpenHarmony Flutter 正式版原生暴露 `OS.ohos` 给构建钩子并通过实机打包回归后，可简化对应适配层。
