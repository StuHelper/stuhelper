# 移动端运行时、缓存安全与原生能力规范

本文规范公开核心 Flutter 客户端的冷启动路径、四级媒体与缓存信任域、`Cache-Control: no-store` 最高优先级、`401/403` 与 `304 + Cache-Control: no-store` 响应语义、图片降采样与内存控制、长列表及 Wiki 虚拟化，以及跨平台原生系统能力接口。

## 1. 冷启动五阶段并行化与认证原子性

当前 Flutter 入口（`apps/native/lib/main.dart`）直接执行 `runApp(createStuHelperApp())`，在 `initState` 中异步触发 `SessionController.start()`（状态：`current`）。当前启动路径中，已登录用户恢复依次等待 `GET /api/v1/system/capabilities`、安全存储读取、刷新轮换、`/api/v1/auth/session`、学校列表与本地选校偏好，且课表路径会同步初始化全量时区数据。

### 五阶段启动划分（状态：`required`，Phase 1B）

| 阶段 | 允许执行的工作 | 禁止进入该阶段的工作 |
| --- | --- | --- |
| `S0` | 原生进程启动、Flutter Engine 初始化、必要平台插件注册 | 推送 SDK 初始化、遥测采集、全量业务配置加载 |
| `S1` | Flutter 外壳、当前语言、明暗主题、登录与深链回调监听 | 等待用户资料、学校列表、未读数或业务接口 |
| `S2` | 并行发起 `GET /api/v1/system/capabilities` 与 `SecureVault.read()`（必要时在无个人凭据前提下并行预读公开学校列表；若能力集不含目录则丢弃） | 未完成隐私同意前弹出生物识别或初始化推送；预请求受保护媒体 |
| `S3` | 恢复并轮换令牌、可靠持久化新刷新令牌、复核 `/api/v1/auth/session`、协议同意状态与有效学校 | 基于未经复核的旧用户本地缓存直接渲染业务内容 |
| `S4` | 渲染首屏可见区块，按可见性调度非首屏区块与独立未读数查询 | 首屏前预热全部导航分支、全部媒体、PDF 引擎或计算内核 |

### 并发刷新与会话轮换约束

- **当前实现基线（状态：`current`）**：后端 `backend/internal/appcore/sessions.go` 在检测到旧刷新令牌重放时会吊销整个令牌族（`TokenFamilyID`）；客户端在 `SecureVault` 写入中已保留 `_serial` 串行存储约束。当前客户端存在两处独立刷新入口：启动恢复路径中的 `SessionController._refresh()`（`apps/native/lib/core/session_controller.dart:438,453`）与 Dio 拦截器中的 `StuHelperApiClient._refreshing`（`apps/native/lib/core/api_client.dart:196,867`）。
- **Phase 1B 统一改造（状态：`required`）**：启动并行化实施前，必须将启动恢复刷新与 Dio `401` 刷新由同一个刷新协调器处理，确保全应用同一时刻至多发起一次刷新轮换，并发请求共享一次刷新结果，防止并行 `S2/S3` 阶段出现双路并发刷新触发令牌族吊销。
- 刷新响应必须在新刷新令牌可靠写入 `SecureVault`（保留 `_serial` 串行存储约束）之后，才能对外提交新的访问令牌。
- 恢复流程与显式登录流程共享 `_authSeq`、`sessionEpoch`、`credentialRevision` 与 `_checkSeq` 有效性检查，确保迟到的旧启动任务无法覆盖新登录会话。
- OIDC 系统浏览器回调与推送点击监听在 `S1` 建立，并统一经当前会话与路由状态机仲裁。

### 惰性时区、词典缓存与原生启动层（状态：`required`，Phase 1B）

