# 会话恢复、缓存和受保护内容

排查启动问题，先看凭据何时读写。排查旧内容重现，先核对请求归属、响应头和视图是否还有效。文件能否导出取决于服务端交付用途和用户本次操作。

## 1. 从启动到首屏

Flutter 入口 `apps/native/lib/main.dart` 直接执行 `runApp(createStuHelperApp())`，在 `initState` 中异步触发 `SessionController.start()`。首帧无需等待接口或安全存储。恢复时并行请求能力集和读取安全存储，轮换凭据并复核主体后再按能力集加载学校与未读数。启动行为由 `MOB-START-01` 验证，发行参数和设备基准另行验收。

### 启动顺序

| 阶段 | 允许执行的工作 | 禁止进入该阶段的工作 |
| --- | --- | --- |
| `S0` | 原生进程启动、Flutter Engine 初始化、必要平台插件注册 | 推送 SDK 初始化、遥测采集、全量业务配置加载 |
| `S1` | Flutter 外壳、当前语言、明暗主题、登录与深链回调监听 | 等待用户资料、学校列表、未读数或业务接口 |
| `S2` | 并行请求 `GET /api/v1/system/capabilities` 和读取 `SecureVault`，取得能力集后再决定是否加载目录 | 未同意时发起生物识别、初始化推送或提前请求受保护媒体 |
| `S3` | 恢复并轮换令牌、可靠持久化新刷新令牌、复核 `/api/v1/auth/session`、协议同意状态与有效学校 | 基于未经复核的旧用户本地缓存直接渲染业务内容 |
| `S4` | 渲染首屏可见区块，按可见性调度非首屏区块与独立未读数查询 | 首屏前预热全部导航分支、全部媒体、PDF 引擎或计算内核 |

### 并发刷新与会话轮换约束

- 启动和收到 401 的请求共用 `StuHelperApiClient.refreshSession()`。例如，启动读到旧刷新令牌，等待能力响应时另一个请求已经轮换。此时 `refreshRevision` 已改变，恢复流程沿用新凭据，丢弃之前的读取结果。重放旧刷新令牌会使整个令牌族失效。
- 刷新响应必须在新刷新令牌可靠写入 `SecureVault`（保留 `_serial` 串行存储约束）之后，才能对外提交新的访问令牌。
- 恢复流程与显式登录流程共享 `_authSeq`、`sessionEpoch`、`credentialRevision` 与 `_checkSeq` 有效性检查，确保迟到的旧启动任务无法覆盖新登录会话。
- OIDC 系统浏览器回调与推送点击监听在 `S1` 建立，并统一经当前会话与路由状态机仲裁。

### 惰性时区、词典缓存与原生启动层

- 首页与课表共用 `apps/native/lib/core/class_day.dart` 的 `loadClassDay`。在首个可用课表请求返回后，格式化课程时间的 UI Isolate 惰性初始化 `package:timezone/data/latest_10y.dart`。禁止在 `main()` 或 `Widget.build()` 同步路径初始化时区库。每个 Isolate 独立持有时区数据库。
- **原生词典**随包静态引入八种语言，默认 `zh-CN`。没有扩展时，`StuHelperLocalizationsDelegate` 直接返回基础词典。有扩展时，包括中文在内的各语言按需合并，当前扩展集合下每种语言缓存一份不可变映射。扩展集合变化时清空合并缓存。Web 将非中文字典拆为异步 JS 资源。
- **原生启动与发行构建**：
  - Android 已提供 `drawable-night/launch_background.xml` 与 Android 12+ 的 `values-v31/styles.xml`。自动化检查核对启动背景与明暗设计令牌。AndroidX Macrobenchmark、Baseline Profiles 及真实业务旅程的性能验收仍为 `required`。
  - 正式发行构建使用 Release AOT 与 `--split-debug-info`；APK 发行构建启用 `--split-per-abi`（具体启动与体积收益以真机对照基准为准，不预设固定加速比例）。

## 2. 什么可以复用

`Cache-Control: no-store` 禁止 HTTP 缓存、二进制 LRU 和共享 `ImageCache` 复用，派生结果遵守同一限制。`memory_only` 还禁止明文落盘和外部交付。应用不得接入默认把所有 URL 写入磁盘的全局图片缓存。

