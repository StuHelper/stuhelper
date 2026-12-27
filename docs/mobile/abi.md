# 跨端二进制接口（C ABI 与 WASM 线性内存 ABI）规范

本文定义公开核心共享 Rust 计算内核对外暴露的两层薄二进制接口：面向 Flutter（Android / iOS / OpenHarmony NEXT / Linux 测试）的**版本化 C ABI**，以及面向微信小程序与 Web 的**裸 WebAssembly 线性内存 ABI**。两层接口共用同一份 Rust 纯计算核心实现。

## 1. 选型依据：为何拒绝 `flutter_rust_bridge` 与 `wasm-bindgen`

本架构明确采用 `extern "C"` + `cbindgen` + `ffigen` + `dart:ffi` 与裸 `wasm32-unknown-unknown` 线性内存接口（状态：`required`，Phase 1A），拒绝将 `flutter_rust_bridge` 或 `wasm-bindgen` 作为核心计算内核的默认桥接方案：

| 被放弃方案 | 放弃的技术依据 |
| --- | --- |
| **`flutter_rust_bridge`** | 1. 强绑定 Flutter 构建钩子、过程宏与桥接运行时版本，在多目标构建矩阵（尤其 `oh-3.50.0-preview` 与 Hvigor 工具链）上容易引入打包和升级兼容性风险；<br>2. 携带异步调度器与序列化运行时会扩大原生二进制体积与审查面；<br>3. 本项目只需要少量、确定性的无状态纯计算接口，不需要跨语言对象代理或双向异步流。 |
| **`wasm-bindgen`** | 1. 默认生成的 JavaScript 胶水代码依赖 `new URL(..., import.meta.url)`、`TextDecoder`、`WebAssembly.instantiateStreaming` 等浏览器宿主特性，会触发微信小程序 AST 全局变量门禁（`scripts/check-weapp-globals.mjs`）并在微信 JSCore 运行失败；<br>2. 迫使维护原生 C ABI 与 `#[wasm_bindgen]` 两套接口定义，破坏单一接口契约并增加外部引用（`externref`）等非 MVP 特性风险。 |

## 2. 统一版本化 C ABI 规范（Flutter / `dart:ffi`）

### 2.1 命名空间、版本查询与头文件生成

- 公开核心全部导出符号统一使用 `sh_core_` 前缀，并强制导出版本、能力、内存与取消句柄管理函数：
  - `uint32_t sh_core_abi_version(void);`
  - `uint64_t sh_core_capabilities(void);`
  - `uint8_t* sh_core_alloc(uint32_t byte_len);` / `void sh_core_free(uint8_t* ptr, uint32_t byte_len);`
  - `ShCancelToken* sh_core_cancel_token_new(void);` / `void sh_core_cancel_token_cancel(ShCancelToken* token);` / `void sh_core_cancel_token_free(ShCancelToken* token);`
  - 流式 SHA-256 逐函数接口：`ShSha256Ctx* sh_core_sha256_stream_init(void);` / `int32_t sh_core_sha256_stream_update(ShSha256Ctx* ctx, const uint8_t* chunk_ptr, uint32_t chunk_len);` / `int32_t sh_core_sha256_stream_finalize(ShSha256Ctx* ctx, uint8_t* out32_ptr, uint32_t out_cap);` / `void sh_core_sha256_stream_free(ShSha256Ctx* ctx);`
- 唯一契约产物为 `cbindgen` 生成的 C 头文件（`crates/stuhelper-core-ffi/include/stuhelper_core.h`）与 `ffigen` 生成的 Dart 绑定（`apps/native/lib/ffi/core_bindings.gen.dart`）。两者由 `make generate` 确定性生成并提交至版本库，通过 `git diff --exit-code` 防止漂移；二进制动态/静态库文件不进入 Git 源码树。
- ABI 主版本号变更属于不兼容变更，加载器在首次打开库时必须校验 `sh_core_abi_version() == EXPECTED_ABI_VERSION`，版本不匹配直接失败，禁止隐式保留已移除旧版本的兼容垫片。

### 2.2 类型系统、缓冲区与内存所有权

1. **固定宽度基础类型与 C 布局结构**：`#[repr(C)]` 跨边界结构体字段一律使用固定宽度类型（`int32_t`、`uint32_t`、`uint64_t`、`uint8_t`），避免 32 位目标（如 `armeabi-v7a`）与 64 位目标（`arm64` / `x86_64`）之间因结构体对齐与字段宽度差异产生 ABI 偏差。若缓冲区长度参数使用 `size_t`，须明确 `size_t` 随目标平台位宽变化（32 位平台为 4 字节、64 位平台为 8 字节），并在入口按 `uint32_t` 有界上限校验长度。严禁跨边界暴露 Rust `String`、`Vec`、trait object、切片胖指针或默认布局结构体。
2. **显式长度缓冲区**：所有字节输入输出均采用显式长度参数——输入使用 `(const uint8_t* ptr, size_t len)`（或固定宽度 `uint32_t`），定长摘要输出（如 32 字节 SHA-256）使用 `(uint8_t* out_ptr, size_t out_cap)`（无 `out_len` 回写参数），变长输出使用 `(uint8_t* out_ptr, size_t out_cap, size_t* out_len)`，禁止依赖以 `\0` 结尾的隐式 C 字符串长度推断。
3. **单一内存所有权**：遵循「谁分配、谁释放」原则：
   - 优先由调用方预分配定长或有界输出缓冲区；
   - 必须由内核返回变长结果、取消句柄或流式状态句柄（如 `ShSha256Ctx*`）时，成对提供 `*_new`/`*_init` 与 `*_free`，释放函数对空指针必须安全无操作，测试矩阵须覆盖空指针、越界长度与释放后不可复用约束。
