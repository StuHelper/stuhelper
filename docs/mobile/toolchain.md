# 移动端工具链、构建矩阵与许可证管理规范

本文定义公开核心仓在引入共享 Rust 计算内核与跨端移动端门禁后的工具链版本锁定、日常开发最小依赖设计、`Makefile` 目标分工、制品缓存策略、构建目标与三端原生交叉编译矩阵、容器构建同步与第三方许可证管理要求。

## 1. 工具链锁定与按需依赖分层

公开核心仓的核心工程原则是：**普通业务开发与常规 Linux CI 不得强迫安装 Android NDK、Xcode 或 OpenHarmony SDK**。工具链按变更类型分层按需激活：

| 变更类型 | 本地必需工具 | 触发的构建与验证 |
| --- | --- | --- |
| **Phase 0A（当前）：仅改文档、规格或常规前端/Flutter** | 既有 Go、Node 24、pnpm、`.flutter-version`（`3.50.4`） | `make check-mobile-spec`、`make test-mobile`、`make check`，**零 Rust 工具链依赖** |
| **Phase 1A+：普通改 Dart / TypeScript UI** | 既有前端与 Flutter 工具链 | 命中按内容摘要索引的制品缓存，不重新编译 Rust，不触发移动交叉编译 |
| **Phase 1A+：修改 Rust 纯计算逻辑** | 额外安装 `rust-toolchain.toml` 锁定的 Rust Stable + `wasm32-unknown-unknown`（`wasm32v1-none` 对应 WebAssembly Core 1.0 且默认启用 `+mutable-globals`，仅作为 `#![no_std]` 候选构建路径，仍须通过最终严格 MVP 校验）目标 | `cargo test`、Linux 宿主 `.so` 供 `flutter test` 实际调用 `dart:ffi`、Node 24 原生 Brotli 产出 `.wasm.br` 供 Node VM 实测 |
| **Phase 1A+：修改 C ABI 头文件或导出签名** | 额外使用固定版 `cbindgen` + `ffigen`（依赖 `libclang`） | 执行 `make generate` 重新生成 `.h` 与 `*.gen.dart` 并通过生成差异检查防止漂移（`git diff --exit-code`）；日常未改 ABI 时直接消费已提交的生成文件 |
| **Phase 1A 最小链接 / Phase 1B 正式原生制品发布** | 对应平台的 Android NDK / macOS Xcode / OpenHarmony SDK | Phase 1A 在删除任意平台原有 Dart 生产算法前完成该平台最小原生链接与宿主装配验证；Phase 1B 上线独立按需工作流 `rust-mobile-artifacts.yml` 完成正式制品发布与性能验收 |

### 版本锁定文件（状态：`required`，Phase 1A 引入）

- 根目录 `rust-toolchain.toml` 锁定单一 Rust Stable 版本与所需 WASM 目标组件；如预编译 `std` 导致最终 `.wasm` 无法通过 `wasm-tools validate --features=mvp` 严格 MVP 校验，按 [wasm.md](wasm.md) 评估 `#![no_std]` + `alloc` 候选路径（含明确 `wasm32v1-none` 默认启用 `+mutable-globals`、仍须通过最终严格 MVP 二进制校验的约束）；若锁定 Stable 工具链与预编译 `core` / `alloc` 仍无法产出合规 MVP 二进制，必须中止交付并按工具链评审流程处理。
- 根目录提交 `Cargo.lock`，锁定全部公开核心 Rust 依赖。
- 构建期命令行工具（`cbindgen`、`wasm-tools` 及可选 `wasm-opt`）按固定版本号与架构级 SHA-256 纳入 `scripts/install-tools.sh` 管理；绑定生成环境固定在可复现的 Linux 工具镜像或受控工具目录中。
- 生成的文本契约文件（`.h` 头文件与 `*.gen.dart`）随源码提交并由生成漂移门禁校验；**所有二进制编译产物（`.so`、`.a`、`.xcframework`、`.wasm`、`.wasm.br`）均不得提交进 Git 源码树**。

## 2. `Makefile` 目标与持续集成工作流分工

