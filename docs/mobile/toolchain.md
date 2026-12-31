# 移动端构建与制品核验

## 1. 按任务准备工具

只查文档和规格需要 Git 检出、Make 与 Node 24。改计算内核再安装 rustup，重新生成绑定还需要 libclang。常规开发与 Linux CI 无需安装 NDK、Xcode 或 OpenHarmony SDK。全仓版本和数据库准备见[开发环境](../../README.md#开发与测试)。

| 任务 | 运行入口 | 需要核对的结果 |
|---|---|---|
| 文档与规格 | `make check-mobile-spec` | 指定的 18 份文档及锚点、8 份规格、规则引用、43 个页面、开发约定字节数和 31 个文件的依赖边界 |
| Rust 和宿主库 | `make test-rust-core` | 锁定依赖运行 Rust 和 FFI 测试，编译本机动态库，检查导出、特性和制品校验脚本 |
| Web 与小程序内核 | `make build-core-wasm` | 构建或验证缓存的 `wiki.wasm` 及压缩文件，把原始模块复制到 Web 生成目录，运行构建脚本测试 |
| Flutter 联调 | `make test-native` | 先准备宿主库，再检查平台桥、分析 Dart 并运行 Flutter 测试 |
| 移动端联调 | `make test-mobile` | 包含规格检查、WASM、小程序类型检查、单测和构建，以及 `test-native` |
| 契约、查询或 ABI 变化 | `make generate` | 生成头文件、绑定、平台桥、词典、设计令牌、sqlc 与 OpenAPI 客户端。按[研发流程](../workflow.md)检查差异和未跟踪文件 |

`test-kernel` 是规划中的聚合入口，当前 [Makefile](../../Makefile) 没有这个目标。按上表选择 Rust、WASM 或移动联调命令。

### 版本与安装来源

- `rust-toolchain.toml` 锁定 Rust 1.101.0。虽然安装了两个 WASM 目标，构建脚本使用 `wasm32v1-none`。依赖版本见 `Cargo.lock`。
- Linux 安装脚本（`scripts/install-tools.sh`）提供 cbindgen 0.29.4、sqlc、actionlint、golangci-lint 和 gitleaks。Flutter 工程锁定 ffigen 20.1.1 和 Pigeon 29.2.0。生成机需要 libclang 开发包。
- 最终 MVP 检查由仓内 `validate-mvp` 调用 wasmparser 完成。安装器不提供 `wasm-tools` 或 `wasm-opt`，另作诊断时自行记录安装来源与版本。
- 生成的头文件和 Dart 绑定随代码提交。`.so`、`.a`、`.xcframework`、`.wasm` 和 `.wasm.br` 由构建流程交付，禁止提交进 Git。

## 2. 从哪里查 CI 结果

常规推送和 PR 的规格检查由 [Mobile Spec](../../.github/workflows/mobile-spec.yml) 按路径触发。手动触发 [CI](../../.github/workflows/ci.yml) 时，`verify` 也会执行 `make check-mobile-spec`。原生库另看 [Rust mobile artifacts](../../.github/workflows/rust-mobile-artifacts.yml)，由对应源码、配置和脚本变更、版本标签或手动操作触发。签名包与真机数据单独验收。

## 3. 区分制品清单和本机缓存

[原生制品检查脚本](../../scripts/check-mobile-artifacts.mjs)记录以下 13 项输入及总摘要。源文件按实际内容计算，包含工作区中尚未提交的修改。

```text
public_source_digest                   # crates/** 全部源码文件内容摘要（含未提交改动）
root_cargo_toml_digest                 # 根目录 Cargo.toml（workspace 成员与 profile 配置）摘要
cargo_lock_digest                      # Cargo.lock 摘要
build_config_and_cargo_config_digest   # .cargo/config.toml 与构建脚本摘要
linker_and_rustflags_digest            # RUSTFLAGS、链接器与链接参数摘要
rust_toolchain_version                 # rust-toolchain.toml 锁定版本
target_triple                          # 例如 aarch64-linux-android
target_features                        # 例如 mvp
build_profile                          # release / test
abi_version                            # 导出 C/WASM ABI 主版本号
export_signature_digest                # 生成头文件 stuhelper_core.h 与 WASM 导出清单摘要
generator_versions                     # cbindgen / ffigen 版本
compression_parameters                 # Brotli quality 等压缩参数
```

[WASM 构建脚本](../../scripts/build-core-wasm.mjs)的本机快速缓存另算 `inputSha256`。它覆盖工作区清单和锁文件、工具链、Cargo 配置、ABI 与 WASM 规格、脚本、各 crate 的 Rust 源码和清单，以及 rustc 与 Cargo 的实际版本、上级目录和 `CARGO_HOME` 中的配置摘要、`wasmBuildSettings` 选出的编译和链接环境（含 `RUSTFLAGS` 与 `CARGO_ENCODED_RUSTFLAGS`）。实际模块路径从 Cargo 报告的唯一 WASM 制品读取。命中时还会复核模块与 ABI 版本、两份文件的长度和摘要、导出及内存限制。

怀疑缓存过旧时运行 `FORCE_WASM_BUILD=1 make build-core-wasm`。标准 CI 尚未配置 `~/.cargo` 与 `target/` 的恢复保存，也未分开记录冷构建和热缓存耗时。相关耗时仍是[预算目标](../../spec/mobile/performance.json)。

## 4. 原生库和宿主验证

| 目标 | 当前工作流产物与检查 | 发行时另验 |
|---|---|---|
| Linux 宿主 | `x86_64-unknown-linux-gnu` 上加载 `libstuhelper_core_ffi.so`，检查 ABI 和共享向量 | 仅作宿主回归 |
| Android | `android-arm64` 包含 `aarch64-linux-android` 的 `libstuhelper_core.so` 和清单。脚本检查 API 24 链接、16 KiB ELF 段对齐、debug APK 内的库和合并清单 | 发行 APK 或 AAB 的架构、摘要、签名和设备调用 |
| iOS | `ios-xcframework` 提供 `StuHelperCore.xcframework`、`StuHelperCore.xcconfig` 和清单。检查 `aarch64-apple-ios` 与 `aarch64-apple-ios-sim` 两个切片和裁剪后的 13 个入口 | 宿主按配套配置链接，用 `DynamicLibrary.process()` 解析，再验签名包和设备 |
| OpenHarmony NEXT | `ohos-arm64` 提供 `aarch64-unknown-linux-ohos` 的 `ohos/entry/libs/arm64-v8a/libstuhelper_core.so` 和清单。用 OHOS SDK 的 Clang 与 sysroot 构建，核对 ELF 目标、依赖和导出 | [两份签名 HAP 的实机加载和渲染](../../apps/native/docs/openharmony.md) |

预览鸿蒙 SDK 的 Native Assets 钩子可能暴露 Linux 目标。按制品清单显式装配，禁止换用普通 Linux ARM64 库。脚本直接解析 ELF，人工复核时可另用 `readelf -h`、`readelf -d` 和 `nm -D`。

## 5. Web 和微信产物

`wasm32v1-none` 产出的原始模块按[WASM 交付规范](wasm.md)验证。Web 发布内容哈希文件，小程序分包使用 Brotli 压缩版。根目录 `Dockerfile` 的 `wasm` 阶段编译并验证，`ui` 阶段复制 `wiki.wasm`。本机 `target/` 和生成的 Web 文件不进入构建上下文。

## 6. 第三方组件与许可证管理

- 公开核心仓全部自研 Rust 模块遵循仓库既有 **`AGPL-3.0`** 协议。
- 所有新增构建期命令行工具与运行时第三方 crate 均须在引入前完成许可证审查，并在 [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md) 中如实登记组件名、精确版本号、许可证及用途（例如 `cbindgen` 为 MPL-2.0 构建期 CLI，不链接进任何运行时产物；`ffigen` 为 BSD-3-Clause；`sha2` 为 MIT OR Apache-2.0；`wasmparser` / `wasm-tools` 为 Apache-2.0 WITH LLVM-exception OR Apache-2.0 OR MIT）。
- 禁止未经许可审查引入 GPL/AGPL 运行时传递依赖或闭源二进制 SDK 进入公开核心仓。