- **时区初始化与 Dart Isolate 执行单元边界**：
  - 当前课表相关路径存在两处时区入口：`apps/native/lib/features/campus/home.dart:396-399` 与 `apps/native/lib/features/schedule/schedule.dart:14-15`。
  - 将 `package:timezone/data/latest.dart` 替换为体积更小的 `package:timezone/data/latest_10y.dart`，集中至唯一惰性初始化入口，禁止在 `main()` 或 `Widget.build()` 同步路径全量解压时区库。
  - **执行单元约束**：Dart Isolate 各自拥有独立的全局状态；在后台 Isolate 中调用 `tz.initializeTimeZones()` 不会自动初始化主 UI Isolate 的时区数据库。实现必须明确初始化与使用位于同一 Isolate——要么将时区换算与课表计算整体放入持有已初始化时区库的 Worker Isolate 并仅返回纯值结果，要么在首帧绘制后、实际进入课表功能时于主 UI Isolate 执行一次惰性初始化。
- **词典合并缓存与延迟加载边界**：
  - 默认语言 `zh-CN` 随首帧加载；其余 7 种语言在本地化委托中按 `(locale, extensionSet)` 缓存不可变合并映射，避免每次查询或重建时重复遍历拷贝词典。
  - 须明确区分**内存词典按需合并缓存**与平台级代码分包（Dart `deferred as`）：Web 可按语言拆分 JS 块，Android 依赖 Play Feature Delivery 延迟组件，而标准 iOS 与 OpenHarmony NEXT 发行包仍将编译后代码随主包分发，因此原生端收益主要来自消除启动期非默认语种的急切初始化与重复合并拷贝。
- **原生启动与发行构建**：
  - Android 补齐暗色启动页（`drawable-night/launch_background.xml` 与 Android 12+ `values-v31/styles.xml`，颜色取自设计令牌生成结果），配置 AndroidX Macrobenchmark 与 Baseline Profiles 覆盖真实业务旅程；
  - 正式发行构建使用 Release AOT 与 `--split-debug-info`；APK 发行构建启用 `--split-per-abi`（具体启动与体积收益以真机对照基准为准，不预设固定加速比例）。

## 2. 四级媒体与缓存信任域及 `no-store` 最高优先级

当前 Flutter `StuHelperApiClient` 已维护按主体、学校、语言与 URI 分区的 128 项 JSON ETag 缓存，并在敏感清理时清理临时文件与 `ImageCache`（状态：`current`）。在扩大内存复用能力前，所有资源与媒体必须按四级信任域分类管理，并严格服从以下最高优先级规则（状态：`required`，Phase 1A）：

### 最高优先级规则（RFC 9111 §5.2.2.5）

1. **服务端 `Cache-Control: no-store` 与交付用途 `memory_only` 永远优先于客户端资源分级**。任何携带 `Cache-Control: no-store` 的 HTTP 响应不得存入任何可复用的 HTTP 缓存、二进制 LRU 或共享 `ImageCache`，也不得用于满足后续其他请求。
2. **现有社区帖子配图归属说明**：当前社区帖子配图接口在 `backend/internal/domains/community/read.go:413-414` 显式声明 `app.CacheNoStore`，且文件流响应 `backend/internal/attachment/stream.go:48-53` 强制发送 `Cache-Control: no-store`。因此**现有社区帖子配图严禁进入可复用的 Tier 1 二进制 LRU**，必须归入 **Tier 0 易失受控内存态**（仅允许当前活动视图在挂载期间短暂持有，离页、切校、切后台或收到失效信号即同步释放）。
3. **Tier 1 二进制 LRU 准入前提**：仅适用于未来经服务端 HTTP 契约明确允许私有复用（非 `no-store`、具备强 ETag 或明确私有缓存策略）的二进制资源。

