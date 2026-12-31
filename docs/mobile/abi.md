# Rust 内核的 C ABI 和 WASM 接口

打开库后先调用 `sh_core_abi_version()`，v1 期望值为 `1`。再读 `sh_core_capabilities()`，位 0 表示 Wiki 索引，位 1 表示 SHA-256。版本不匹配时停止调用。接口选型见[决策记录](decisions.md)的 ADR-004。

## 1. 原生调用

以生成头文件（`crates/stuhelper-core-ffi/include/stuhelper_core.h`）和 Dart 绑定（`apps/native/lib/ffi/core_bindings.gen.dart`）为准。修改 Rust 签名后执行 `make generate`，由 cbindgen 和 ffigen 生成两份文件。核对差异和新增文件，二进制库另行交付。

| `sh_core_` 入口 | 如何判定成功 |
|---|---|
| `abi_version`、`capabilities` | 直接返回 `uint32_t` 版本和 `uint64_t` 能力位 |
| `alloc`、`cancel_token_new`、`sha256_stream_init` | 返回可用指针，失败返回 `NULL` |
| `free`、`cancel_token_cancel`、`cancel_token_free`、`sha256_stream_free` | 返回 `void`，传空指针时无操作 |
| `wiki_index_v1`、`sha256_oneshot`、`sha256_stream_update`、`sha256_stream_finalize` | 返回 `int32_t`，按下表处理错误 |

### 缓冲区和所有权

v1 的长度、容量和回写长度固定为 32 位。按字节显式传长，禁止靠字符串结束符计算长度。结构体用 `#[repr(C)]` 和固定宽度字段，禁止跨边界传递 Rust 容器、切片胖指针和 trait 对象。

```c
int32_t sh_core_wiki_index_v1(const uint8_t *in_ptr, uint32_t in_len,
                              uint8_t *out_ptr, uint32_t out_cap,
                              uint32_t *out_len,
                              const ShCancelToken *cancel_token);
```

1. 调用方提供有效输入和独立的输出区。`out_len` 指向非空、对齐且可写的 4 字节槽，不能与输入或输出重叠。输入输出也要分开。Wiki 输入和输出各最多 4 MiB，结构上限见[内核说明](kernel.md)。
2. 收到 `SH_ERR_BUFFER_TOO_SMALL` 时，按 `*out_len` 给出的所需字节数重新分配并重试。只有计算成功后才解析输出。单次摘要和流式结束只接收 `uint8_t *out32_ptr`、`uint32_t out_cap` 作为输出参数，结果固定为 32 字节。
3. `sh_core_alloc` 申请 1 字节到 8 MiB。用 `sh_core_free` 传回原指针和原申请长度。宿主自行分配的内存由宿主释放。句柄交给对应的释放函数，释放后禁止再用。
4. 流式摘要先调用 `sh_core_sha256_stream_init`，逐块 `update`（每次最多 4 MiB），成功时 `finalize` 一次。成功、取消和出错都要走 `sh_core_sha256_stream_free`。单次摘要输入最多 8 MiB。

### 计算错误码

| 错误码 | 名称 | 语义 |
| ---: | --- | --- |
| `0` | `SH_OK` | 执行成功 |
| `1` | `SH_ERR_CANCELLED` | 任务被取消句柄中止 |
| `2` | `SH_ERR_INVALID_ARG` | 空指针、长度非法或参数枚举越界 |
| `3` | `SH_ERR_LIMIT_EXCEEDED` | 超出节点数、嵌套深度、缓冲区或内存上限 |
| `4` | `SH_ERR_BUFFER_TOO_SMALL` | 输出区不足，按上面的变长或定长规则重试 |
| `5` | `SH_ERR_INVALID_STRUCTURE` | 输入数据结构校验不通过（如非法树或非法编码） |
| `6` | `SH_ERR_ABI_MISMATCH` | 运行时库 ABI 版本与宿主期望不一致 |
| `7` | `SH_ERR_INTERNAL` | 内部逻辑校验失败（以 `Result` 返回，不触发栈展开） |

发布配置使用 `panic = "abort"`。预期的格式、溢出和边界错误须通过返回值交给调用方。`catch_unwind` 无法恢复终止型 panic。评审时核对下标范围、算术和切片边界。现有自动检查覆盖测试、符号与绑定，没有单独的 Clippy 禁用规则。

## 2. 线程与取消时机

可能超过一帧的任务放在 `Isolate.run` 或专用工作 Isolate 中，计算和阻塞入口禁止标注 `isLeaf: true`。

**原生 Wiki 调用**可以借用 `ShCancelToken*`。所有者通过 `sh_core_cancel_token_new` 创建句柄，需要中止时调用 `sh_core_cancel_token_cancel`。句柄内部的 `AtomicU32`（`crates/stuhelper-core-rs/src/cancel.rs`）用 Release 写入、Acquire 读取，工作线程在检查点返回 `SH_ERR_CANCELLED`。宿主不得直接修改标志。所有借用者返回后才调用 `sh_core_cancel_token_free`。

**微信端 Wiki 索引**一次同步执行。WASM 第六个参数是保留位，传 `0`。该接口没有原生取消句柄或 Wiki 步进函数。宿主在加载前后检查信号，返回后复核页面和会话，丢弃过期结果。流式摘要可在分片之间退出。

## 3. Web 和小程序的线性内存

[导出清单](../../spec/mobile/abi.json)包括 `memory` 和 10 个函数，分别负责版本、能力、分配、释放、Wiki 索引、单次摘要与四个流式摘要操作。函数参数和返回值只用 `i32`，不允许宿主导入、WASI 依赖或 Global 导出。按[交付说明](wasm.md)校验最终的 `wasm32v1-none` 文件。

- 初始 16 页（1 MiB），最多 128 页（8 MiB）。申请空间还受现有栈、堆和活动缓冲区限制。可能触发 `memory.grow` 的调用返回后，从 `instance.exports.memory.buffer` 重新构造 `Uint8Array` 或 `DataView`。
- 小程序使用受控 UTF-8 工具，不依赖浏览器全局 `TextDecoder` 或 `URL`。任务结束时先清零敏感区再释放。不可恢复的 Trap 发生后丢弃实例并报告错误。
- 64 位整数用 8 字节小端缓冲区或两个 32 位槽 `(lo_u32, hi_u32)` 传递。超出 JavaScript 安全整数范围的值必须保持分段表示，提前转换为 `Number` 会丢失精度。跨宿主接口不依赖 `BigInt` 或 `i64` 互操作。
