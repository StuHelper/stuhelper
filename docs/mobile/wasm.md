# Web 与微信小程序 WebAssembly 交付规范

本文规范公开核心共享 Rust 计算内核在微信小程序（`WXWebAssembly`）与 Web 端（标准 `WebAssembly`）的打包拓扑、严格 MVP 二进制校验、加载时序、失败分层处理以及 Node VM 执行真实 `.wasm.br` 门禁。

## 1. 统一算法实现原则

凡已按 [kernel.md](kernel.md) 迁入共享 Rust 计算内核的算法模块，Web 端与微信小程序端**统一使用同一份 Rust 编译产出的 WebAssembly 二进制**（状态：`required`，Phase 1A）。

- **完成对应平台验收后删除旧实现**：任一目标平台仅在完成真实 WASM（或移动原生库）的链接、宿主装配、运行时加载、黄金向量一致性与设备验收后，方可删除该平台原有的 TypeScript 或 Dart 生产算法副本。
- 不再为已完成迁移与验收的算法保留静默回退的纯 TypeScript 生产副本（避免长期维护两套语义并引发安全校验漂移）。
- 渲染引擎回退（如小程序低版本回退 WebView）与计算内核单一来源相互独立：保留前者，取消后者的重复业务实现。

## 2. 微信小程序专用普通异步分包架构

### 2.1 分包拓扑与禁止 `independent: true`

经实地核查项目锁定的 `weapp-vite@7.16.0`（`createCompilerContextInstance` 中原生跨分包动态导入判断条件明确包含 `!options.independentTarget`），**微信 WASM 异步分包严禁配置 `"independent": true`**。

公开核心使用专用的**普通异步分包**（`pages: []`，沿用现有 `subpackages/locales` 已验证的模式）：

```text
dist/
├── app.js
├── common.js
└── subpackages/
    └── core-wasm/
        ├── loader.js        # 分包内薄加载器，负责调用 WXWebAssembly.instantiate
        └── wiki.wasm.br     # Brotli 11 压缩后的公开核心计算内核
```

- **主包二进制增量必须为 `0 B`**，主包中仅允许存在极轻量的异步调用桩（合计 `≤ 4 KiB`），冷启动期间计算分包加载与实例化次数均为 `0`。

### 2.2 两步加载链与路径约定

不可假设直接调用 `WXWebAssembly.instantiate('/subpackages/core-wasm/wiki.wasm.br', {})` 会自动触发微信下载尚未挂载的分包。必须采用两步调用链：

1. 业务入口使用静态字面量的相对动态 `import()`（由 `weapp-vite` 转换为微信原生 `require.async(...)`）先行加载目标分包的 `loader.js`，确保分包代码包已下载就绪。
2. 由分包内部的 `loader.js` 先校验宿主能力，再执行实例化：

```js
if (
  typeof WXWebAssembly !== 'object' ||
  WXWebAssembly === null ||
  typeof WXWebAssembly.instantiate !== 'function'
) {
  throw new Error('WXWebAssembly.instantiate unavailable')
}
const loaded = await WXWebAssembly.instantiate('/subpackages/core-wasm/wiki.wasm.br', {})
```

3. **路径格式强制约束**：
   - `require.async` 使用相对于当前 JS 模块的静态字面量路径；
   - `WXWebAssembly.instantiate` 必须使用以 `/` 开头的代码包根路径（`/subpackages/core-wasm/wiki.wasm.br`），禁止使用 `./`、`../`、`https://` 外链、Windows 反斜杠分隔符，也禁止置于 `workers/` 目录内（微信打包会丢弃该目录下的非 `.js` 文件）。
4. **统一处理两种返回结构**：微信类型声明与部分运行环境分别返回 `Promise<Instance>` 或 `Promise<{ module, instance }>`，统一在分包 `loader.js` 的单点适配中兼容两种结构，捕获实例化期抛出的安全策略或加载异常，并在校验 `sh_core_abi_version()` 后再对外发布可执行端口。

### 2.3 `weapp-vite` 资产输出与 `project.config.json` 保留

- **禁止**在源码中使用 `import ... from './wiki.wasm.br'`，防止构建器将小体积二进制内联为 Base64 Data URI 或错误提升至主包。
- 通过独立构建步骤将 Rust 产出的 `.wasm` 与确定性 Brotli（Node 24 原生 `zlib.brotliCompressSync` 级别 11）生成的 `.wasm.br` 落盘至分包目标路径，并在打包后校验实际文件名、字节数、压缩前后 SHA-256 与分包归属。
- 由于 `apps/miniprogram/project.config.json` 开启了 `"ignoreUploadUnusedFiles": true` 与 `"ignoreDevUnusedFiles": true`，Phase 1A 引入 `.wasm.br` 时必须在 `packOptions.include` 中显式声明保留 `.wasm.br` 文件，并通过微信开发者工具预览包与上传包清单实测确认二进制未被过滤。

## 3. 严格 MVP 指令集校验与标准库非 MVP 处置路径