| 信任域级别 | 适用内容 | HTTP 内存缓存 | 已解码图片缓存 | 明文磁盘 | 失效与清理规则 |
| --- | --- | --- | --- | --- | --- |
| **Tier 0：易失受保护内存态** | 审核附件与原图、匿名反查关联媒体、受限资料预览、Wiki 修订配图、现有社区帖子配图及所有 `Cache-Control: no-store` / `memory_only` 响应 | **禁止复用** | 仅当前活动受控视图经 `ui.instantiateImageCodec` 获取 `Future<ui.Codec>`、`getNextFrame()` 提取 `FrameInfo.image` 直接持有 `ui.Image`（有界预算，**绝不进入共享 `ImageCache`**） | `memory_only` 与普通预览、缓存、后台预取一律**严格禁止**；仅当服务端显式授权 `explicit_export` 且由用户主动触发本次导出时，才允许受控临时文件交付（详见第 4 节） | 离页、切校、切后台、登出、权限变化、`401/403`、取消或异常时同步中止请求并分别调用 `Codec.dispose()` 与 `ui.Image.dispose()` |
| **Tier 1：会话隔离内存态** | 私有目录与课程元数据（含强 ETag 且非 `no-store` 的 JSON）；未来经服务端契约明确允许复用的非 `no-store` 私有二进制资源 | JSON 按 `(sessionEpoch, principal, school, locale, canonicalUri)` 分区；非 `no-store` 二进制使用受控有界内存 LRU | 经 `ShScopedImage` + `ResizeImage` 按需解码，严格绑定当前作用域，失效时驱逐最外层 `ImageProvider` 键 | **禁止新增明文磁盘缓存** | `sessionEpoch`、`cacheEpoch`、`schoolEpoch`、`denialEpoch` 递增、应用进入后台或收到内存压力时同步清空 |
| **Tier 2：可验证公开资源** | 公开头像（后端响应 `public, max-age=0, must-revalidate`）与可验证公开静态资源 | 仅按公开强 ETag 重新验证 | 有界复用，不可视为永不过期副本 | 第一阶段默认关闭，仅公开白名单经隐私验收后评估 | 须支持重新验证与失效淘汰 |
| **Tier 3：随包不可变静态资源** | 应用随包图标、固定插画、测试专用字体 | 不适用 | 允许 | 随包静态资产 | 随应用构建版本更新 |

禁止接入默认将全部 URL 落盘持久化的第三方全局图片缓存插件。

### 作用域代际与不可变读取上下文（状态：`required`，Phase 1A）

保留并明确五类独立失效信号，避免单字段承载多重语义：`sessionEpoch`（会话重建/换号/登出）、`cacheEpoch`（仅使 L1 与可复用缓存失效，不破坏正在进行的合法刷新或挑战）、`schoolEpoch`（切校）、`denialEpoch`（权限变更与业务拒绝）以及 `sensitiveGeneration`（受保护视图清理）。

所有异步媒体与数据消费者在发起读取前捕获不可变上下文：

```text
principal, sessionEpoch, cacheEpoch, effectiveSchool, schoolEpoch,
locale, denialEpoch, sensitiveGeneration, resourceIdentity, resourceRevision
```

- `effectiveSchool` 必须取请求实际授权的学校（兼容路由的 `account`、`current`、`resource` 三类学校作用域）。
- **会话继续有效与禁止旧请求回写分离**：当首个可刷新 `401` 或可处理挑战 `403` 到达响应头时，立即递增 `cacheEpoch` 并清空受影响缓存，同时保持 `sessionEpoch` 与合法会话状态不变；网络返回或解码完成时若捕获的 `cacheEpoch` 已过期，旧请求结果**严禁回写** L1 缓存或共享 `ImageCache`。
- 任何由 `no-store` 响应派生出的计算或解码结果，同样不得写入可复用缓存。
- 由于 `ImageCache.clearLiveImages()` 不会释放其他对象持有的图像引用，各页面与媒体控制器在销毁、离页或切后台时必须主动取消请求、移除图片流监听并释放全部 `ui.Image` 与句柄引用。

## 3. `401/403` 与 `304 + Cache-Control: no-store` 统一响应矩阵

公开核心已验证存在一项待修复缺陷：当前 `apps/native/lib/core/api_client.dart:808-825` 在收到 `304` 且响应头带 `Cache-Control: no-store` 时虽会删除缓存条目，但仍存在返回旧 `entry.data` 的路径；而 `packages/client-core/src/http.ts:828-839` 要求 `!sensitive` 才允许使用缓存实体。Phase 1A 必须统一两客户端语义并补齐并发矩阵测试（状态：`required`）：

