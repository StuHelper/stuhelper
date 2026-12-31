# Web 与微信小程序的 WASM 交付

## 1. 构建和核对输入

在仓库根目录执行 `make build-core-wasm`。输出位于 `target/stuhelper-wasm/`，包括 `wiki.wasm`、`wiki.wasm.br` 和 `core-wasm.manifest.json`。Web 使用原始文件，微信使用同一文件的 Brotli 压缩版。检查两端是否一致时，比较解压后的摘要。

[构建脚本](../../scripts/build-core-wasm.mjs)从 [wasm.json](../../spec/mobile/wasm.json) 读取 `compilerProfile.target`，与 [abi.json](../../spec/mobile/abi.json) 核对。当前目标是 **`wasm32v1-none`**，使用 `no_std + alloc`。Cargo 锁定发布配置，按 `target-cpu=mvp`、`opt-level="z"`、fat LTO、单个代码生成单元、`panic="abort"` 和符号裁剪构建。

## 2. 如果 MVP 校验失败

1. 先定位失败的最终 `wiki.wasm`，保存编译器、输入摘要和校验日志。排除缓存影响时执行 `FORCE_WASM_BUILD=1 make build-core-wasm`。
2. 核对编译目标、锁定工具链、Cargo 配置和环境覆盖。查看[宿主校验程序](../../crates/stuhelper-core-wasm/examples/validate-mvp.rs)报告的节、指令或导出错误。`WasmFeatures::MVP` 会检查最终字节，目标名称和编译参数本身不能证明合规。
3. 排查额外指令或特性，例如 `memory.copy`、符号扩展、多值、可变全局、引用类型、SIMD、线程、异常及 memory64。构建还要求零导入、零 Global 导出、函数只用 `i32`、单个线性内存初始 16 页且最多 128 页，并核对[导出清单](abi.md)。
4. 仍然失败时停止交付，携日志提交工具链评审。禁止放宽校验、绕过结构检查或恢复重复的 TypeScript 算法。改变特性基线前须有正式决策和各目标设备的证据。

## 3. 微信分包和加载

项目配置（`apps/miniprogram/project.config.json`）会过滤未引用文件，`packOptions.include` 已显式保留压缩模块。发布前在开发者工具的预览包和上传包清单中分别确认文件。使用普通异步分包，`pages: []`。禁止 `independent: true`，该配置不符合当前 weapp-vite 的跨分包导入条件。

```text
dist/subpackages/core-wasm/
├── loader.js
└── wiki.wasm.br
```

1. Wiki 与资料上传分别通过静态字面量的相对 `import()` 触发 `require.async`，先下载 `loader.js`。同步导入不能跨分包。
2. [分包加载器](../../apps/miniprogram/src/subpackages/core-wasm/loader.ts)先检查 `WXWebAssembly` 对象和 `instantiate` 函数，再调用 `WXWebAssembly.instantiate('/subpackages/core-wasm/wiki.wasm.br', {})`。使用代码包根路径，禁止远程 URL、相对路径、反斜杠或放入 `workers/`。
3. 加载器同时接受直接返回的实例和带 `instance` 的对象。验证导出和 ABI 后才发布客户端。并发复用同一次加载，拒绝后清除对应 Promise。

构建步骤用 Node 的 zlib 以 Brotli 质量 11 压缩，压缩后不得超过 32 KiB。禁止通过源码导入二进制或内联 Base64。构建脚本检查主包没有二进制和内核加载器特征串，扫描产物所有 JS（含 `miniprogram_npm`），分别核对七条语言异步依赖和两条内核加载依赖。主包 WASM 字节增量必须为 0。**主包内异步加载代码另限 4 KiB。** 常规小程序构建检查位置和依赖。CI 构建后另跑 [wasm-budget.test.mjs](../../scripts/wasm-budget.test.mjs)，按异步引用找到直接加载内核的主包 JS，按输出文件去重并累计完整字节。测试覆盖恰好 4 KiB 和超出 1 字节。只运行前一项无法得到单项计量结果。