| 类别 | 典型内容 | 处理方式 |
|---|---|---|
| Tier 0　当前视图 | 审核附件、匿名反查关联媒体、受限预览、修订图、社区图片及受 `no-store` 或 `memory_only` 约束的内容 | 当前受控视图短暂持有，离页、后台、换校或撤权时取消读取、释放图片和字节。用户主动导出的条件见第 4 节 |
| Tier 1　会话内存 | 可用强 ETag 再验证的私有目录与课程 JSON | 按主体和资源范围隔离，不新增明文磁盘缓存。私有二进制只有在未来契约明确允许时才可进入有界内存缓存 |
| Tier 2　公开资源 | 已发布头像和允许缓存的公开资源 | 头像按 `public, max-age=0, must-revalidate` 与强 ETag 再验证。待审图片另走受限接口，公开资源默认也不新增磁盘缓存 |
| Tier 3　随包资源 | 应用图标、固定插画、测试字体 | 跟随应用构建版本更新 |

社区图片路由 `getCommunityImage` 在 `backend/internal/domains/community/images.go` 注册。缓存策略见同目录 `read.go` 中的 `uncached.Cache`，响应头见 `backend/internal/attachment/stream.go`。能公开浏览一篇帖子并不代表其图片允许缓存。

服务端为审核员按页渲染 PDF 时，WASM 沙箱使用空的 `FSConfig`，无法读取宿主机字体。中日韩文字依赖 PDF 内嵌字体，未嵌入所需字体的页面可能出现空白字形。

### 缓存键与写回条件

`StuHelperApiClient` 的 JSON ETag 缓存最多 128 项。键由主体、学校（账号级请求为空）、语言和 URI 构成。可缓存请求为符合条件的 JSON GET，排除能力、管理和认证接口。切校移除学校级条目，保留账号作用域。

清空缓存时用户可能仍在登录。`cacheEpoch` 拒绝旧响应写回，`sessionEpoch` 标识会话重建、换号和登出。`schoolEpoch` 识别学校变化，`denialEpoch` 标识访问失效，`sensitiveGeneration` 用于清理敏感视图。媒体消费者在读取前捕获以下信息，返回后再核对适用的字段。

```text
principal, sessionEpoch, cacheEpoch, effectiveSchool, schoolEpoch,
locale, denialEpoch, sensitiveGeneration, resourceIdentity, resourceRevision
```

学校以该请求真正获准的范围为准，区分账号、当前学校和资源所属学校。请求已取消、语言变化或缓存版本过期时，旧结果不能回写。`ImageCache.clearLiveImages()` 无法释放页面仍持有的引用。视图销毁时还要移除监听、关闭解码任务并释放图片。

## 3. 拒绝、刷新和重新验证

Flutter 在响应头到达时区分可恢复请求和终态拒绝。先核对请求所属的会话和学校，旧请求不得清理新身份的凭据。

| 事件 | 当前客户端如何处理 |
|---|---|
| 启动恢复时断网或请求异常 | 显示恢复错误。恢复流程遇到 401 或 403 才进入拒绝重置分支 |
| 普通请求首次收到可轮换的 401 | 使旧缓存失效，保留合法会话。并发请求共享一次轮换，或沿用其他请求刚取得的新令牌。仍无法恢复时按终态 401 处理 |
| 可处理的挑战 403 | 使旧缓存失效，保留会话，挑战通过后重试。已在处理挑战时避免递归发起挑战 |
| 被动访问记录或挑战内部的非会话请求收到 403 | 在这次请求内拒绝。例如记录课程浏览失败时，不必销毁仍可阅读的正文 |
| 普通业务 403 | 清缓存与敏感内容，递增 `denialEpoch`，取消受影响读取并合并主体复核 |
| 会话复核被拒或终态 401 | 清理本地会话与凭据，取消传输，重建路由。远端撤销状态另查回执 |
| 200 且含 `no-store` | 淘汰同键旧缓存，只供本次调用使用 |
| 304 且含 `no-store` | 两端均丢弃旧实体。Flutter 对发过验证请求的 GET 最多无条件重取一次。TS 同时清理查询观察者中的旧值，普通 GET 可无条件重取一次。重复不可用的 304、非 GET 或流式导出与事件请求返回错误 |

复现时分别检查 `apps/native/lib/core/api_client.dart` 的 `refetched304` 和 `packages/client-core/src/http.ts` 的 `unconditional` 分支。尤其要覆盖重取失败时页面仍不显示旧数据。

## 4. 预览、下载和导出