| 目标 / 工作流 | 生效阶段与状态 | 职责说明 |
| --- | --- | --- |
| `make check-mobile-spec` | Phase 0A（`current`） | 执行 `scripts/check-mobile-spec.mjs` 及其单元测试：校验 `AGENTS.md` 字节预算、文档站内链接与标题锚点、`spec/mobile/` 完整结构校验、真实 `current` 验证锚点、36 页清单与渲染模式一致性以及通用 Open-Core 边界 |
| `make test-mobile` | Phase 0A（`current`）→ Phase 1A 扩展 | Phase 0A 聚合 `check-mobile-spec`、`scripts/p01-weapp-globals.test.mjs`、小程序类型检查/单测/构建（含体积与 VM 门禁）与 `make test-native`；Phase 1A 起纳入宿主 FFI、真实 `.wasm.br` VM 与黄金向量校验 |
| `.github/workflows/mobile-spec.yml` | Phase 0A（`current`） | 轻量工作流，当 `AGENTS.md`、`README.md`、`CONTRIBUTING.md`、`THIRD_PARTY_NOTICES.md`、`Makefile`、`docs/**`、`spec/**`、小程序配置、规格检查与验证脚本或工作流变更时直接调用 `make check-mobile-spec`，填补主 `ci.yml` 忽略纯 `.md` 改动的检查盲区 |
| `.github/workflows/ci.yml` | Phase 0A（`current`） | `verify` 任务同步执行 `make check-mobile-spec` 与 `scripts/p01-weapp-globals.test.mjs`，确保代码与文档改动在完整 CI 中一致受检 |
| `make generate` | `current` → Phase 1A 扩展 | 保留现有设计令牌、`sqlc`、OpenAPI、TS/Dart 客户端与多语言生成；Phase 1A 追加 `cbindgen` 头文件、`ffigen` Dart 绑定与 WASM 导出清单生成并校验连续两次执行无差异 |
| `make kernel-host` | Phase 1A（`required`） | 构建当前 Linux 宿主测试用动态库 `.so` 并输出内容摘要，供 `flutter test` 实际调用 `dart:ffi` |
| `make kernel-wasm` | Phase 1A（`required`） | 构建 `.wasm`，运行 `wasm-tools validate --features=mvp`（或等价 `wasmparser` 配置）校验严格 MVP 特性集、零 `imports`、零导出 `Global` 与内存页上限，通过 Node 24 `zlib` 生成确定性 `.wasm.br` 及制品清单 |
| `make test-kernel` | Phase 1A（`required`） | 运行 Rust 单元测试、黄金向量、非法输入、内存上界及宿主 FFI 与 WASM 逐项比较两端的测试结果 |
| `rust-mobile-artifacts.yml` | Phase 1B（`required`） | 独立按需工作流，仅在 `crates/**`、`Cargo.toml`、`Cargo.lock`、`rust-toolchain.toml` 变更、发版标签或手动触发时运行三端移动交叉编译并输出带 SHA-256 的制品清单 |

## 3. 按内容摘要索引的制品缓存

制品缓存键必须覆盖实际输入内容（包含本地工作区尚未提交的源码改动）以及完整的构建、链接与导出签名参数，禁止仅以 Git 提交哈希作为缓存键，避免开发者或自动化代理修改 `.rs` 或配置后继续误测旧二进制产物：

```text
public_source_digest                   # crates/** 全部源码文件内容摘要（含未提交改动）
root_cargo_toml_digest                 # 根目录 Cargo.toml（workspace 成员与 profile 配置）摘要
cargo_lock_digest                      # Cargo.lock 摘要
build_config_and_cargo_config_digest   # .cargo/config.toml 与构建脚本摘要
linker_and_rustflags_digest            # RUSTFLAGS、链接器与链接参数摘要
rust_toolchain_version                 # rust-toolchain.toml 锁定版本
target_triple                          # 例如 x86_64-unknown-linux-gnu / wasm32-unknown-unknown
target_features                        # 例如 mvp
build_profile                          # release / test
abi_version                            # 导出 C/WASM ABI 主版本号
export_signature_digest                # 生成头文件 stuhelper_core.h 与 WASM 导出清单摘要
generator_versions                     # cbindgen / ffigen 版本
compression_parameters                 # Brotli quality 等压缩参数
```

