# 共享 Rust 计算内核

## 1. 什么工作适合放进内核

以 Wiki 为例。页面先确认用户可以读取指定修订，只把节点关系、类型、层级和锚点交给内核。Rust 返回块和标题索引。页面确认账号、学校和修订仍有效，再绘制正文并处理跳转。

新增模块须能用有界输入复现结果，给出需要跨端共享的理由和可比较的测试向量。依赖登录、网络、图片授权、系统交互或排版的步骤留在宿主。Flutter 通过 [C ABI](abi.md) 调用，Web 和微信使用 [WASM](wasm.md)。

移除某个平台的旧实现前，该平台必须通过链接、宿主装配、运行时加载、向量一致性与设备验收。各平台单独记录结果。

## 2. Rust 工作区

公开核心维护独立的 Cargo 工作区（`Cargo.toml`），不依赖外部工作区。

```text
stuhelper/
├── rust-toolchain.toml          # 锁定 Rust，构建脚本选择 wasm32v1-none
├── Cargo.toml                   # workspace 仅包含公开核心 crate
├── Cargo.lock                   # 公开核心独立锁定依赖
└── crates/
    ├── stuhelper-core-rs/       # 纯计算逻辑库（rlib），零宿主与网络依赖
    ├── stuhelper-core-ffi/      # 原生 C ABI 导出层（cdylib / staticlib）
    └── stuhelper-core-wasm/     # 裸 WebAssembly 导出层（cdylib）
```

### 许可证与特性开关约束

- **许可证**：公开核心仓新增的自研 Rust crate 统一沿用本仓库既有 **`AGPL-3.0`** 许可证；引入的第三方纯计算依赖须满足宽松开源许可（如 `MIT`、`Apache-2.0`、`BSD-3-Clause`）并登记于 [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md)。
- `stuhelper-core-rs` 提供纯计算，C 导出位于 `stuhelper-core-ffi`。其他工作区引用计算库时设置 `default-features = false`。核对最终解析的 `ffi-exports` 特性和制品符号表，避免其他依赖重新启用特性，造成 iOS 静态链接时重复定义。
- **禁止依赖列表**：公开核心 Rust 工作区的 `Cargo.lock` 禁止引入 `tokio`、`async-std`、`reqwest`、`hyper`、`ureq`、`image`、文件监听或任何网络/持久化数据库运行时依赖。

## 3. 已接入的计算

### 3.1 Wiki Flat-AST 结构校验、索引与语义块切分（`wiki_index_v1`）

Go 后端 `backend/internal/domains/wiki/markdown.go` 解析 Markdown 并投影安全树。Web Worker 和小程序异步分包使用真实 `wiki.wasm`。Flutter 已装配原生库的宿主可通过 `--dart-define=STUHELPER_CORE_FFI=true` 启用 Worker Isolate 中的 FFI 索引，Linux 测试也可指定 `STUHELPER_CORE_FFI_LIB`。启用 FFI 后加载或校验失败即中止读取。尚未完成目标平台装配和设备验收的宿主保留 Dart 校验路径。

`crates/stuhelper-core-rs/tests/wiki_vectors.json` 存放跨端结构索引和单次、分块 SHA-256 向量。Go 测试同时检查真实 Markdown 投影与测试专用的结构参考结果。Rust、Linux Dart FFI、Dart 校验路径和真实 WASM 比较完整语义块、标题索引和深度。Go 解析根深度为 1，解析深度 64 的引用样例投影为客户端深度 63。客户端根深度为 0，额外用合成结构验证 64 层通过、65 层拒绝。

### 输入与返回格式

`SHWK` v1 输入只包含结构元数据。每份已授权修订准备一次索引，重绘时复用。内核分几次线性遍历校验连续索引、唯一的 `document` 根、真实前序关系和表格规模，再计算子树边界、生成语义块与标题。仅检查 `parent < index` 无法保证子树连续。

序列化实现（`crates/stuhelper-core-rs/src/wiki.rs`）与 TypeScript 读取器（`packages/client-core/src/core-wasm.ts`）使用 `SHWI` v1。多字节字段按小端序编码。

| 区段 | 布局与宿主读到的值 |
|---|---|
| 16 字节头 | 魔数、版本、`maxDepth`、块数和标题数 |
| `blocks` | 每条 12 字节，含 `rootNodeIndex`、`endNodeIndex`、`kind`、`level` 和 `flags` |
| `headings` | 每条有 12 字节固定部分和变长 UTF-8 锚点。`nodeIndex` 定位标题，`blockIndex` 指向所在块，`level` 表示标题层级 |

子树边界供内部计算。宿主只从上述输出构造 `WikiStructureIndex`，用它实现 Flutter 列表与两步锚点定位、小程序分窗更新或 Web 按需挂载。输入和输出各限 4 MiB，最多 20,000 个节点、64 层深度。稀疏表格按展开后最多 20,000 个单元校验，可在 Flutter 渲染器（`apps/native/lib/features/wiki/ast_renderer.dart`） 搜索 `columns * rows.length`。