OpenAPI 的 `x-delivery-purpose` 规定路由允许的上限。成功响应的 `X-StuHelper-Delivery-Purpose` 给出本次实际用途，包括 206 分段和 307 签名跳转。`apps/native/lib/api/binary.gen.dart` 登记 19 个二进制读取操作，另两个分块写入不计在内。

| 用途 | 用户操作与文件归属 |
|---|---|
| `memory_only` | 只在当前视图预览。禁止临时明文文件、外部查看器、分享和持久缓存 |
| `explicit_export` | 用户主动选择导出或外部打开，服务端也明确允许时，文件桥才可为本次交付创建受控临时文件。交付结束、离页、后台或退出时清理应用可控副本。外部应用接收的副本由它管理 |
| `public_cacheable` | 仅按公开资源白名单与响应头再验证 |

签名存储响应和扩展只能收紧用途，压缩包等组合交付按成员中最严格的用途处理。Flutter 创建临时目录前拒绝缺失、重复、未知或越权的导出声明。收藏夹 JSON 每页都要检查 `delivery_purpose`。普通预览和后台预取不能借导出授权写盘。`no-store` 在导出后仍禁止复用。

普通用户下载资料后查看。微信选图可能得到 `tempFilePath`。资料审核预览走独立内存接口，检查 `no-store`、`memory_only` 和格式，读取 `ArrayBuffer`，PDF 按页获取 PNG，处理后清零。Flutter 用户主动打开已下载资料时使用 `TemporaryFiles.open` 与 OpenFilex。两端都要在设备上检查系统组件产生的临时副本。

## 5. 图片解码和内存压力

[入口测试](../../apps/native/test/scoped_image_test.dart)覆盖 `ShScopedImage`。回归入口是 Wiki 修订图、内存预览、目录图片和社区配图。传入逻辑宽高、最大解码宽度与设备像素比，按长边上限限制目标像素。业务访问统一经 `StuHelperApiClient`，禁止用 `Image.network`、`NetworkImage` 或不限尺寸的 `Image.memory`、`MemoryImage` 旁路处理。

- **受保护图片**直接解码。先建 `ui.ImmutableBuffer`，再通过 `ui.instantiateImageCodecWithSize` 读取原图比例，选择约束较紧的轴等比缩放。`getNextFrame()` 只取首帧，取帧后释放解码器，用 `RawImage` 展示。即使输入为动图，这条路径也只显示首帧。组件失效、异常或迟到返回时释放对应缓冲区、解码器或图片。
- **允许复用的图片**通过 `ResizeImagePolicy.fit` 限制解码大小。驱逐时使用最外层提供器的键。只驱逐内部 `MemoryImage` 会留下包装后的缓存项。

`main.dart` 启动时调用 `configureStuHelperImageCache()`，默认使用常规档。低内存档需要显式启用。前两项为现有缓存与单图约束，敏感解码总量和并发仍是[设备验收目标](../../spec/mobile/performance.json)。

| 档位 | 共享缓存上限 | 缩略图和内联图长边 | 敏感解码总量目标 | 并发目标 |
|---|---|---|---|---|
| 常规 | 128 项、32 MiB | 1,024 px、1,600 px | 16 MiB | 2 |
| 低内存 | 64 项、16 MiB | 720 px、1,200 px | 8 MiB | 1 |

发生内存压力时，`didHaveMemoryPressure()` 调用 `releaseMemory()`，递增缓存版本、关闭预览、清 HTTP 缓存与敏感内容，并清理图片引用和应用临时文件。用多图、超长图、PDF 和后台恢复组合测量真实峰值。

## 6. 长列表和 Wiki 定位

- [Flutter 架构测试](../../apps/native/test/architecture_test.dart)禁止在业务列表中使用 `shrinkWrap: true`。`Pages<T>` 当前通过 `rows.addAll` 追加数据。3 至 5 页的可恢复窗口仍属规划，内存压力回调不会自动将列表压缩到这个范围。隐藏分支应主动释放重型媒体和敏感内容。
- **Wiki 正文虚拟化与两步锚点定位（状态 `current`，Phase 1B）**
  - `WikiDocument` 每份修订只建立一次 `WikiStructureIndex`。`SliverList.builder` 按视口构建顶层语义块。块内的列表和表格保持完整，超大单块的进一步细分仍需单独评估。
  - 目录、深链和旋转恢复共用 `anchor → node → blockIndex`。离屏跳转先估算滚动距离并从目标块开始布局，再对已挂载标题调用 `Scrollable.ensureVisible` 校正偏移。新跳转或作用域失效会取消旧回调。
  - 节点、深度、表格展开及同校同页同修订的图片清单校验仍适用。