4. **严格输入输出上限**：每项操作在 `spec/mobile/abi.json` 的 `operations` 清单中明确声明参数布局、返回布局、输入输出上限与句柄释放规则（例如 `sh_core_wiki_index_v1` 限制 20,000 节点、64 层深度与 20,000 表格单元）；超过上限时，返回 `ShErrorCode` 的操作返回相应错误码，返回指针的分配与句柄构造函数遵循各自的 `NULL` 失败约定，禁止无界内存分配。

### 2.3 统一整型错误码、指针构造函数语义与 `panic = "abort"` 边界

按函数类别明确区分返回与错误处理语义（具体逐函数签名与错误约定同步定义在 `spec/mobile/abi.json`）：

- **内存分配与不透明句柄构造函数**（`sh_core_alloc`、`sh_core_cancel_token_new`、`sh_core_sha256_stream_init`）：返回指针；成功时返回非空指针，分配失败或请求长度越界时返回 `NULL`（不返回 `int32_t` 错误码）。
- **释放与取消通知函数**（`sh_core_free`、`sh_core_cancel_token_cancel`、`sh_core_cancel_token_free`、`sh_core_sha256_stream_free`）：返回 `void`，对空指针安全无操作。
- **只读元信息查询函数**（`sh_core_abi_version`、`sh_core_capabilities`）：无失败路径，直接返回无符号整数值。
- **其余所有可能失败的 C ABI 计算与处理函数**（如 `sh_core_wiki_index_v1`、`sh_core_sha256_oneshot`、`sh_core_sha256_stream_update`、`sh_core_sha256_stream_finalize`）：统一返回 `int32_t` 错误码：

| 错误码 | 名称 | 语义 |
| ---: | --- | --- |
| `0` | `SH_OK` | 执行成功 |
| `1` | `SH_ERR_CANCELLED` | 任务被取消句柄中止 |
| `2` | `SH_ERR_INVALID_ARG` | 空指针、长度非法或参数枚举越界 |
| `3` | `SH_ERR_LIMIT_EXCEEDED` | 超出节点数、嵌套深度、缓冲区或内存上限 |
| `4` | `SH_ERR_BUFFER_TOO_SMALL` | 调用方输出缓冲容量不足（带有 `out_len` 参数的变长输出操作通过 `out_len` 同步写回所需字节数；固定 32 字节摘要输出操作如 `sh_core_sha256_oneshot` 与 `sh_core_sha256_stream_finalize` 无 `out_len` 回写参数，仅返回该错误码并保持固定 32 字节契约） |
| `5` | `SH_ERR_INVALID_STRUCTURE` | 输入数据结构校验不通过（如非法树或非法编码） |
| `6` | `SH_ERR_ABI_MISMATCH` | 运行时库 ABI 版本与宿主期望不一致 |
| `7` | `SH_ERR_INTERNAL` | 内部逻辑校验失败（以 `Result` 返回，不触发栈展开） |

**`Result` 错误返回与 `panic = "abort"` 的明确边界**：

- 所有原生与 WASM 发布配置强制 `panic = "abort"`，确保绝不出现跨越 `extern "C"` 栈帧的未定义栈展开（UB unwinding）。
- 在 `panic = "abort"` 模式下，Rust 不会执行栈展开，`std::panic::catch_unwind` **无法捕获**终止型 panic。因此，对于返回 `ShErrorCode` 的操作，所有可预期的输入错误、边界超限、算术溢出与结构异常都必须通过显式 `Result<T, ShErrorCode>` 与安全切片/checked 运算（配合 Clippy 禁止 `unwrap`/`expect`/未校验下标索引）映射为上述 `int32_t` 错误码返回；返回指针的分配与句柄构造函数（`sh_core_alloc`、`sh_core_cancel_token_new`、`sh_core_sha256_stream_init`）遵循各自的 `NULL` 失败约定；仅在发生违反程序不变量的不可恢复故障时才由 `panic = "abort"` 立即终止进程（在 WASM 中表现为不可恢复 Trap 并销毁实例）。

### 2.4 Dart Worker Isolate、不透明取消句柄与 `isLeaf` 约束