在标准 `ubuntu-latest` CI 中缓存 `~/.cargo` 与 `target/`，独立记录冷构建耗时与热缓存增量耗时（目标预算见 `spec/mobile/performance.json`）。

## 4. 构建目标与三端原生交叉编译矩阵

完整目标定义记录于 [spec/mobile/artifacts.json](../../spec/mobile/artifacts.json)（状态：`required`，Phase 1A 完成宿主机、WASM 与三端最小链接装配前置，Phase 1B 完成正式按需原生制品流水线）：

| 目标平台 | Rust Target Triple | 产物形态 | 强制校验项 |
| --- | --- | --- | --- |
| **Linux 宿主测试与 CI** | `x86_64-unknown-linux-gnu` | `libstuhelper_core.so` | `cargo test`、`flutter test` 真实 `dart:ffi` 加载、符号与 ABI 版本、黄金向量一致 |
| **Android** | `aarch64-linux-android`（按发行需求扩展 `armeabi-v7a`） | `jniLibs/<abi>/libstuhelper_core.so` | NDK 链接、最小 SDK 兼容、**16 KiB ELF 页对齐校验**、APK/AAB 打包实测与真机调用 |
| **iOS** | `aarch64-apple-ios` + 模拟器目标 | 静态库打包为 `.xcframework` | 通过符号引用表防止 Xcode 死代码裁剪（配合 `DynamicLibrary.process()`）、签名 Release 包真机与模拟器验证 |
| **OpenHarmony NEXT** | `aarch64-unknown-linux-ohos` | `ohos/entry/libs/arm64-v8a/libstuhelper_core.so` | 显式使用 OHOS SDK Clang 与 sysroot 编译；`readelf -h/-d` 与 `nm -D` 校验目标 ABI 及仅依赖 OHOS musl libc；HAP 打包与真机加载验证 |
| **Web / 微信小程序** | `wasm32-unknown-unknown`（或受控 `#![no_std]` MVP 目标） | Web：内容哈希 `.wasm`；小程序：分包 `.wasm.br` | `wasm-tools validate --features=mvp` / `wasmparser` 特性集、零 `imports`、零 `Global` 导出、初始/最大内存页上限、压缩解压原始摘要一致 |

### OpenHarmony NEXT 显式装配约束

如 [apps/native/docs/openharmony.md](../../apps/native/docs/openharmony.md) 所记录，锁定预览分支 `oh-3.50.0-preview` 的 `native_assets/targets.dart` 向构建钩子暴露 `targetOS: OS.linux`。因此 OpenHarmony NEXT 的 Rust 动态库严禁依赖默认构建钩子按 `targetOS` 自动挑选制品，也严禁使用普通 Linux ARM64 `.so` 替代，必须由独立装配流程按 `aarch64-unknown-linux-ohos` 目标清单显式拷贝并执行 ELF 与符号检查。

## 5. 容器镜像构建同步要求

当前公开核心仓库根目录的 `Dockerfile` 在前端构建阶段仅包含 Node.js 工具链（状态：`current`）。一旦 Phase 1A 正式启用 Web 端 `.wasm` 资产，必须在同一阶段（Phase 1A）同步在 `Dockerfile` 中增加独立的 Rust WASM Builder Stage（或消费同版本经摘要校验的构建制品），确保干净检出下 `docker compose build` 与 GitHub CI 的完整构建路径一致，杜绝因本地缓存掩盖容器构建缺失 `.wasm` 的问题（状态：`required`，Phase 1A）。

## 6. 第三方组件与许可证管理

- 公开核心仓全部自研 Rust 模块遵循仓库既有 **`AGPL-3.0`** 协议。
- 所有新增构建期命令行工具与运行时第三方 crate 均须在引入前完成许可证审查，并在 [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md) 中如实登记组件名、精确版本号、许可证及用途（例如 `cbindgen` 为 MPL-2.0 构建期 CLI，不链接进任何运行时产物；`ffigen` 为 BSD-3-Clause；`sha2` 为 MIT OR Apache-2.0；`wasmparser` / `wasm-tools` 为 Apache-2.0 WITH LLVM-exception OR Apache-2.0 OR MIT）。
- 禁止未经许可审查引入 GPL/AGPL 运行时传递依赖或闭源二进制 SDK 进入公开核心仓。