Rust 较新工具链在 `wasm32-unknown-unknown` 目标上默认启用了多项后 MVP 提案，且**仅向 `rustc` 传入 `-C target-cpu=mvp` 并不足以保证预编译的 Rust `std` 仅包含严格 MVP 指令**（`std` 随工具链预编译分发，除非无标准库或重建标准库）。

Phase 1A 强制以**最终产出的 `.wasm` 二进制实测校验为准**（状态：`required`）：

1. **构建配置**：`wasm32-unknown-unknown` 目标叠加 `RUSTFLAGS="-C target-cpu=mvp"`、`opt-level = "z"`、`lto = "fat"`、`codegen-units = 1`、`panic = "abort"`、`strip = "symbols"`（可选配固定版本 `wasm-opt -Oz --mvp-features`）。
2. **最终二进制强制校验**：CI 在产出 `.wasm` 后必须执行 `wasm-tools validate --features=mvp`（或等价配置的 `wasmparser::WasmFeatures`）：
   - **明确拒绝全部未经设备矩阵批准的非 MVP 扩展提案**：`simd128`（`simd`）、`threads`、`shared_memory`、`reference_types`、`multivalue`、`bulk_memory`、`sign_extension`、`mutable_globals`、`tail_call`、`exceptions`、`memory64`、`extended_const`、`relaxed_simd`、`gc`；
   - **逐段检查二进制结构**：断言 `imports` 表为空数组；断言不存在导出的 `Global`（满足 iOS `WXWebAssembly` 限制）；断言全部导出函数签名为纯 `i32`；断言线性内存 `initial` 页数与 `maximum` 页数均未超出 `spec/mobile/wasm.json` 规定的模块上限。
3. **预编译 `std` 触发非 MVP 指令的确定性处置路径**：若在锁定工具链下预编译 `std` 导致最终 `.wasm` 出现 `sign-extension`、`bulk-memory`、`multivalue`、`mutable-globals` 等非 MVP 指令并被 `wasm-tools validate --features=mvp` 拒绝，必须切换至 `#![no_std]` + `extern crate alloc` 候选路径并接受同一条最终严格 MVP 二进制校验。须特别注意：`wasm32v1-none` 对应 WebAssembly Core 1.0 且默认启用了 `+mutable-globals`，**仅作为候选构建路径**，不默认等价于严格 MVP，产出二进制仍须通过 `wasm-tools validate --features=mvp`（拒绝 `mutable_globals` 等全部非 MVP 提案）。若锁定的 Stable 工具链与预编译 `core` / `alloc` 仍无法产出合规的严格 MVP 二进制，必须**中止交付**并按工具链评审流程处理（评估受控标准库重建方案，或在完成全平台真机矩阵验证后以正式 ADR 修订特性基线），严禁通过放宽二进制校验器或恢复 TypeScript 重复副本绕过。

## 4. Web 端静态资产交付与滚动发布兼容

Web 端与微信小程序共享同一份 Rust 编译得到的原始 `.wasm` 二进制，按浏览器标准交付（状态：`required`，Phase 1A）：

- **带内容哈希的静态资产**：通过 Vite 静态资产入口按需动态加载带内容哈希的 `.wasm` 文件（禁止在主入口静态加载、禁止自动内联为 Base64、禁止使用固定无哈希文件名导致滚动发布期间旧版 JS 与新版 ABI 错配）。
- **响应头与回退拦截**：静态文件服务须返回 `Content-Type: application/wasm`（仅当明确配置 `Content-Encoding: br` 时方可使用 Brotli 传输，禁止向浏览器发送无对应内容编码头的裸 `.wasm.br`）；拦截 SPA HTML 回退页面误返回给 `.wasm` 请求的情况。
- **Web Worker 与边界约束**：耗时计算在独立 Web Worker 中执行，避免阻塞主线程渲染；继续遵守 `eslint.config.mjs` 禁止业务组件直接调用裸 `fetch` 的约束；在受限 CSP 环境下按需评估 `wasm-unsafe-eval`，禁止放宽至通用 `unsafe-eval`。
- **滚动发布资源池**：若部署链路维护追加式共享静态资源目录（兼容滚动更新期间仍在运行的旧页面），带内容哈希的 `.wasm` 文件须纳入同一共享资源同步机制。

## 5. 失败分层处理（严格拒绝未校验数据）

不同故障原因对应明确的宿主处理策略，任何路径均不得退回第二套业务算法或继续处理未校验数据：

| 失败类别 | 触发条件 | 强制处理策略 |
| --- | --- | --- |
| **网络或分包下载失败** | `require.async` 或静态资源拉取超时、断网、服务异常 | 立即清除加载中的单例 Promise（**严禁缓存已拒绝的 Promise**），展示标准可重试网络提示，允许用户点击重试；不破坏与当前计算无关的界面 |
| **运行环境不支持或系统策略拦截** | `typeof WXWebAssembly !== 'object' \|\| WXWebAssembly === null \|\| typeof WXWebAssembly.instantiate !== 'function'`、`WebAssembly` 不可用，或实例化调用被 iOS 锁定模式等系统安全策略拒绝 | 展示明确诊断提示（引导升级微信版本或检查系统安全设置），停止依赖该计算内核的当前操作，不崩溃且不跳过校验 |
| **文件缺失、解压损坏或 ABI 不匹配** | `.wasm.br` 缺失、Brotli 解压失败、`sh_core_abi_version()` 不符或特性校验失败 | 记录脱敏故障分类，销毁实例并拒绝进入计算路径，提示更新客户端或重新进入，禁止无限自动重试 |
| **运行时 Trap 或内存超限** | WASM 执行触发不可恢复异常或超出内存上限 | 立即销毁实例与任务句柄，向调用方返回失败，防止后续调用复用已损坏线性内存 |
| **作用域失效或主动取消** | 登出、切校、撤权、页面卸载或 `AbortSignal` 触发 | 取消后续分片并丢弃迟到结果，清零敏感内存区，确保活动句柄数归零 |