### 由宿主决定的可见性

图片仍须匹配当前学校、页面、修订和清单中的 MIME。遇到无权打开的站内链接时，[Web 测试](../../apps/web/src/features/wiki/wiki.test.ts)要求保留纯文本标签、移除交互和嵌套图片。[小程序](../../apps/miniprogram/src/subpackages/wiki/ast.test.ts)与 Flutter 显示本地化的不可用占位并隐藏嵌套内容。结构索引不授予读取或跳转权限。

### 3.2 单次与流式 SHA-256

计算库使用 RustCrypto `sha2`，支持单次摘要和 `init → update → finalize → free` 流程。流式路径对连续文件字节计算整文件摘要。服务端收到 `expected_sha256` 和 `reuse_existing` 后决定是否允许免传。

| 客户端 | 实际路径 |
|---|---|
| [微信小程序](../../apps/miniprogram/src/subpackages/resources/upload.ts) | 不超过 16 MiB 且支持 `WXWebAssembly` 时尝试 WASM 流式预检。拿到摘要才申请免传。超限、能力缺失或预检失败时正常上传，用户取消时终止 |
| Web（`apps/web/src/features/resources/Editor.vue`） | 不超过 16 MiB 时用 Web Crypto 预检，大文件直接上传 |
| Flutter（`apps/native/lib/platform/file_bridge.dart`） | `PickedFile` 只保证流能读一次，直接上传。可重读能力、长度和内容稳定性验证完成前，不为预检创建明文临时副本。登录 PKCE 仍由 Dart 计算 |

## 4. 公开核心 Phase 2 候选模块（状态：`deferred`）

以下模块仅在对应业务与安全前置条件成立后提交设计卡准入：

1. **当前已授权 Wiki 修订的内存检索**：仅针对当前会话内存中的单份已授权修订执行无状态分段检索与高亮；服务端继续承担跨页搜索、学校/校区/栏目可见性过滤。**严禁**建立跨账号、跨学校或长期持久化的离线 Wiki 全文数据库。
2. **教学周与节次冲突区间投影**：当三端课表需要统一的周次映射、同日课程时间重叠与布局区间计算时，可将纯数值区间投影逻辑迁入计算内核；本地日期与时区解析由各端宿主提供，课程解析、选课资格、冲突最终裁决与 ICS 导出保留在 Go 后端。

## 5. 永久禁止进入 Rust 的模块清单

无论工具链是否就绪，以下模块**永久禁止**迁入客户端 Rust 内核：

| 禁止迁入模块 | 源码位置与技术理由 |
| --- | --- |
| **`SHCE v1` 存储加密与客户端解密** | `backend/internal/objectstore/shce.go` 与 `backend/internal/domains/storage/blobs.go` 属于服务端静态加密与密钥托管边界；向客户端下发对象密钥会破坏交付审计、内容改写与即时撤权模型 |
| **HTTP 客户端、网络栈与异步运行时（Tokio 等）** | 客户端已有统一生成的 `StuHelperApiClient` 与 `@stuhelper/client-core`；引入第二套传输层会破坏 ETag、重试、取消、TLS 策略与微信小程序沙箱兼容 |
| **认证、刷新轮换与会话状态机** | 必须与宿主页面生命周期、安全存储、`TokenFamilyID` 单次并发刷新、`401/403` 清理和路由重建紧耦合 |
| **评分与本地化** | 评课读取（`backend/internal/domains/reviews/read.go`）汇总评分，`academic.Band` 负责档位映射。日期、数字与译文依赖宿主的 Intl 和 CLDR |
| **图像编解码和降采样** | Flutter 使用 `ResizeImage` 与 `instantiateImageCodecWithSize`，避免在 Rust 和 Dart 同时持有整帧 RGBA |
| **原生系统能力与 UI 视图层** | 推送、生物识别、安全存储、导航、无障碍与 RTL 排版必须使用 Kotlin/Swift/ArkTS 与宿主 UI 框架 |
| **Go 后端领域逻辑** | 权限、事务锁序、审核状态机、审计日志与 River 异步作业永久由 Go + PostgreSQL 18 承担 |

## 6. 计算任务生命周期与敏感数据清理

- 任何内核调用均须绑定宿主作用域代际（`sessionEpoch`、`cacheEpoch`、`schoolEpoch`、`denialEpoch`、`sensitiveGeneration`、`operationGeneration`）；切校、登出、撤权或页面销毁时，迟到的计算结果必须被丢弃且不得回写状态或缓存。
- 内核模块实行严格惰性加载：应用冷启动（`main()`、`SessionController.start()`、`App.onLaunch()`、Web 首屏入口）期间内核实例化次数必须为 `0`。
- 可复用只读已编译模块代码，但每次涉及受限内容或输入缓冲的计算任务结束后，必须释放或清零对应原生缓冲区与 WASM 线性内存中的敏感区域。