## 7. 原生能力与会话终止

### 凭据和平台桥

普通刷新令牌通过 `SecureVault` 读写。Android 与 iOS 使用 `flutter_secure_storage`，分别配置 AES-GCM 和本机非同步 Keychain。鸿蒙的 `AssetVault` 使用单独注册的 `org.stuhelper.app/vault` 通道。按[鸿蒙说明](../../apps/native/docs/openharmony.md)注册 `StuHelperVault`，缺通道时拒绝操作，禁止回退到 preferences。

Pigeon 输入定义新增的推送、本地认证和受保护存储接口。`make generate` 生成 Dart、Kotlin、Swift 桥及对应 ArkTS 操作清单。核对错误码和 `StandardMessageCodec` 样本，实际能力由各宿主注册，未实现的操作返回不可用。业务页使用 `PushPort`、`LocalAuthenticationPort`、`SecureVault`、文件选择、外部登录与深链端口，禁止直接调用原生通道或厂商 SDK。

### 推送绑定与撤销

公开核心默认没有推送厂商。接入时先确认用户已同意协议并开启通知，再初始化 SDK、请求系统许可和取号。保留最终合并 Manifest、同意前初始化与取号次数均为零的运行记录，以及设备投递和点击结果。

原生令牌会话通过 `PUT /api/v1/auth/sessions/current/push` 绑定设备，通过 `DELETE` 撤回。服务端内部关联令牌族，绑定有效 24 小时，刷新只继承剩余期限。`Config.Push` 提供受保护的路由句柄。禁止把原始注册令牌写入数据库、作业参数或通知信封。

River 通知作业锁定账号后复核同意与租约。事务内回调不访问网络。信封只携带版本、无业务含义的事件标识与白名单类型。打开通知前复核会话，再拉取可读内容。禁止携带身份、学校、课程、评论、审核正文、令牌或直跳 URL。

| 情况 | 验收方法 |
|---|---|
| 主动退出或终态拒绝 | 确认本地停止展示、清理角标并解除旧会话。远端撤销依赖可用凭据和网络。检查 `auth.logoutUnconfirmed`，不要把本地清空当成远端成功回执 |
| 在线解绑、令牌族撤销或注销完成 | 检查服务端撤销记录及该绑定的新增投递数为零 |
| 离线退出或通知已交给厂商 | 记录剩余租约和在途投递，核对旧通知打开后无法呈现受限内容 |

### 生物识别与受保护存储

`BiometricGuard` 可注入为受保护的 `SecureVault`。默认宿主尚未启用硬件认证。由用户主动触发本地确认，启动和后台恢复不得自动弹窗。解封后仍须轮换凭据并由服务端验证会话。禁止用本地认证结果直接换取服务端令牌。

各平台的待验方案包括 Android 的 `BiometricPrompt`、`FlutterFragmentActivity`、Keystore 和 `CryptoObject`，iOS 的 LocalAuthentication 与 `biometryCurrentSet`，以及鸿蒙的 User Authentication Kit 和 HUKS。分别验证回调、文件选择、Face ID 用途声明或按次身份验证。

不得保存原始生物特征。生物特征集合改变后要求硬件密钥失效，并引导用户重新登录 OIDC。禁止静默切回无认证存储。退出时应能直接清除凭据，无需再次识别。

### Linux 测试分层

| 测试层 | 运行方式 | 验证重点 |
| --- | --- | --- |
| 纯 Dart 与 Widget 测试 | Riverpod 注入内存替身（`FakePushPort`、`FakeLocalAuthenticationPort`、`MemoryVault`）与测试 `BinaryMessenger` | 同意前零初始化与零取号调用、取消、锁定、密钥失效、`401/403` 清理、通道序列化、换号隔离 |
| 真实后端集成测试 | 现有 Go 测试服务与真实 PostgreSQL 18 | 令牌族绑定、刷新轮换、设备撤销、令牌族撤销与账号注销清理 |
| 真机平台验收 | Android / iOS / OHOS 签名构建 | 真实 Keystore/Keychain/HUKS、推送到达与点击恢复、锁屏与后台行为 |

Linux 内存替身负责完整验证 Dart 业务状态机，不能替代真实设备的硬件密钥与系统推送验收。
