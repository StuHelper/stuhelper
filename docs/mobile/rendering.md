# 移动端渲染引擎与小程序迁移规范

本文规范公开核心在 Flutter 三端 Impeller 渲染策略、脱敏帧时间观测，以及微信小程序向 `glass-easel` 与逐页 Skyline 迁移的技术基线与兼容约束。

## 1. Flutter 三端渲染引擎策略

### 平台渲染现状与策略

| 平台 | 锁定基线 | 引擎行为与核查事实 | 架构规则与实施状态 |
| --- | --- | --- | --- |
| **iOS** | Flutter `3.50.4`，iOS 最低部署版本 `15.0`（`project.pbxproj:363`），`Info.plist` 已开启 `CADisableMinimumFrameDurationOnPhone` | 强制使用 **Impeller/Metal**，官方已无受支持的 Skia 切换路径 | 固定采用 Impeller/Metal（现状 `current`）；不设计 Skia 应急开关；重点优化首帧 GPU 资源创建、大图与 PDF 纹理占用、平台视图合成、后台切换及高刷新率帧预算（观测与预算校验为 `required`，Phase 1B） |
| **Android** | Flutter `3.50.4`，默认 `minSdkVersion` 24，硬件加速开启 | API 29+ 进入 Impeller 自动选择（优先 Impeller/Vulkan，驱动不兼容或不可用时回退 Impeller/OpenGLES）；旧版本或特定构建保留 Skia/OpenGLES 路径；部分强制切换开关仅在 Debug/Profile 生效 | 保持引擎官方默认选择；**禁止**在 `AndroidManifest.xml` 全局关闭 Impeller 或在 Dart 维护 GPU 黑名单；**禁止**将模拟器渲染结果作为真机 Vulkan 证据；保留针对问题设备构建独立诊断包的能力（`required`，Phase 1B） |
| **OpenHarmony NEXT** | 锁定预览分支 `oh-3.50.0-preview`（提交 `9b4e3db89ed77afbfe625e074e78b70e4c6d928e`） | 上游 `FlutterLoader.ets` 读取 `buildinfo.json5`（缺省且非模拟器时默认开启 Impeller）；`ohos_main.cpp` 与 `platform_view_ohos.cpp` 同时包含 Impeller/Vulkan（`kImpellerVulkan`）与 Skia/OpenGLES（`kOpenGLES`）两条路径 | **禁止**假设鸿蒙具备 Android 同等的 Vulkan 自动回退能力；每次验收产出两份独立 HAP（Impeller/Vulkan 候选包 + Skia/OpenGLES 诊断包），以真机启动日志中观测到的实际渲染后端为准；UI 视觉效果须以 OpenGLES 安全子集为下限（`required`，Phase 1B） |

### 渲染性能编码约束（状态：`required`，Phase 1A）

- 禁止在 `SliverList`、`ListView` 或 `Pages<T>` 滚动列表子项内叠加 `BackdropFilter`、无必要的 `Opacity`（改用带透明通道的颜色）或频繁触发离屏 `saveLayer`。
- 禁止在自定义 `CustomPainter.paint()` 的高频重绘路径中每帧重复构造 `TextPainter` 并执行 `layout()`；重复图案应预渲染为受生命周期管理的单瓦片 `ui.Image` + `ImageShader`，并在敏感清理或销毁时同步释放 `ImageShader`、`ui.Image` 及持有它们的绘制对象引用。

### 脱敏帧时间与渲染观测（状态：`required`，Phase 1B）

在公开核心提供统一的本地性能观测接口（基于 `SchedulerBinding.instance.addTimingsCallback`），供基准测试与开发诊断导出，生产遥测接入由发行侧在用户同意与最小采集约束下按需启用。

- **必录指标**：`process_to_first_frame_ms`、`dart_entry_to_raster_ms`、`session_restore_ms`、`home_usable_ms`、`frame_build_us`、`frame_raster_us`、`missed_frame_ratio`（按设备实际刷新周期 60/90/120Hz 计算）、`decoded_image_bytes`（共享缓存与敏感图片分列）、`memory_pressure_count`、`renderer_backend`（仅采信原生日志或引擎诊断结果，未知时记录 `unknown`，禁止通过机型或 API Level 猜测）。
- **严禁采集的字段**：完整 URL、查询参数、请求正文、用户 ID、学校标识、页面文本、令牌与设备唯一标识。允许维度仅限构建版本、操作系统版本分段、刷新率档位、设备性能分级、路由元数据名称与实测渲染后端。

