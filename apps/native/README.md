# StuHelper 原生端

Flutter 应用使用公开核心的 OpenAPI 3.1、用户端八语种词典和设计令牌。Android、iOS 工程在本目录。鸿蒙 NEXT 的 SDK、依赖和 Want 设置见 [OpenHarmony 构建说明](docs/openharmony.md)，移动端运行时、渲染、计算内核、ABI、工具链与验收规范见 [移动端规范索引](../../docs/mobile/README.md)。

## 开发与验证

使用 [.flutter-version](../../.flutter-version) 锁定的 Flutter Stable 和随附 Dart。按[开发环境清单](../../README.md#开发与测试)准备 Go、Node、pnpm、rustup、libclang 和生成工具，在根目录执行。

```sh
make setup
make generate
make test-native
```

完整测试用 `make test-native`，它先编译宿主机 Rust 动态库。直接运行 `flutter test` 不会准备该库。Linux 测试默认查找 `target/release` 或 `target/debug` 下的 `libstuhelper_core_ffi.so`。其他路径请设置 `STUHELPER_CORE_FFI_LIB`，例如在 macOS 从仓库根目录指定 `$PWD/target/release/libstuhelper_core_ffi.dylib`。

数据库可用本机 PG18 的 `initdb`、`pg_ctl`（用 `STUHELPER_TEST_PG_BIN` 指向所在目录），也可将 `TEST_DATABASE_URL` 指向允许建库和建角色的隔离实例。`go run ./e2e/miniprogram` 启动受限角色的 Go 服务和本地 testoidc，进程退出时清理。测试客户端跟随浏览器重定向，设备存储使用内存替身，业务请求使用应用本身的客户端。

开发服务需使用手机信任的 HTTPS 证书。在 `apps/native` 运行以下命令，替换示例域名。应用不内置线上地址或账号。开发密码登录仅在后端声明 `auth.local` 时显示，使用隔离开发库。

```sh
flutter run --dart-define=API_ORIGIN=https://campus.example.org
```

## 登录与数据生命周期

- 在后端 `STUHELPER_MOBILE_REDIRECT_URIS` 中精确登记 `org.stuhelper.app://auth/callback`。应用经系统浏览器发起 S256 PKCE，回调只接受单值的 code 与 state。校验回调、状态和本次登录序号后兑换令牌。验证器仅驻内存，授权途中进程被系统回收时需重新发起登录。
- Android 禁用备份和明文流量，iOS 开启 ATS，两个工程均把回调交给 app_links。发布者须配置自己的应用标识、签名和已验证域名。Android App Links 与 iOS Universal Links 见下方示例。
- 访问令牌只驻内存。刷新令牌保存在 Android Keystore 保护的存储或 iOS 本机 Keychain 中。登录后按当前协议版本取得同意，回到前台复核会话。启动断网时显示恢复错误。确认凭据失效后清理会话并取消传输。业务 403 和局部拒绝的区别见[运行时说明](../../docs/mobile/runtime.md)。
- 首页、学习、广场和我的分别保留导航栈。访客可切换语言、主题和阅读公开协议。登录后先核对待恢复链接指定的有效学校，再看当前学校、本机记录、账号首选学校和唯一活跃学校。仍未选定时，接受扩展提供的唯一有效建议，最后才请用户选择。只有勾选设为默认学校才更新账号偏好。
- 切校会重置相关分支和缓存，保留登录凭据。课程和教师详情可进入评课。内容卡按权限显示审核入口，轻扫只选操作，提交还须确认。退到后台、离页或撤权时释放审核内容、反查结果和预览。
- 文件按 4 MiB 顺序发送。审核附件限制为 PDF、PNG、JPEG、GIF、WebP、纯文本、Markdown，最大 50 MiB。文本视图展示前 256 KiB，Markdown 按纯文本展示。PDF 使用 MIT 许可的 [pdfrx](https://pub.dev/packages/pdfrx) 从内存渲染。普通资料的下载凭据由后端签发，用户主动打开文件时才创建受控临时文件，Office 文档交给系统查看器。系统查看器接收的副本由该应用管理。

## 契约和生成

`make generate` 先导出 `bin/openapi.json`，再由 `scripts/prepare-flutter-api.mjs` 为 Dart 生成临时视图。Huma 对群组和资料的同形路径分别使用读短码与写 UUID 参数，swagger_parser 校验时要求同形路径共享参数名。临时视图合并这两对路径，GET 的 ID 仍传短码。通知响应的标题键、类别、收件箱和目标状态保留服务端原始字符串，查询过滤器仍受枚举约束。新增标题缺少译文时显示通知中心标题，未知目标状态不提供跳转。原始 OpenAPI 和 TS 输入不变。

二进制操作由生成脚本提取为独立路径表。公开单文件下载收到 307 时，仅请求一次 HTTPS 签名地址，不转发会话头，也不跟随下一次重定向。工单附件下载沿用服务端全局 feedback.read 权限，工单提交者可查看附件名称和状态。

`swagger_parser.yaml` 使用源契约路径。运行时由 Make 显式传入规范化后的 `.dart_tool/native.json`。JSON DTO 和 Retrofit 接口位于 `lib/api/generated`。设计令牌和消息表来自仓内生成脚本。修改源文件后在仓库根目录重新运行生成并核对漂移。禁止手改生成结果。

## 界面回归

在本目录执行 `flutter test test/golden_test.dart test/golden_layout_test.dart`。两套测试的覆盖范围不同。

| 测试 | 覆盖范围 |
|---|---|
| 截图基线 | 中文、英文、俄文、阿拉伯文 × 320、375、430 三种宽度 × 明暗两种主题 × 14 个场景，共 336 张 |
| 布局回归 | 全部八种语言，在 320 × 760 和 812 × 375 下检查 150% 字号 |

截图保存在 `test/goldens/<语言>/<主题>-<宽度>/`，覆盖三种首页身份、侧栏、发现、学习、教师、广场、个人页、发布面板、登录、协议、消息和设置。确认视觉变化符合预期后，运行 `flutter test --update-goldens test/golden_test.dart` 并复查差异。界面测试使用合成数据，Noto 子集的授权见[字体许可](test/fonts/LICENSE)。

## 导航与扩展入口

扩展入口通过 `StuHelperNativeExtension.entries` 注册。侧栏汇总身份、个人摘要、个人服务和首页服务入口，按路由和参数去重。个人页顶部三张卡只读取入口元数据，动态摘要在单独的受保护区域显示。标题、能力、校级要求和权限由对应的 `AppRouteMeta` 控制。独立敏感流程声明 `sensitive: true`，使用根导航。分页面声明 `sliver: true`，用 `slivers` 组合 `box` 和 `Pages<T>`，异步的 Sliver 使用 `Load.sliver`。

## 已验证 HTTPS 回调示例

使用自有域名时，同时改服务端允许列表和构建参数，例如 `--dart-define=AUTH_CALLBACK=https://campus.example.org/app/callback`。确保回调不会进入日志、分析 SDK 或第三方跳转。

Android 在 MainActivity 中增加独立的过滤器，在域名的 `/.well-known/assetlinks.json` 发布包名和发布证书摘要。

```xml
<intent-filter android:autoVerify="true">
  <action android:name="android.intent.action.VIEW" />
  <category android:name="android.intent.category.DEFAULT" />
  <category android:name="android.intent.category.BROWSABLE" />
  <data android:scheme="https" android:host="campus.example.org" android:path="/app/callback" />
</intent-filter>
```

iOS 在 Runner 的 Associated Domains 添加 `applinks:campus.example.org`，并发布匹配 Team ID、Bundle ID 和回调路径的 `/.well-known/apple-app-site-association`。保留 `FlutterDeepLinkingEnabled=false`。打包前用已签名客户端验证冷启动、热回调、撤销会话和重启恢复。

## 移动端分域规范入口

- 运行时启动、缓存信任域、图片降采样、长列表与原生系统能力接口见 [移动端运行时规范](../../docs/mobile/runtime.md)。
- 三端 Impeller 渲染策略与脱敏帧时间观测见 [移动端渲染规范](../../docs/mobile/rendering.md)。
- 共享 Rust 纯计算内核边界与薄版本化 C ABI 见 [计算内核规范](../../docs/mobile/kernel.md) 与 [ABI 规范](../../docs/mobile/abi.md)。
- 跨端构建工具链与设备验收标准见 [工具链规范](../../docs/mobile/toolchain.md) 与 [验收规范](../../docs/mobile/acceptance.md)。