| 响应或事件 | L1 缓存与敏感视图 | 会话凭据 | 后续动作 |
| --- | --- | --- | --- |
| 当前请求收到首个可轮换 `401` | 响应头到达即递增 `cacheEpoch` 并清空受影响条目；旧 `cacheEpoch` 在途请求禁止回写缓存 | 保留单次并发共享刷新所需状态（`sessionEpoch` 不变） | 并发请求共享一次刷新结果，成功后重放请求 |
| 当前请求收到可处理挑战的 `403` | 响应头到达即递增 `cacheEpoch` 并清理受影响条目；旧 `cacheEpoch` 在途请求禁止回写缓存 | 保留合法会话身份（`sessionEpoch` 不变） | 仅允许当前挑战事务执行，通过后重放请求 |
| 普通业务 `403` | 立即递增 `denialEpoch`、清理缓存与敏感视图并取消受影响读取 | 保留有效刷新令牌 | 合并主体复核，避免重复触发恢复流程 |
| `/api/v1/auth/session` 拒绝、刷新失败或终态 `401` | 递增 `sessionEpoch`，清空整个会话缓存与敏感视图 | 清除 `SecureVault` 与设备推送绑定 | 重建根路由树，中止全部在途传输 |
| 旧账号、旧学校或旧请求的迟到 `401/403` | 禁止污染新会话状态或回写缓存 | 不修改新会话凭据 | 直接丢弃过期响应 |
| `200 + Cache-Control: no-store` | 删除同键旧缓存条目 | 不变 | 仅当前活动调用方使用，绝不写入复用缓存或生成可复用衍生缓存 |
| `304 + Cache-Control: no-store` | 删除原条目，**禁止**返回旧实体 | 不变 | 允许的 `GET` 最多无条件重取一次，否则返回明确错误 |

## 4. OpenAPI 交付用途契约与明文临时文件管理

当前 Flutter 普通资料下载经 `TemporaryFiles.open` 与 `OpenFilex` 创建临时文件，微信小程序预览文件会取得微信 `tempFilePath`。单纯检查 MIME、文件名或 `Cache-Control: no-store` 响应头不足以证明平台未写入临时明文文件。

Phase 1A 规划在公开核心 OpenAPI 契约中引入由服务端授权与交付流水线最终裁决的**交付用途契约**（状态：`required`，同步登记于 `spec/mobile/gates.json`）：

| 交付用途枚举 | 客户端强制行为 | 与 `Cache-Control: no-store` 的关系 |
| --- | --- | --- |
| `public_cacheable` | 仅允许在 Tier 2 公开缓存白名单规则内按 ETag 验证复用 | 若响应仍携带 `no-store`，以 `no-store` 为准，一律禁止缓存复用 |
| `explicit_export` | 仅在已经服务端授权且由用户主动触发本次导出或外部打开时，允许创建受控临时文件交付系统查看器，并在交付结束、切后台、离页或退出登录时清理应用可控临时目录 | `no-store` 一律禁止缓存复用；带 `no-store` 的 `explicit_export` 响应仅允许完成本次用户主动触发的受控文件交付，严禁用于后续请求复用 |
| `memory_only` | **一律禁止**创建明文临时文件、调用系统外部查看器、分享面板或写入磁盘缓存；仅允许在内存视图内受作用域展示并及时释放 | 强制归入 Tier 0，永不进入共享 `ImageCache`、复用缓存或明文磁盘 |

边界与优先级补充：

1. **`no-store` 一律禁止缓存复用**：任何携带 `Cache-Control: no-store` 的响应不得写入可复用 HTTP 缓存、二进制 LRU 或共享 `ImageCache`。
2. **`memory_only` 一律禁止明文临时文件与外部交付**：无论用户交互路径为何，均不得落盘或交由外部应用打开。
3. **`explicit_export` 仅限已授权且用户主动触发的本次受控文件输出**：并须在交付结束、离页、切后台与退出登录时清理应用可控临时文件。
4. **普通预览、缓存与后台预取一律不得利用显式导出例外**：所有非用户主动导出的图片预览、附件预览、预取或缓存路径均禁止以 `explicit_export` 为由写入明文磁盘。
5. 下游扩展只可收紧交付用途，不得将 `memory_only` 放宽为 `explicit_export`；压缩包等复合交付取成员中最严格的用途。对于小程序端，在未通过独立内存字节读取接口并在目标基础库上验证文件系统行为前，不得宣称相应页面达到无明文临时文件等级。

