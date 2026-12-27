# 共享 Rust 纯计算内核规范

本文定义公开核心仓共享 Rust 纯计算内核的职责边界、Cargo 工作区拓扑、Phase 1A 与 Phase 2 的准入模块，以及永久禁止进入 Rust 的模块清单。

## 1. 职责边界与单一算法来源原则

移动端与 Web 共享计算层遵循以下划分原则：

- **异步准备确定性纯计算规则**由单一 Rust 计算内核实现，经薄 C ABI 供 Flutter 原生端调用，经裸 WebAssembly 线性内存接口供微信小程序与 Web 调用。
- **高频同步 UI 绘制、组件状态、本地化排版与平台交互**留在各端宿主薄适配层（Flutter / 微信 WXML+WXSS / Vue）。
- **按平台完成制品验收后再删除重复副本**：凡经本规范准入、完成跨端黄金向量校验的模块，**在任一目标平台删除原有 TypeScript 或 Dart 生产算法副本之前，该平台必须先完成对应原生动态/静态库或 WASM 制品的真实链接、宿主装配、运行时加载与设备验收**（状态：`required`，Phase 1A/1B）。严禁在 Android、iOS 或 OpenHarmony NEXT 的原生库尚不可用时提前删除 Dart 实现。

## 2. Open-Core 独立 Cargo Workspace 与防符号冲突

公开核心仓维护独立的 Rust 工作区，不引用下游仓库（状态：`required`，Phase 1A）：

```text
stuhelper/
├── rust-toolchain.toml          # 锁定稳定版工具链与 wasm32-unknown-unknown 目标
├── Cargo.toml                   # workspace 仅包含公开核心 crate
├── Cargo.lock                   # 公开核心独立锁定依赖
└── crates/
    ├── stuhelper-core-rs/       # 纯计算逻辑库（rlib），零宿主与网络依赖
    ├── stuhelper-core-ffi/      # 原生 C ABI 导出层（cdylib / staticlib）
    └── stuhelper-core-wasm/     # 裸 WebAssembly 导出层（cdylib）
```

### 许可证与特性开关约束

- **许可证**：公开核心仓新增的自研 Rust crate 统一沿用本仓库既有 **`AGPL-3.0`** 许可证；引入的第三方纯计算依赖须满足宽松开源许可（如 `MIT`、`Apache-2.0`、`BSD-3-Clause`）并登记于 [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md)。
- **`ffi-exports` 默认特性与最终符号核验**：若纯计算库 crate 自身承载导出封装，所有 `#[no_mangle] pub extern "C"` 符号必须受默认特性 `ffi-exports` 控制（或独立拆分在 `stuhelper-core-ffi` 中）。下游工作区复用 `stuhelper-core-rs` 时以 `default-features = false` 引入；同时由于 Cargo 特性统一（feature unification）可能导致其他传递路径重新开启默认特性，构建校验必须对最终解析的依赖特性及产出二进制的导出符号表（`nm` / `readelf`）执行实测核验，杜绝 iOS 静态库链接期的 `duplicate symbol` 错误。
- **禁止依赖列表**：公开核心 Rust 工作区的 `Cargo.lock` 禁止引入 `tokio`、`async-std`、`reqwest`、`hyper`、`ureq`、`image`、文件监听或任何网络/持久化数据库运行时依赖。

## 3. 公开核心 Phase 1A 本阶段必须实现的模块

### 3.1 Wiki Flat-AST 结构校验、索引与语义块切分（`wiki_index_v1`）

Go 后端 `backend/internal/domains/wiki/markdown.go` 解析 Markdown 并投影安全树。Web Worker 和小程序异步分包使用真实 `wiki.wasm`。Flutter 已装配原生库的宿主可通过 `--dart-define=STUHELPER_CORE_FFI=true` 启用 Worker Isolate 中的 FFI 索引，Linux 测试也可指定 `STUHELPER_CORE_FFI_LIB`。启用 FFI 后加载或校验失败即中止读取。尚未完成目标平台装配和设备验收的宿主保留 Dart 校验路径。

`crates/stuhelper-core-rs/tests/wiki_vectors.json` 存放跨端结构索引和单次、分块 SHA-256 向量。Go 测试同时检查真实 Markdown 投影与测试专用的结构参考结果。Rust、Linux Dart FFI、Dart 校验路径和真实 WASM 比较完整语义块、标题索引和深度。Go 解析根深度为 1，解析深度 64 的引用样例投影为客户端深度 63。客户端根深度为 0，额外用合成结构验证 64 层通过、65 层拒绝。

**核心职责与输出模型**：

```text
WikiStructureIndex
  node_count
  parent[]
  depth[]
  first_child[]
  next_sibling[]
  subtree_end[]
  block_ranges[]
  heading_node_ids[]
  heading_to_block[]
  table_shapes[]
```

1. 单次线性扫描完成连续节点索引、唯一 `document` 根节点、真实前序遍历关系（禁止仅凭 `parent < index` 假设子树连续）、`20,000` 节点上限与深度上限验证。
2. 校验稀疏表格展示放大上限，沿用并锁定现有 `columns * rows.length > 20000` 拒绝边界（源码见 `apps/native/lib/features/wiki/ast_renderer.dart:229`），并补齐跨语言黄金测试向量，防止补齐空单元格导致渲染节点数超出上限。
3. 输出顶层语义块区间、标题到语义块映射（支持 Flutter `SliverList.builder` 虚拟化与两步锚点定位、小程序按窗口分批 `setData`、Web 大文档按需挂载）；允许对超长单个列表或表格继续细分。
4. 支持仅传入结构元数据，避免将大段正文文本、图片地址或身份信息整份复制进入内核；每份已授权修订只计算一次结构索引，禁止在视图重绘周期内重复调用。
5. **宿主侧图片校验边界**：同校、同页、同修订的修订图片清单与 MIME 绑定校验（`revisionImage` / `manifest` 核对）保留在各端宿主层，内核不处理 HTTP 地址或鉴权清单。