- **禁止在 Flutter UI Isolate 中执行不可控时长的同步计算**：所有可能超过单帧计算预算（`60Hz` 为 `16.67 ms`、`90Hz` 为 `11.11 ms`、`120Hz` 为 `8.33 ms`）的计算（包括 Wiki 结构索引、流式哈希及分片计算）必须通过 `Isolate.run` 或专用计算 Worker Isolate 调用 `dart:ffi`。
- **禁止在阻塞或耗时入口标注 `isLeaf: true`**：Dart FFI 的 `isLeaf` 注解会跳过安全点检查并影响垃圾回收与 Isolate 调度；除纯常数查询（如 `sh_core_abi_version`）外，计算类与可能阻塞的 FFI 入口一律禁用 `isLeaf: true`。
- **线程安全的取消协议（禁止宿主直接写入取消标志内存）**：
  - 严禁将 C 侧 `uint32_t*` 强转为 Rust `AtomicBool` 或由宿主线程直接对共享内存执行非原子写操作（两者大小、有效位模式与跨线程内存序语义均不兼容）。
  - 统一采用**不透明取消句柄** `ShCancelToken*`（Rust 内部持有 `Arc<AtomicU32>` 或由 `Box<AtomicU32>` 管理的显式所有权对象）：宿主线程仅通过 `sh_core_cancel_token_cancel(token)` 以 `Ordering::Release` 置位 `1`，工作线程在循环检查点以 `Ordering::Acquire` 读取并在检测到非零时返回 `SH_ERR_CANCELLED`；所有调用方（含工作线程）结束后再经 `sh_core_cancel_token_free(token)` 释放句柄。
  - 在单线程宿主（如微信小程序 AppService）中，长计算同步提供分片步进接口按预算返回并交由宿主事件循环检查取消状态。

## 3. 裸 WebAssembly 线性内存 ABI 规范（小程序 / Web）

### 3.1 导出约束与零导入表

- 仅导出线性内存 `memory` 与纯 `i32` 参数/返回值的计算函数，必须导出清单与 `spec/mobile/abi.json` 的 `wasmLinearMemoryAbi.requiredExports` 完全一致：`memory`、`sh_core_abi_version`、`sh_core_capabilities`、`sh_core_alloc`、`sh_core_free`、`sh_core_wiki_index_v1`、`sh_core_sha256_oneshot` 以及流式哈希全套接口（`sh_core_sha256_stream_init`、`sh_core_sha256_stream_update`、`sh_core_sha256_stream_finalize`、`sh_core_sha256_stream_free`）。
- **零 `imports` 表**：编译产物不得依赖 WASI、浏览器 API、网络、系统时间、随机数或存储导入；所有输入字节、时间戳与随机熵均由宿主侧按需传入，通过零外部宿主导入消除宿主环境非确定性来源，并结合跨目标测试向量验证计算结果一致。
- **禁止导出 `Global`**：微信小程序 iOS 运行环境（JavaScriptCore）明确不支持导出 `WXWebAssembly.Global`，因此所有 Rust WASM 制品不得依赖或导出全局对象，由二进制校验门禁强制拦截。

### 3.2 线性内存管理、上限与敏感区清零

- **显式初始与最大内存封顶**：项目初期单实例初始线性内存不超过 16 页（`1 MiB`），最大线性内存预算严格封顶在 **128 页（8 MiB）** 以内（具体按模块在 `spec/mobile/wasm.json` 细化上限），不依赖宿主环境无限扩容。
- **内存增长后重新获取缓冲区视图**：每当发生可能触发 `memory.grow` 的分配或计算后，宿主 JavaScript 必须重新从 `instance.exports.memory.buffer` 构造 `Uint8Array` / `DataView` 视图，严禁缓存已分离的旧缓冲引用。
- **UTF-8 编解码不依赖浏览器全局对象**：微信小程序线性内存读写胶水须使用经过验证的纯 JavaScript UTF-8 编解码工具或受控兼容层，不引入自由全局 `TextDecoder` / `URL`。
- **任务结束清零与 Trap 销毁**：涉及受限内容或敏感输入的任务完成后，宿主或内核必须对对应输入输出缓冲区间清零后再释放，防止跨账号或跨页面残留；一旦实例发生不可恢复的 WASM Trap，立即销毁该实例并向调用方返回失败，禁止复用已损毁的线性内存状态。

### 3.3 无 `BigInt` 依赖的大整数传输约定

考虑到部分宿主 JavaScript 运行环境与序列化路径的兼容性以及严格 MVP 指令集最小化原则，凡跨越 WASM 线性内存接口传递 64 位整数或高精度安全整数（范围 `±(2^53 - 1)`）时，统一采用以下两种编码之一，**不依赖** JavaScript `BigInt` 或 WASM-to-JS `i64` 签名互操作：

1. **小端定长字节布局**：写入线性内存中的 8 字节小端定长结构，由宿主通过 `DataView` 或显式高低 32 位位运算读写；
2. **双 32 位参数对（`lo_u32`, `hi_u32`）**：作为两个 `i32` 参数或输出槽位传输，确保全部导出函数签名保持纯 `i32` 形态。