## 5. 图片降采样、`ImageCache` 配额与内存压力响应

当前 Flutter `ImageCache` 未覆写默认上限（1,000 项、100 MiB）。经源码核查，公开核心仓存在 **3 处** 缺失解码尺寸限制的图像加载点：

| 源码位置 | 当前行为 | Phase 1A 改造归属 |
| --- | --- | --- |
| `apps/native/lib/features/wiki/revision_image.dart:92` | 直接 `MemoryImage(data)`，未限解码尺寸 | Tier 0（`no-store`）：经 `ui.instantiateImageCodec` → `getNextFrame()` 有界直接解码，并显式释放 `ui.Codec` 与 `ui.Image` |
| `apps/native/lib/platform/memory_preview.dart:34` | 直接 `Image.memory(widget.bytes)`，未限解码尺寸 | Tier 0（`no-store` / 审核与受限预览）：经 `ui.instantiateImageCodec` → `getNextFrame()` 有界直接解码，并显式释放 `ui.Codec` 与 `ui.Image` |
| `apps/native/lib/features/catalog/catalog.dart:307` | `Image.memory` 仅设置逻辑显示尺寸 `width: 120, height: 150`，未设解码尺寸 | 按响应头区分：受控降采样解码并纳入统一生命周期管理 |

另有 `apps/native/lib/features/community/posts.dart:262-266` 已指定 `cacheWidth: 720`（不计入缺失降采样位置），但因其后端接口声明 `app.CacheNoStore`，仍须一并迁入统一的 Tier 0 内存生命周期与直接解码管理，避免进入共享 `ImageCache`。

### 强制约束（状态：`required`，Phase 1A）

1. **区分「绝不进入共享 `ImageCache`」与「使用后驱逐」**：
   - 普通 `ResizeImage(MemoryImage(bytes))` 经 `ImageProvider.resolve()` 解析后仍会写入 Flutter 全局 `PaintingBinding.instance.imageCache`。
   - **Tier 0 易失受保护与 `no-store` 图像**（含审核附件、匿名反查、Wiki 修订配图、当前 `no-store` 社区帖子配图）：必须绕过共享 `ImageCache`，遵守完整的 `dart:ui` 解码器与图像生命周期协议：
     1. 异步调用 `ui.instantiateImageCodec(bytes, targetWidth: ..., targetHeight: ...)` 创建有界解码器（返回 `Future<ui.Codec>`）；
     2. 调用 `codec.getNextFrame()` 获取 `FrameInfo`，提取 `FrameInfo.image`（`ui.Image`）交由 `RawImage` 或受控绘制器展示；
     3. 单帧图像在取帧完成后及时调用 `codec.dispose()` 释放解码器；多帧动画图像须明确当前帧 `ui.Image` 与 `ui.Codec` 的所有权及切换帧释放顺序；
     4. 组件销毁、离页、切后台、失效信号触发、取消或解码异常时，分别对尚存的 `ui.Codec` 与 `ui.Image` 调用 `dispose()` 并清空字节缓冲；
     5. 已失效或已取消的异步解码任务即使迟到完成，也必须在 `Future<ui.Codec>` 或 `getNextFrame()` 返回后立即释放所得的 `ui.Codec` 与 `FrameInfo.image`，禁止写入状态或渲染。
   - **Tier 1 / Tier 2 可复用非 `no-store` 图像**：统一经 `ShScopedImage` 结合 `LayoutBuilder` 逻辑尺寸与 `devicePixelRatio` 使用 `ResizeImage`（`ResizeImagePolicy.fit`）限制解码像素；失效或离页时必须驱逐**最外层包装后的 `ImageProvider` 实例键**，禁止仅驱逐内层 `MemoryImage` 导致缓存残留。