## 6. Node VM 真实 `.wasm.br` 执行门禁与故障矩阵

公开仓的 `make build-core-wasm` 采用 `wasm32v1-none`、`no_std` 和 `alloc`。锁定工具链的 `wasm32-unknown-unknown` 构建曾产生 `memory.copy`，即使未生成 DataCount 段也无法通过 MVP 校验。现由宿主 `wasmparser` 按 `WasmFeatures::MVP` 校验每次最终产物，压缩预算为 32 KiB。`scripts/check-miniprogram.mjs` 在四种隔离环境中检查实际产物和页面。

1. **AST 全局禁令扩展**：`checkWeappGlobals` 新增禁止自由全局 `WebAssembly`（小程序代码只允许经 `WXWebAssembly` 访问），并在 `runWeappModes` 沙箱上下文中显式屏蔽 Node 原生 `WebAssembly`，防止加载胶水误走浏览器路径；另设隔离测试验证在缺少 `TextDecoder`、`TextEncoder`、`fetch`、`URL` 时加载器仍可工作。
2. **执行真实二进制的微信运行环境模拟**：
   - 维护真实分包加载状态集合 `loadedPackages`：冷启动仅主包可用，仅当经 `require.async` 成功加载分包后才登记该分包根路径；同步 `require` 继续禁止跨分包。
   - `WXWebAssembly.instantiate(pkgPath, imports)` 仅接受构建清单中已声明的包内根路径，依次执行断言：目标分包已在 `loadedPackages` 中就绪 → 校验压缩包体积与 SHA-256 → 使用 Node 原生 `zlib.brotliDecompressSync`（带 `maxOutputLength` 上限）解压真实 `.wasm.br` → 校验解压后 SHA-256 → 用外层保存的 V8 `WebAssembly.compile` 验证零 `imports` 表与零 `Global` 导出 → 实例化并断言 `sh_core_abi_version()` 匹配 → 分别覆盖直接返回 `Instance` 与返回 `{ module, instance }` 两种结构。
   - 模拟宿主绝不自行实现任何业务算法，所有结果必须由真实编译的 Rust 二进制计算得出。
3. **全量 JS 异步依赖扫描与分类白名单**：异步依赖检查必须扫描**构建产物中的全部 JS 文件**（含主包、所有分包与 `miniprogram_npm`），不得仅抽查入口文件；继续独立精确断言 7 条公开语言异步边不增不减，同时单独显式声明 `subpackages/core-wasm/loader.js` 的合法异步边来源、静态字面量目标与数量。
4. **必须覆盖的完整 9 项故障矩阵测试**（同步登记于 `spec/mobile/wasm.json`）：
   - **冷启动零加载**：应用冷启动完成时，WASM 分包加载次数与实例化次数均为 `0`；
   - **按需定向加载**：首次进入目标业务页时仅加载目标分包，不连带加载其他无关计算分包；
   - **并发加载复用**：同一时刻多次并发请求加载同一模块时，仅执行一次 `require.async` 与一次实例化并复用单例；
   - **弱网失败后重试恢复**：首次令 `require.async` 抛出网络错误，断言未缓存失败 Promise 且页面呈可重试态，二次恢复后 Wiki AST 校验全部通过；
   - **能力缺失或安全策略拦截拒绝执行**：令 `WXWebAssembly` 缺失或 `instantiate` 抛出安全策略异常，断言进程不崩溃且未校验树绝不被渲染呈现；
   - **ABI 版本不匹配拒绝执行**：返回不匹配的 `sh_core_abi_version()`，断言实例被拒绝发布并安全停止；
   - **压缩或二进制损坏拒绝执行**：篡改 `.wasm.br` 字节触发 Brotli 解压或编译失败，断言不崩溃且不进入业务渲染；
   - **取消与撤权禁止回写**：计算或加载途中触发 `AbortSignal`、切校、登出或 `401/403`，断言迟到结果被丢弃且不回写状态或缓存；
   - **反复进出句柄归零**：连续重复进入、计算并退出目标页面后，活动句柄与线性内存分配计数归零。
5. **跨平台真机补齐**：Node VM 可验证二进制正确性、调用时序与生命周期，但不能替代微信 Android、iOS（含锁定模式核查）、鸿蒙微信（`3.7.0+` 常规与 `1.0.10+`/`3.11.3+` Skyline）、Windows/macOS 开发者工具与桌面微信的真机验收。