## 2. 微信小程序版本基线与 Skyline 启用条件分离

微信小程序的能力支持分布在不同客户端与基础库版本上，文档、规格与测试矩阵必须严格区分以下版本维度，禁止混用单一版本号（同步记录于 `spec/mobile/platforms.json`）：

| 版本维度 | 基线版本 | 适用范围与说明 |
| --- | --- | --- |
| **WASM 与分包异步化最低基础库** | 基础库 `3.0.0` | 产品最低启动门槛（涵盖 `WXWebAssembly` 2.13.0、`.wasm.br` 2.14.0、`require.async` 2.11.2 与 `wx.getRandomValues` 2.15.0），在微信公众平台管理后台配置 |
| **鸿蒙微信常规真机验收基线** | 基础库 `3.7.0+` | 鸿蒙平台微信小程序常规功能与 WASM 实机验收基线；**该版本不足以证明 Skyline 已可用** |
| **WebView 使用 `glass-easel` 组件框架** | 基础库 `3.8.12+` | 微信官方文档规定的 WebView 启用 `glass-easel` 起始基础库版本，用于验证组件框架迁移与低版本回退 |
| **Skyline 实际启用基线（Android / iOS）** | 微信客户端 `8.0.40+` 且基础库 `3.0.2+` | 微信官方 Skyline 迁移指南规定的移动端起始启用条件 |
| **Skyline 实际启用基线（鸿蒙微信）** | 鸿蒙微信 `1.0.10+` 且基础库 `3.11.3+` | 鸿蒙微信实机验证 Skyline 渲染模式时须满足该条件；验收记录必须同时登记微信客户端版本、基础库版本与实际观测渲染器 |

## 3. `glass-easel` 迁移前置条件

当前公开核心微信小程序使用 `weapp-vite@7.16.0`、`tdesign-miniprogram@1.18.1`、`miniprogram-api-typings@5.3.2`，共 36 个页面（6 个主包页、7 个分包），默认全部运行在 `webview` 渲染模式（状态：`current`）。在为任意页面启用 `componentFramework: "glass-easel"` 或 Skyline 前，必须完成以下前置改造（状态：`required`，Phase 1A）：

1. **修复 3 处 `wx:for` 循环内的 `<include>` 作用域阻塞点**：
   - `glass-easel` 不保证循环体内通过 `<include>` 引入的片段能可靠读取循环局部变量（`item`、`index`）。
   - 公开核心已定位 3 处引用 `review-body.wxml` 的循环内 `<include>`：
     - `apps/miniprogram/src/subpackages/catalog/drafts.wxml:16`
     - `apps/miniprogram/src/subpackages/catalog/review.wxml:51`
     - `apps/miniprogram/src/subpackages/catalog/subject.wxml:124`
   - 必须全部改造为具名 `<template>` 并显式通过 `data` 传递所需字段，同时新增基于 WXML 作用域解析的静态负例测试阻止回退。
2. **初期清理全局 `app.wxss` 中的属性选择器**：
   - `apps/miniprogram/src/app.wxss:242` 当前包含 `.sh-page t-button[size="small"]:not([block])` 属性选择器。由于 `app.wxss` 作用于包括所有 Skyline 试点页在内的全局页面，必须在 Phase 1A 即将其替换为显式语义 class，不得推迟到仅检查单个已启用 Skyline 页面样式时才发现。
3. **迁移自定义组件 `styleIsolation` 声明**：
   - 将现有自定义组件在 `.ts` 中声明的 `options: { styleIsolation: ... }` 统一迁入各组件 `.json` 配置文件，避免 `glass-easel` 组件编译期配置分歧。
4. **抽象统一滚动接口 `ScrollHost`**：
   - 当前 `apps/miniprogram/src/runtime/page.ts` 直接依赖 `onPageScroll`、`onPullDownRefresh`、`onReachBottom` 与 `wx.pageScrollTo`；Skyline 模式下页面根节点不可原生滚动，上述 Page 级滚动事件不适用。
   - 在运行时抽取 `ScrollHost` 抽象（`readPosition`、`restorePosition`、`scrollToTop`、`revealAnchor`、`startRefresh`、`finishRefresh`、`requestNextPage`）：WebView 实现沿用现有页面滚动，Skyline 实现对接局部 `<scroll-view type="list"|"custom">` 事件与位置管理；业务页面继续仅维护单一 `screen()` 与数据加载逻辑。
   - 同步演进 `scripts/check-miniprogram.mjs` 中对四个根页面 `enablePullDownRefresh: true` 的检查，改为验证每个根页面具备唯一有效的刷新入口（按渲染模式分别核对）。