2. **禁止业务层直接调用与前置尺寸检查**：保留禁止 `Image.network` / `NetworkImage` 的既有架构测试，所有图像字节 100% 经过 `StuHelperApiClient`；禁止业务层直接调用未限制解码尺寸的 `Image.memory` / `MemoryImage`，对极宽图、极长图和动画图像建立前置尺寸检查与像素上限。
3. **全局缓存与并发预算（目标初值 `metricKind: "target"`，待真机校准，同步记录于 `spec/mobile/performance.json`）**：
   - 主流设备：`ImageCache` 上限 `32 MiB` / `128` 项，敏感图片同时解码预算 `16 MiB`，图片并发解码数 `2`，普通缩略图长边 `≤ 1,024 px`，正文内联图长边 `≤ 1,600 px`。
   - 低内存设备：`ImageCache` 上限 `16 MiB` / `64` 项，敏感图片解码预算 `8 MiB`，并发解码数 `1`，普通缩略图长边 `≤ 720 px`，正文内联图长边 `≤ 1,200 px`。
4. **内存压力回调**：在 `SessionController` 覆写 `didHaveMemoryPressure()`，依次停止预取、取消离屏解码、压缩列表窗口并清空共享内存缓存与 `ImageCache`。

## 6. 长列表与 Wiki 语义块虚拟化

- **分页列表禁止 `shrinkWrap`（状态：`current`）**：当前 `apps/native/test/architecture_test.dart:7-19` 已静态检查 Flutter `lib/` 源码禁止出现 `shrinkWrap: true`。
- **分页列表窗口化与后台分支清理（状态：`required`，Phase 1B）**：为 `Pages<T>` 增加有界分页内存窗口（初始建议 3–5 页可恢复窗口，关闭非必要 `addAutomaticKeepAlives`），在隐藏的 `StatefulShellRoute.indexedStack` 分支中主动释放重型媒体与敏感内容。
- **Wiki 正文虚拟化与两步锚点定位（状态：`required`，Phase 1B）**：
  - 将 `apps/native/lib/features/wiki/ast_renderer.dart` 从一次性递归构建整棵文档子树改为消费共享计算内核产出的顶层语义块（`WikiStructureIndex`），通过 `SliverList.builder` 按视口惰性构建标题、段落、列表、表格与修订图片；超长列表或表格支持进一步细分。
  - 由于虚拟化后离屏标题不存在已挂载的 `GlobalKey.currentContext`，目录跳转、深链与旋转恢复改为**两步锚点定位**：先通过 `anchor -> node -> blockIndex` 索引滚动至目标语义块，待布局稳定后再执行精确偏移校正。
  - 全程保持 `20,000` 节点上限、最大深度 `64` 层、稀疏表格 `columns * rows.length <= 20000` 上限以及宿主侧同校同页同修订的图片校验。

## 7. 原生系统能力接口与 Linux 替身测试策略

公开核心当前已提供 `SecureVault`（Android AES-GCM Keystore、iOS 非同步本机 Keychain、OHOS `AssetVault` 调用 Asset Store Kit）、`FilePickerPort`、`ExternalAuthLauncher` 与 `DeepLinkReceiver`（状态：`current`）。系统推送与硬件生物识别规划在 Phase 2 经统一接口接入（状态：`required`）。

### 三类平台接口

| 接口 | 核心职责 | 公开核心默认实现 |
| --- | --- | --- |
| `PushPort` | 查询平台支持、请求通知授权、获取/监听注册令牌、分发通知点击、停用与清理角标 | 可独立运行的无厂商配置实现 + 内存替身（Fake） |
| `LocalAuthenticationPort` | 查询生物识别能力与硬件密钥可用性、发起带用途绑定的本地确认、取消确认 | 平台适配器 + 内存替身（Fake） |
| `SecureVault`（扩展） | 保持现有刷新令牌读写与清理语义，新增可选的受生物识别保护存储模式与密钥失效状态 | 延续现有三端安全存储并扩展硬件认证访问控制 |

### 跨三端桥接协议（Pigeon + ArkTS 受控操作清单）

- **Dart / Kotlin / Swift**：采用锁版本的 Pigeon 作为唯一通道接口定义真源，由 `make generate` 确定性生成强类型桥接代码。
- **OpenHarmony NEXT（ArkTS）**：Pigeon 官方支持列表目前不包含 ArkTS 代码生成，因此不得假设 Pigeon 自动生成三端宿主。公开核心维护与 Pigeon 输入同源的受控操作清单、错误码枚举与 `StandardMessageCodec` 序列化测试向量，用于约束 ArkTS 通道实现并防止漂移。
- 业务页面禁止直接调用 `MethodChannel`、`EventChannel` 或第三方推送 SDK。

