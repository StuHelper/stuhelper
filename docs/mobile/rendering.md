# Flutter 渲染与微信页面试点

## 1. 按平台确认渲染后端

用签名制品的原生日志或引擎诊断确认实际后端。无法确认时填 `unknown`，不能根据机型、API 等级或模拟器结果推断。

| 平台 | 项目配置与验收重点 |
|---|---|
| iOS | 工程设置（`apps/native/ios/Runner.xcodeproj/project.pbxproj`）中查 `IPHONEOS_DEPLOYMENT_TARGET`，目标为 15.0。`Info.plist` 启用 `CADisableMinimumFrameDurationOnPhone`。使用 Impeller/Metal，重点测首帧、大图与 PDF 纹理、平台视图、后台切换和高刷新率 |
| Android | 使用锁定 Flutter 的默认 minSdk（24），保留硬件加速和引擎默认选择。分别记录 Vulkan、OpenGLES 和回退表现。禁止全局关闭 Impeller 或在 Dart 中维护 GPU 黑名单，问题设备使用独立诊断包 |
| OpenHarmony NEXT | 按[鸿蒙构建步骤](../../apps/native/docs/openharmony.md)分别安装 Impeller/Vulkan 候选包与 Skia/OpenGLES 诊断包。验证两种后端，视觉效果兼容 OpenGLES 安全子集 |

### 滚动与重绘约束

- 禁止在 `SliverList`、`ListView` 或 `Pages<T>` 滚动列表子项内叠加 `BackdropFilter`、无必要的 `Opacity`（改用带透明通道的颜色）或频繁触发离屏 `saveLayer`。
- 禁止在自定义 `CustomPainter.paint()` 的高频重绘路径中每帧重复构造 `TextPainter` 并执行 `layout()`；重复图案应预渲染为受生命周期管理的单瓦片 `ui.Image` + `ImageShader`，并在敏感清理或销毁时同步释放 `ImageShader`、`ui.Image` 及持有它们的绘制对象引用。

### 设备测量项目

本地诊断可通过 `SchedulerBinding.instance.addTimingsCallback` 采集帧耗时。上线遥测须另行确认用户同意与最小采集范围。

| 观察对象 | 记录字段 |
|---|---|
| 启动、恢复与可交互时间 | `process_to_first_frame_ms`、`dart_entry_to_raster_ms`、`session_restore_ms`、`home_usable_ms` |
| 滚动 | `frame_build_us`、`frame_raster_us`，按实际刷新周期复算 `missed_frame_ratio` |
| 内存 | `decoded_image_bytes` 分列共享缓存与敏感解码，另记 `memory_pressure_count` |
| 渲染 | `renderer_backend`，附脱敏的实际后端证据 |

采集维度限构建版本、系统版本分段、刷新率、性能档、路由元数据名称和实测渲染后端。禁止记录完整 URL、查询参数、正文、账号、学校标识、页面文字、令牌或设备唯一标识。

## 2. 微信小程序版本基线与 Skyline 启用条件分离

按[平台规格](../../spec/mobile/platforms.json)选择设备。这些是项目验收条件，每次同时记录微信客户端、基础库版本和实际渲染器。

| 版本维度 | 基线版本 | 适用范围与说明 |
| --- | --- | --- |
| WASM 与异步分包 | 基础库 `3.0.0` | 产品最低启动门槛，在微信公众平台配置 |
| 鸿蒙微信常规功能 | 基础库 `3.7.0+` | 登录、阅读和 WASM 的常规验收 |
| WebView 下的 `glass-easel` | 基础库 `3.8.12+` | 组件框架迁移和低版本回退 |
| Android、iOS Skyline | 微信 `8.0.40+` 且基础库 `3.0.2+` | 试点页启用条件 |
| 鸿蒙微信 Skyline | 微信 `1.0.10+` 且基础库 `3.11.3+` | 独立记录试点页结果 |

## 3. `glass-easel` 迁移前置条件

公开核心微信小程序使用 `weapp-vite@7.16.0`、`tdesign-miniprogram@1.18.1`、`miniprogram-api-typings@5.3.2`。43 页均保持 `webview`。`scripts/check-miniprogram.mjs` 同时检查源码与构建产物。静态检查通过后，仍须按第 4 节逐页进行组件框架与渲染器真机验收。