**必须通过黄金向量锁定的两项边界差异**：

- **根节点深度口径差异**：Go 后端 `backend/internal/domains/wiki/markdown.go` 在进入根节点时深度自增为 `1`，而现有 Flutter 与小程序渲染器均以根节点深度 `0` 开始。实现 `wiki_index_v1` 时不得直接沿用相同深度数值，须先统一根节点深度定义，并依据 Go 后端实际可生成的 Flat-AST 构造跨语言边界测试向量，明确区分 Markdown 解析深度与投影后节点深度。
- **不可用站内链接的三端既有可见策略**：
  - Web（`apps/web/src/features/wiki/wiki.test.ts:111-149`）：保留不可用 Wiki 链接的纯文本标签，移除交互与嵌套图片；
  - 微信小程序（`apps/miniprogram/src/subpackages/wiki/ast.test.ts`）：显示统一不可用占位文案并隐藏嵌套内容；
  - Flutter 原生端（`apps/native/lib/features/wiki/ast_renderer.dart:177-180`）：渲染统一本地化不可用占位文案 `c.tr('wiki.unavailable')`。
  - Phase 1A 统一结构校验与索引不得擅自更改三端既有的内容可见策略；内核仅输出结构索引与安全操作标记，最终文本展示与跳转仍由各端宿主按既有契约执行。

### 3.2 统一 SHA-256 计算原语（单次与流式）

**引入依据**：提供基于 RustCrypto `sha2`（MIT OR Apache-2.0）的标准单次摘要与流式增量状态机（`init` / `update` / `finalize` / `free`，状态内存占用约百字节级）。

- **Phase 1A 首批调用方**：为公开核心 OIDC PKCE `S256`（以及需要标准 SHA-256 原语的其他调用方）提供统一无状态计算实现，避免引入零调用方的死代码。
- **Web 现状与 Phase 2 移动端上传预检扩展**：后端 `backend/internal/domains/media/uploads.go` 已支持请求体携带 `expected_sha256` 与 `reuse_existing` 实现去重免传。Web 端当前在 `apps/web/src/features/resources/Editor.vue:169-185` 已对 `≤ 16 MiB` 的资料文件通过 `crypto.subtle.digest` 计算摘要并提交去重，超过 `16 MiB` 时跳过摘要直接流式上传；移动端尚未接入，原因在于 Flutter `PickedFile`（`apps/native/lib/platform/file_bridge.dart`）目前仅暴露单次消费的 `Stream<Uint8List>`，未承诺文件可重读。Phase 2 待文件选择接口补齐可重读能力声明、长度与稳定性核验后，再对可重读文件启用 Rust 流式整文件 SHA-256 预检（连续字节流摘要，禁止拼接各分块独立摘要冒充整文件哈希；不可重读文件继续直接流式上传，禁止为此创建明文临时副本）。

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
| **五维评分聚合、推荐档位与宿主 ICU 本地化展示** | 评分统计与平均值聚合位于 Go `backend/internal/domains/reviews/read.go:253-315`（依赖底层物化统计查询），`backend/internal/academic/academic.go` 中的 `academic.Band()` 仅负责推荐档位映射；`packages/client-core/src/display.ts` 与 `rating_display.dart` 为高频同步 UI 映射且依赖宿主 `Intl` / CLDR 数据，迁入 Rust 会导致同步渲染阻塞或引入庞大本地化数据包 |
| **图像编解码与像素降采样（如 `image` crate）** | Flutter `ResizeImage` 与 `ui.instantiateImageCodec` 直接复用平台原生解码能力，无需额外引入图像编解码库体积；若在 Rust 解码再拷贝整帧 RGBA 像素至 Dart 后上传 GPU，可能同时保留额外的完整 RGBA 缓冲区，增加峰值内存与二进制体积 |
| **原生系统能力与 UI 视图层** | 推送、生物识别、安全存储、导航、无障碍与 RTL 排版必须使用 Kotlin/Swift/ArkTS 与宿主 UI 框架 |
| **Go 后端领域逻辑** | 权限、事务锁序、审核状态机、审计日志与 River 异步作业永久由 Go + PostgreSQL 18 承担 |

## 6. 计算任务生命周期与敏感数据清理

- 任何内核调用均须绑定宿主作用域代际（`sessionEpoch`、`cacheEpoch`、`schoolEpoch`、`denialEpoch`、`sensitiveGeneration`、`operationGeneration`）；切校、登出、撤权或页面销毁时，迟到的计算结果必须被丢弃且不得回写状态或缓存。
- 内核模块实行严格惰性加载：应用冷启动（`main()`、`SessionController.start()`、`App.onLaunch()`、Web 首屏入口）期间内核实例化次数必须为 `0`。
- 可复用只读已编译模块代码，但每次涉及受限内容或输入缓冲的计算任务结束后，必须释放或清零对应原生缓冲区与 WASM 线性内存中的敏感区域。