### 系统推送强制约束（状态：`required`，Phase 2）

1. **零敏感明文载荷**：通知载荷仅允许包含协议版本、无业务含义的 `opaqueEventId` 与白名单事件类型，严禁携带姓名、学号、学校、课程、审核详情、评论原文、令牌或任意服务端直跳 URL。点击后由应用复核会话并拉取可读通知。
2. **隐私同意后延迟初始化**：在用户完成协议同意（`consentRequired == false`）并开启通知偏好前，禁止初始化任何推送 SDK 或申请系统通知权限；验证须结合**静态合并 `AndroidManifest.xml` 审计**、**运行时 SDK 初始化与取号调用次数计数（同意前均为 `0`）**以及**真机验收**三项证据。
3. **复用现有通知管线与 `TokenFamilyID` 绑定**：推送事件直接来源于现有 River 站内通知作业，不自建独立消息中继。设备绑定在服务端内部关联稳定的 `TokenFamilyID` 归属语义（不向客户端暴露），随在线登出、`401` 终止、令牌族撤销（`RevokeFamily`）与账号最终注销清理（`CloseAccount`）事务同步失效。
4. **退订验收标准与离线残余风险边界**：
   - **在线解绑后**：服务端不再为已撤销绑定新增推送投递（新增投递数为 `0`），客户端停止展示旧会话本地通知并立即清除通知栏条目与未读角标；
   - **离线登出与厂商在途通知**：已交付给外部推送网关的在途通知及断网状态下发起的本地登出无法由客户端单方保证零到达，须通过较短的设备绑定有效期、零敏感明文信封与点击打开前的会话复核，限制离线登出后仍可能收到通知的时间及其内容。

### 硬件生物识别强制约束（状态：`required`，Phase 2）

- **明确定位**：仅用于可选的本地刷新凭证硬件解封，或高敏感操作前的本地二次确认，**绝不**替代服务端鉴权，禁止新增由客户端上报认证布尔值换取服务端令牌的接口。
- **三端实现**：Android 使用 AndroidX `BiometricPrompt`（`MainActivity` 统一迁移继承 `FlutterFragmentActivity` 并完成回调/文件选择回归）+ Android Keystore + `CryptoObject`；iOS 使用 `LocalAuthentication` + `SecAccessControl(.biometryCurrentSet)` 并补齐 Face ID 用途声明；OpenHarmony NEXT 使用 User Authentication Kit 与 HUKS 用户身份认证访问控制（弥补现有 Asset Store 首次解锁后可读策略无法按次验证的边界）。
- **状态与安全要求**：不存储任何原始生物特征模板；生物特征集合变更后硬件密钥必须失效并引导重新完成服务端 OIDC 登录；用户启用生物识别保护后禁止静默回退为无认证存储；不在启动阶段未经用户交互自动弹窗；退出登录不得依赖重新通过生物识别才能删除本地凭证（复用服务端支持以 access 或 refresh 撤销会话的能力）。

### Linux 测试分层

| 测试层 | 运行方式 | 验证重点 |
| --- | --- | --- |
| 纯 Dart 与 Widget 测试 | Riverpod 注入内存替身（`FakePushPort`、`FakeLocalAuthenticationPort`、`MemoryVault`）与测试 `BinaryMessenger` | 同意前零初始化与零取号调用、取消、锁定、密钥失效、`401/403` 清理、通道序列化、换号隔离 |
| 真实后端集成测试 | 现有 Go 测试服务与真实 PostgreSQL 18 | 令牌族绑定、刷新轮换、设备撤销、令牌族撤销与账号注销清理 |
| 真机平台验收 | Android / iOS / OHOS 签名构建 | 真实 Keystore/Keychain/HUKS、推送到达与点击恢复、锁屏与后台行为 |

Linux 内存替身负责完整验证 Dart 业务状态机，不能替代真实设备的硬件密钥与系统推送验收。