## 4. Web 静态资源

Wiki Worker（`apps/web/src/features/wiki/wiki.worker.ts`）通过 Vite 的 `?init` 加载带内容哈希的静态模块。主入口不预热或内联模块，业务组件仍使用统一客户端。静态服务返回 `application/wasm`，Brotli 传输同时返回 `Content-Encoding: br`。缺少文件时禁止回退到 SPA HTML。在受限 CSP 下按需评估 `wasm-unsafe-eval`，禁止放宽到通用 `unsafe-eval`。

滚动更新时保留旧哈希资源。在旧页面首次打开百科，核对请求状态、MIME、内容摘要与 ABI。移除某个平台的旧算法前，按[计算内核要求](kernel.md)逐平台核对装配、运行、样本和设备记录。WebView 渲染回退独立保留。

## 5. 加载或执行失败时

| 情况 | 当前行为与验收要求 |
|---|---|
| 微信分包网络错误 | 清除失败 Promise，返回网络错误，允许重新加载 |
| 缺少 `WXWebAssembly.instantiate` | Wiki 页面使用 `error.wechat_wasm_unavailable`，不渲染未校验的内容 |
| 系统拦截、文件损坏或 ABI 不符 | 当前页面显示通用 `error.internal` 并停止渲染。细分更新客户端或系统设置的提示仍待实现 |
| 运行时 Trap 或内存超限 | 中止本次操作，清理任务资源。不可恢复的实例必须丢弃，禁止无限重试 |
| 页面失效或用户取消 | 加载前后检查信号。Wiki 索引只同步调用一次，无法在单次执行中抢占。完成后核对作用域，丢弃迟到结果。流式摘要可在分片间中止 |

资料上传的摘要预检是可选优化。缺能力、文件超过 16 MiB 或预检出错时，可按正常流程上传。取消时立即退出。Wiki 结构校验是展示正文的前提。

## 6. 自动检查和设备验收

[Node VM](../../scripts/check-weapp-globals.mjs)在四种隔离环境中屏蔽标准 `WebAssembly`，限制可见分包。宿主只接受已加载分包的登记路径，核对压缩长度与摘要、有界解压、复核原始摘要，再交给 V8 编译和实例化。测试同时覆盖两种实例返回格式。

| 场景 | 证据范围 |
|---|---|
| 冷启动、按需加载与并发 | [构建检查](../../scripts/check-miniprogram.mjs)核对冷启动零加载、首次网络失败、两个并发页面恢复后只实例化一次 |
| 缺能力、策略拦截、文件损坏或超限、ABI 不匹配 | VM 注入故障，核对页面无标题和正文。恢复后验证非法根与超限节点被拒绝 |
| 多次进入与退出 | VM 重复打开并卸载五次，逐次核对活动分配归零 |
| 取消与卸载 | VM 在实例化挂起时调用 `onUnload`，恢复后检查页面上下文、内容和分配计数。[加载单测](../../apps/miniprogram/src/subpackages/wiki/wasm.test.ts)另验取消后不传入树字节 |
| 切校 | 在分包加载中切校，单独核对旧校内容和缓存无回写。该组合仍需在真实压缩包路径验证 |
| 登出 | [页面测试](../../apps/miniprogram/src/subpackages/wiki/page.test.ts)清除会话后检查迟到图片未绘制。另测加载中的真实退出 |
| 401 | 页面测试验证清屏和丢弃图片。另测挂起实例化时凭据失效 |
| 403 | 页面测试区分挑战重试与最终拒绝。另测挂起实例化时撤权 |

设备验收覆盖 Android、iOS（含锁定模式）、鸿蒙微信、Windows 与 macOS 开发者工具及桌面微信。按[渲染规范](rendering.md)分别登记客户端、基础库与实际渲染器。