1. WXML 解析器检查全部源模板，禁止在 `wx:for` 作用域内使用 `<include>`。跨模板传入循环变量时应使用具名 `<template>` 和显式 `data`。
2. PostCSS 和选择器解析器检查全局 `app.wxss` 及 Skyline 页面样式。全局导航栏使用固定定位和等高占位，卡片网格使用换行 Flex，选中标签通过边框标记。
3. 自定义组件的 `styleIsolation` 写在组件 JSON 中，检查拒绝在 TypeScript 中重新声明。
4. `apps/miniprogram/src/runtime/scroll-host.ts` 提供 `ScrollHost`。每个 `screen()` 视图依实际渲染器管理滚动位置、回顶、锚点、刷新和触底翻页。根页仅允许一个刷新入口。WebView 使用页面滚动，Skyline 使用局部 `scroll-view`。Wiki 按可见语义块分窗，每窗最多 64 块，以 128 KiB UTF-8 数据为分窗目标，单块超限时由 `patchModel` 拆分结构字段。切窗先释放旧窗图片，跳转前先挂载目标标题所在窗口。
5. **保持自定义 TabBar 与双 Sheet 既有不变量**：
   - `app.json` 全局配置 `tabBar.custom = true`（4 个根标签页）；`sh-compose-sheet` 与 `sh-school-sheet` 必须继续在四个根页面按页注册，严禁提升为 `app.json` 全局组件。
   - `custom-tab-bar` 迁入 Skyline 阶段时，根节点遵循微信文档改用 `position: absolute` 与 `pointer-events: auto` 并适配异步 TabBar 实例获取；保持 `runtime/tab-host.ts` 的拥有者管理与 `panelId` 迟到 `leaved` 回调保护。
   - Skyline 页面上的弹层与遮罩使用 `<root-portal>` 包装，避免被局部 `<scroll-view>` 裁切或产生跨组件树层级错乱。

## 4. 逐页 Skyline 试点策略

先在目标页设置 `componentFramework: "glass-easel"` 和 `glassEaselWebview: true`，用 WebView 验证组件框架。再按[渲染清单](../../spec/mobile/renderers.json)逐页批准 `renderer: "skyline"`。保留现有 `!app.style` 检查、低版本 WebView 回退和灰度能力。禁止全局启用 Skyline 或全局设置 `disableABTest`。

### 逐页核对组件

1. 列出页面直接声明的组件，沿构建产物逐层查依赖。以投票页为例，除了 `t-dialog`，还要查 `t-cell` 引入的 `t-image`。
2. 受限组件可换成已验证的实现，或在真机通过后把组件及其间接依赖登记到允许列表。
3. 按下表推进，记录每页的渲染后端和回退表现。

| 批次 | 目标页面 | 当前已声明的待处置 TDesign 组件与传递依赖 | 试点前置与验收条件 |
| --- | --- | --- | --- |
| **M0（基线）** | 当前 43 页均为 WebView | — | 模板、样式和 `ScrollHost` 已有检查。采集同一版本的 WebView 设备基线 |
| **M1** | `subpackages/catalog/votes` | 声明 `t-dialog`（待替换或真机批准）；`t-cell` 传递依赖 `t-image` | 单一分页列表、无自定义 TabBar 与双 Sheet；处置 `t-dialog` 并验证 `t-cell`/`t-image` 后验证列表回收、触底加载与撤销交互 |
| **M2** | `subpackages/catalog/recent` | 声明 `t-dialog`；`t-cell` 传递依赖 `t-image` | 处置 `t-dialog` 并验证列表时间展示、清空确认、选校切换与页面跳转 |
| **M3** | `subpackages/wiki/wiki` | 声明 `t-dialog`、`t-radio-group`；`t-cell` 传递依赖 `t-image` | 处置 `t-dialog` 与 `t-radio-group` 后验证搜索筛选、嵌套目录、校区切换与阿拉伯语 RTL |
| **M4** | `subpackages/wiki/page` | 声明 `t-dialog`、`t-radio-group`、`t-textarea`；`t-cell` 传递依赖 `t-image` | **须先完成语义块窗口化 `setData`（按 UTF-8 字节量控制）、视口附近按需加载图片、基于块索引的锚点跳转，以及举报抽屉中 `t-dialog`/`t-radio-group`/`t-textarea` 的替换或隔离**，再验证表格、代码块横滚与外链确认 |
| **M5–M7** | `pages/discover` → `pages/catalog` → `pages/feed` | 含自定义 TabBar、双 Sheet 与多组件闭包 | 须先完成 `custom-tab-bar` Skyline 适配、双 Sheet `<root-portal>` 封装、调整跨列网格布局及真机 `ar-EG` RTL 零缺陷验证 |
| **M8** | `pages/me` 及其他合适列表页 | 按页面依赖闭包逐页核查 | 依据双引擎真机实测收益逐页决策；无明确收益则保留 WebView |
| **长期保留 WebView** | `pages/auth`、`pages/consent`、`subpackages/catalog/editor`、`subpackages/catalog/drafts`、`subpackages/resources/upload`、`subpackages/community/publish`、`subpackages/moderation/triage`、`subpackages/moderation/quick` 等复杂表单/编辑/审核页 | `t-form`、`t-input`、`t-textarea`、`t-radio-group`、`t-checkbox`、`t-switch` 等 | TDesign `1.18.1` 表单组件尚未具备完整 Skyline 验证；不以牺牲功能完整性或自写表单组件为代价追求 100% 切换 |