5. **保持自定义 TabBar 与双 Sheet 既有不变量**：
   - `app.json` 全局配置 `tabBar.custom = true`（4 个根标签页）；`sh-compose-sheet` 与 `sh-school-sheet` 必须继续在四个根页面按页注册，严禁提升为 `app.json` 全局组件。
   - `custom-tab-bar` 迁入 Skyline 阶段时，根节点遵循微信文档改用 `position: absolute` 与 `pointer-events: auto` 并适配异步 TabBar 实例获取；保持 `runtime/tab-host.ts` 的拥有者管理与 `panelId` 迟到 `leaved` 回调保护。
   - Skyline 页面上的弹层与遮罩使用 `<root-portal>` 包装，避免被局部 `<scroll-view>` 裁切或产生跨组件树层级错乱。

## 4. 逐页 Skyline 试点策略

Skyline 迁移采用**分两步验证**方式：先在目标页开启 `componentFramework: "glass-easel"` + `glassEaselWebview: true` 于 WebView 验证组件框架，再逐页开启 `renderer: "skyline"`（状态：`required`，Phase 2）。

### 强制限制

- **禁止全局切换**：`app.json` 根节点禁止设置全局 `"renderer": "skyline"`，禁止全局设置 `disableABTest: true`，`style` 字段变更前须完成兼容性检查（继续维持 `!app.style` 断言），保留微信官方低版本基础库 WebView 自动回退与灰度能力。
- **准入清单管理**：全部 36 个公开核心页面的当前模式与允许演进阶段统一登记于 [spec/mobile/renderers.json](../../spec/mobile/renderers.json)，未声明页面开启 Skyline 须由静态门禁拒绝。

### 逐页试点顺序与组件依赖前置条件

经核查现有页面 `.json` 与 WXML，首批 4 个试点页当前仍声明了位于 WebView 保留清单中的组件（且允许列表中的 `t-cell` 会传递依赖 `t-image`）。**任何批次切换至 Skyline 前，必须先对其页面中的受限组件在启用前完成以下两项措施之一：替换为已验证的 Skyline 兼容实现（如 `<root-portal>` 确认弹层、自定义单选/输入交互），或经真机验证后明确批准并加入 `spec/mobile/renderers.json` 的允许列表及传递依赖闭包。**

| 批次 | 目标页面 | 当前已声明的待处置 TDesign 组件与传递依赖 | 试点前置与验收条件 |
| --- | --- | --- | --- |
| **M0（基线）** | 全部 36 页保持 `webview` | — | 完成 3 处循环 `<include>` 修复、清理 `app.wxss:242` 属性选择器、`ScrollHost` 抽象、PostCSS/WXML 静态检查与 Phase 0B WebView 性能基线采集 |
| **M1** | `subpackages/catalog/votes` | 声明 `t-dialog`（待替换或真机批准）；`t-cell` 传递依赖 `t-image` | 单一分页列表、无自定义 TabBar 与双 Sheet；处置 `t-dialog` 并验证 `t-cell`/`t-image` 后验证列表回收、触底加载与撤销交互 |
| **M2** | `subpackages/catalog/recent` | 声明 `t-dialog`；`t-cell` 传递依赖 `t-image` | 处置 `t-dialog` 并验证列表时间展示、清空确认、选校切换与页面跳转 |
| **M3** | `subpackages/wiki/wiki` | 声明 `t-dialog`、`t-radio-group`；`t-cell` 传递依赖 `t-image` | 处置 `t-dialog` 与 `t-radio-group` 后验证搜索筛选、嵌套目录、校区切换与阿拉伯语 RTL |
| **M4** | `subpackages/wiki/page` | 声明 `t-dialog`、`t-radio-group`、`t-textarea`；`t-cell` 传递依赖 `t-image` | **须先完成语义块窗口化 `setData`（按 UTF-8 字节量控制）、视口附近按需加载图片、基于块索引的锚点跳转，以及举报抽屉中 `t-dialog`/`t-radio-group`/`t-textarea` 的替换或隔离**，再验证表格、代码块横滚与外链确认 |
| **M5–M7** | `pages/discover` → `pages/catalog` → `pages/feed` | 含自定义 TabBar、双 Sheet 与多组件闭包 | 须先完成 `custom-tab-bar` Skyline 适配、双 Sheet `<root-portal>` 封装、调整跨列网格布局及真机 `ar-EG` RTL 零缺陷验证 |
| **M8** | `pages/me` 及其他合适列表页 | 按页面依赖闭包逐页核查 | 依据双引擎真机实测收益逐页决策；无明确收益则保留 WebView |
| **长期保留 WebView** | `pages/auth`、`pages/consent`、`subpackages/catalog/editor`、`subpackages/catalog/drafts`、`subpackages/resources/upload`、`subpackages/community/publish`、`subpackages/moderation/triage`、`subpackages/moderation/quick` 等复杂表单/编辑/审核页 | `t-form`、`t-input`、`t-textarea`、`t-radio-group`、`t-checkbox`、`t-switch` 等 | TDesign `1.18.1` 表单组件尚未具备完整 Skyline 验证；不以牺牲功能完整性或自写表单组件为代价追求 100% 切换 |

