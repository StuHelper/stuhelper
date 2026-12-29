# StuHelper 原生端

Flutter 应用使用公开核心的 OpenAPI 3.1、用户端八语种词典和设计令牌。Android、iOS 工程在本目录。鸿蒙 NEXT 的 SDK、依赖和 Want 设置见 [OpenHarmony 构建说明](docs/openharmony.md)，移动端运行时、渲染、计算内核、ABI、工具链与验收规范见 [移动端规范索引](../../docs/mobile/README.md)。

## 开发与验证

使用仓库根目录 `.flutter-version` 中的官方稳定版 Flutter 和随附 Dart。版本文件使用 `environment.flutter`，供 CI 的 flutter-action 读取。Go、PostgreSQL 18、Node、pnpm 和 sqlc 的准备步骤见[根目录说明](../../README.md)。在根目录运行以下命令。

```sh
make setup
make generate
make test-native
```

`flutter test` 包含真实数据库联调。指定的 `TEST_DATABASE_URL` 必须指向允许创建一次性库和角色的隔离 PG18 实例。测试通过 `go run ./e2e/miniprogram` 启动使用受限角色的 Go 服务和本地 testoidc，在进程退出时清理。浏览器重定向用测试进程的 HTTP 客户端跟随，设备存储用内存实现。业务请求使用应用的实际客户端。

开发服务需使用手机信任的 HTTPS 证书。在 `apps/native` 运行以下命令，替换示例域名。应用不内置线上地址或账号。开发密码登录仅在后端声明 `auth.local` 时显示，使用隔离开发库。

```sh
flutter run --dart-define=API_ORIGIN=https://campus.example.org
```

## 登录与数据生命周期

- 在后端 `STUHELPER_MOBILE_REDIRECT_URIS` 中精确登记 `org.stuhelper.app://auth/callback`。应用经系统浏览器发起 S256 PKCE，回调只接受单值的 code 与 state。校验回调、状态和本次登录序号后兑换令牌。验证器仅驻内存，授权途中进程被系统回收时需重新发起登录。
- Android 禁用备份和明文流量，iOS 开启 ATS，两个工程均把回调交给 app_links。发布者须配置自己的应用标识、签名和已验证域名。Android App Links 与 iOS Universal Links 见下方示例。
- Access Token 只驻内存。刷新令牌由 Android Keystore 包装的 AES-GCM 或 iOS 本机 Keychain 保存。登录后按当前协议版本取得同意。回前台立即复核会话。刷新令牌失效或会话拒绝会清空凭据、取消传输并替换整棵用户界面。业务 403 清缓存、清审核状态并重新查询主体。
- 首页、学习、广场和我的分别保留独立导航栈。访客可以浏览外壳、切换语言和主题或阅读公开协议。登录后按有效的本机选校、账号首选学校、唯一活跃学校的顺序确定学校，多校未选时打开搜索面板。只有勾选设为默认学校才更新账号偏好。校级请求使用 URI 传递学校，切校重置相关分支和缓存，保留当前登录凭据。课程和教师详情进入评课，内容卡右上角按实际作用域显示审核入口。轻扫只选择操作，提交还需显式确认。后台、离页和撤权释放审核内容、反查结果和预览。
- 文件按 4 MiB 顺序发送。审核附件限制为 PDF、PNG、JPEG、GIF、WebP、纯文本、Markdown，最大 50 MiB。文本视图展示前 256 KiB，Markdown 按纯文本展示。PDF 使用 MIT 许可的 [pdfrx](https://pub.dev/packages/pdfrx) 从内存渲染。普通资料的下载凭据由后端签发，用户主动打开文件时才创建受控临时文件，Office 文档交给系统查看器。系统查看器接收的副本由该应用管理。

## 契约和生成

`make generate` 先导出 `bin/openapi.json`，再由 `scripts/prepare-flutter-api.mjs` 为 Dart 生成临时视图。Huma 对群组和资料的同形路径分别使用读短码与写 UUID 参数，swagger_parser 校验时要求同形路径共享参数名。临时视图合并这两对路径，GET 的 ID 仍传短码。通知响应的标题键、类别、收件箱和目标状态保留服务端原始字符串，查询过滤器仍受枚举约束。新增标题缺少译文时显示通知中心标题，未知目标状态不提供跳转。原始 OpenAPI 和 TS 输入不变。

二进制操作由生成脚本提取为独立路径表。公开单文件下载收到 307 时，仅请求一次 HTTPS 签名地址，不转发会话头，也不跟随下一次重定向。工单附件下载沿用服务端全局 feedback.read 权限，工单提交者可查看附件名称和状态。

`swagger_parser.yaml` 使用源契约路径。运行时由 Make 显式传入规范化后的 `.dart_tool/native.json`。JSON DTO 和 Retrofit 接口位于 `lib/api/generated`。设计令牌和消息表来自仓内生成脚本。修改源文件后在仓库根目录重新运行生成并核对漂移。禁止手改生成结果。

## 界面回归

在本目录执行 `flutter test test/golden_test.dart test/golden_layout_test.dart`。基线文件位于 `test/goldens/<语言>/<主题>-<宽度>/`，覆盖首页访客、待认证和已认证状态、侧栏、发现、学习、教师、广场、个人页、发布面板、登录、协议、消息和设置。检查布局或翻译变更后用 `flutter test --update-goldens test/golden_test.dart` 更新并复查差异。合成数据仅用于界面测试。测试专用字体采用 Noto 子集，许可见 [字体许可](test/fonts/LICENSE)。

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