### TDesign 依赖与实机布局

公开页面直接使用 18 类 TDesign 标签。构建检查页面声明和清单中已登记的间接依赖。另查最终组件树中的 `t-overlay`、`t-image`、`t-radio` 和 `t-sticky`，验证图标字体与弱网加载。

## 5. WXSS 和 WXML 检查

[页面校验脚本](../../scripts/miniprogram-rendering.mjs)检查滚动类型、事件绑定、局部刷新和可回收子项。构建样式检查（`apps/miniprogram/check-skyline.mjs`）扫描全部产出 WXSS，对非第三方文件执行完整选择器和布局检查。第三方预制样式另处理 `flex-flow` 并检查不支持的声明。实际高度须上设备测量，检查首屏、触底和回顶。

| 类别 | 强制规则 | 说明与替代写法 |
| --- | --- | --- |
| **布局与定位** | 禁止 `display: grid` 与 `position: sticky` | 网格布局改用显式 Flex 行列或已验证的 Skyline `<grid-view>`；导航栏置于局部 `<scroll-view>` 之外，避免页面级吸顶 |
| **选择器** | 禁止属性选择器（如 `t-button[size="small"]:not([block])`）与装饰性 `::after` / `::before` 伪元素 | 改为显式语义 class 与独立 `<view>` 指示元素；`:nth-child`、`:not()`、`:empty` 与兄弟组合器按目标版本核验，优先改用显式状态 class |
| **Flex 方向与盒模型** | 显式声明 `flex-direction` 与关键盒尺寸 | 消除 WebView 与 Skyline 默认 `flex-direction` 差异；试点页可启用经过验证的 `defaultDisplayBlock` 与 `defaultContentBox` |
| **滚动容器** | Skyline 页面 `<scroll-view>` 必须显式指定 `type="list"` 或 `type="custom"` 且具备确定可用高度 | `type="list"` 下列表项必须作为直接可回收子节点，禁止用一个包裹全部条目的巨大 `<view>` 抵消按需渲染 |
| **模板作用域** | 禁止在 `wx:for` 循环体内使用依赖循环局部变量的 `<include>` | 统一改用具名 `<template is="..." data="..."/>` |

## 6. 阿拉伯语（`ar-EG`）RTL 专项验收

构建脚本检查每页的 `direction: {{dir}}`。灰度前切换到 `ar-EG`，在 iOS、Android 和符合试点版本要求的鸿蒙微信上逐项验证布局。

1. **物理胶囊避让**：微信右上角系统胶囊按钮始终位于物理右侧，导航栏避让区域不得随 `direction: rtl` 机械镜像到左侧，确保标题与返回按钮不被遮挡。
2. **逻辑属性兼容**：不假设 Skyline 对所有 CSS 逻辑方向属性（`margin-inline-start`、`padding-inline-start`、`inset-inline`、`border-inline-start`）与 WebView 行为完全一致；必要时在构建期将 Skyline 样式表中的逻辑属性显式展开为默认 LTR 与 `.rtl` 镜像规则。
3. **双向文本隔离**：数字、课程代码、百分比、负号、URL 与日期时间保持正确的 `unicode-bidi` 隔离，无字符顺序反转或截断错位。
4. **复合场景**：同时验证横向课表与筛选栏滚动、浅色/深色系统主题切换、大字号、小屏（`375px` 宽度）、弹窗键盘遮挡与覆盖层触摸穿透。