### TDesign `1.18.1` 依赖闭包核查

公开核心当前使用 18 类 TDesign 组件，且单个页面引入少量标签时会通过组件依赖闭包间接引入 `t-overlay`、`t-image`、`t-radio`、`t-sticky` 等子组件。每批次试点必须按构建后的实际依赖闭包校验组件白名单（登记于 `spec/mobile/renderers.json`），不能仅凭源码 WXML 表面标签判定兼容；同时核查图标字体格式（Skyline 对字体格式存在限制）与弱网加载表现。

## 5. WXSS 与 WXML 兼容性规则

对全局 `app.wxss` 及声明 `renderer: "skyline"` 的页面与依赖组件实施以下静态规则（基于 PostCSS 与 WXML 解析器实现，仅依靠正则无法验证模板及样式语义；状态：`required`，Phase 1A/2）：

| 类别 | 强制规则 | 说明与替代写法 |
| --- | --- | --- |
| **布局与定位** | 禁止 `display: grid` 与 `position: sticky` | 网格布局改用显式 Flex 行列或已验证的 Skyline `<grid-view>`；导航栏置于局部 `<scroll-view>` 之外，避免页面级吸顶 |
| **选择器** | 禁止属性选择器（如 `app.wxss:242` 的 `t-button[size="small"]:not([block])`）与装饰性 `::after` / `::before` 伪元素 | 改为显式语义 class 与独立 `<view>` 指示元素；`:nth-child`、`:not()`、`:empty` 与兄弟组合器按目标版本核验，优先改用显式状态 class |
| **Flex 方向与盒模型** | 显式声明 `flex-direction` 与关键盒尺寸 | 消除 WebView 与 Skyline 默认 `flex-direction` 差异；试点页可启用经过验证的 `defaultDisplayBlock` 与 `defaultContentBox` |
| **滚动容器** | Skyline 页面 `<scroll-view>` 必须显式指定 `type="list"` 或 `type="custom"` 且具备确定可用高度 | `type="list"` 下列表项必须作为直接可回收子节点，禁止用一个包裹全部条目的巨大 `<view>` 抵消按需渲染 |
| **模板作用域** | 禁止在 `wx:for` 循环体内使用依赖循环局部变量的 `<include>` | 统一改用具名 `<template is="..." data="..."/>` |

## 6. 阿拉伯语（`ar-EG`）RTL 专项验收

当前构建检查校验所有页面包含 `direction: {{dir}}`（状态：`current`），但这仅覆盖基础契约，不能证明 Skyline 下真实布局正确。任何 Skyline 试点页在进入灰度前必须在 iOS 与 Android 真机（及符合 Skyline 基线 `1.0.10+` / `3.11.3+` 的鸿蒙微信真机）上完成以下 `ar-EG` 专项验收（状态：`required`，Phase 2）：

1. **物理胶囊避让**：微信右上角系统胶囊按钮始终位于物理右侧，导航栏避让区域不得随 `direction: rtl` 机械镜像到左侧，确保标题与返回按钮不被遮挡。
2. **逻辑属性兼容**：不假设 Skyline 对所有 CSS 逻辑方向属性（`margin-inline-start`、`padding-inline-start`、`inset-inline`、`border-inline-start`）与 WebView 行为完全一致；必要时在构建期将 Skyline 样式表中的逻辑属性显式展开为默认 LTR 与 `.rtl` 镜像规则。
3. **双向文本隔离**：数字、课程代码、百分比、负号、URL 与日期时间保持正确的 `unicode-bidi` 隔离，无字符顺序反转或截断错位。
4. **复合场景**：同时验证横向课表与筛选栏滚动、浅色/深色系统主题切换、大字号、小屏（`375px` 宽度）、弹窗键盘遮挡与覆盖层触摸穿透。
