# OpenHarmony NEXT 构建和验收

Linux CI 使用官方 Flutter 验证 Dart 应用。HAP 使用 [OpenHarmony-SIG/flutter_flutter](https://gitcode.com/openharmony-sig/flutter_flutter) 的独立 SDK 和 DevEco 工具链。建议把公开仓的待验证提交检出至独立构建目录，避免覆盖官方 SDK 的工程和依赖锁。

## SDK 与包

使用包含 Dart 3.13 以上与 material_ui 的匹配版本。当前候选分支为 `oh-3.50.0-preview`，本次核对的提交为 `9b4e3db89ed77afbfe625e074e78b70e4c6d928e`。这是预览分支，发布前仍需核对 SDK、ABI、签名和真机支持。按该 SDK 的 README 配置 `DEVECO_SDK_HOME`、ohpm、hvigor、Node 和 hdc。以下操作限独立目录。

```sh
export PATH="$OHOS_FLUTTER_ROOT/bin:$PATH"
flutter --version
flutter doctor -v
cd apps/native
flutter create --platforms ohos --no-pub --project-name stuhelper_native --org org.stuhelper .
cp ohos_overrides.yaml.example pubspec_overrides.yaml
flutter pub get
flutter analyze --fatal-infos
```

核对生成器没有覆盖现有 `lib`、`pubspec.yaml` 和测试。模板锁定 OpenHarmony TPC 维护的 [CPF-Flutter](https://gitcode.com/CPF-Flutter) 插件提交，包含 url_launcher、app_links、open_filex 和 path_provider。file_picker 采用 [oh-flutter 的版本](https://gitcode.com/oh-flutter/file_picker)，支持 `pickFile` 与流读取。PDF 采用 [OHOS PDFium 适配](https://gitcode.com/oh-flutter/pdfrx) 的四个工作区包，构建时核对 arm64-v8a 和该 SDK 的原生库加载规则。覆盖文件只用于鸿蒙构建，禁止回写常规锁文件。

## 安全存储

模板保留 flutter_secure_storage 和联邦插件的覆盖条目。该版本的 OHOS 适配将部分密钥材料保存在 preferences，单独启用它无法证明硬件密钥隔离。StuHelper 在 OHOS 上使用 `AssetVault` 调用系统 [Asset Store Kit](https://developer.huawei.com/consumer/en/doc/harmonyos-references/js-apis-asset/)，只存一个应用私有的刷新令牌，首次解锁后可读，禁止同步。缺少通道时操作失败，禁止回退到 preferences。

把 `ohos_template/StuHelperVault.ets` 复制到 `ohos/entry/src/main/ets/entryability/`，在 EntryAbility 导入 `import { StuHelperVault } from './StuHelperVault'`。在 `configureFlutterEngine(flutterEngine: FlutterEngine)` 保留父类调用和现有 GeneratedPluginRegistrant 注册，随后调用 `StuHelperVault.register(flutterEngine)`。应用不申请持久化资产权限。发布前在目标设备确认资产服务可用、底层 HUKS 保护、锁屏与首次解锁行为、覆盖写和删除结果。

## 网络与 Want

在 `ohos/entry/src/main/module.json5` 的 module 中合并以下配置，保留现有入口、启动图标和桌面 skills。不要给应用添加广泛文件读取权限。

```json5
{
  requestPermissions: [{ name: "ohos.permission.INTERNET" }],
  abilities: [{
    name: "EntryAbility",
    exported: true,
    launchType: "singleton",
    skills: [{
      actions: ["ohos.want.action.viewData"],
      entities: ["entity.system.browsable"],
      uris: [{ scheme: "org.stuhelper.app", host: "auth", path: "callback" }]
    }]
  }]
}
```

系统浏览器回跳 `org.stuhelper.app://auth/callback` 时，冷启动的 Want 与运行中的 `onNewWant` 都需传给 FlutterAbility 的父类实现。app_links 从 Want 读取 URI，交给 Dart 校验。后端允许列表须逐字一致。使用 HTTPS App Linking 时同步调整域名关联文件、skills、白名单和 `AUTH_CALLBACK`。只允许受信任的 HTTPS API 源。

## 构建基础 HAP

在独立检出的 `apps/native` 目录中操作。先通过 DevEco Studio 配置应用标识、签名和目标设备。下例用于基础功能检查，默认使用 Dart 校验 Wiki 结构。

```sh
flutter build hap --release --dart-define=API_ORIGIN=https://campus.example.org
flutter devices
hdc list targets
```

安装签名 HAP 后检查系统浏览器登录、一次性码回跳、杀进程恢复、在另一设备撤销会话后的前台复核、4 MiB 以上文件上传、审核反查与附件在后台清空、阿拉伯语 RTL 和 1.5 倍字号。官方 SDK 下的覆盖依赖解析和 Dart 分析不能替代 ArkTS 编译或这些设备测试。

## 验证原生索引和两种渲染后端

1. 取同一提交的 `ohos-arm64` 制品，核对清单与摘要。将 `libstuhelper_core.so` 装配到 `ohos/entry/libs/arm64-v8a/`。目标须为 `aarch64-unknown-linux-ohos`，使用 OHOS SDK 的 Clang 和 sysroot。用 `readelf -h`、`readelf -d` 和 `nm -D` 核对架构、依赖和导出，禁止用普通 Linux ARM64 库替代。
2. 按所选 SDK 的实际构建配置分别准备 Impeller/Vulkan 候选包和关闭 Impeller 的 Skia/OpenGLES 诊断包。每次构建都开启原生索引，并在下一次构建前单独保存签名 HAP 与摘要。

   ```sh
   flutter build hap --release --dart-define=API_ORIGIN=https://campus.example.org \
     --dart-define=STUHELPER_CORE_FFI=true
   ```

3. 逐包安装，记录 SDK 提交、HAP 摘要、启动日志里的实际渲染后端、动态库加载和 ABI 校验结果。打开含目录和表格的长 Wiki，验证索引、跳转与滚动。核对 indexWiki（`apps/native/lib/core/wiki_index.dart`） 走 FFI，不能仅凭页面打开判定原生库可用。视觉效果须兼容 OpenGLES。

## 升级预览 SDK 时复核

上方候选提交中，`FlutterLoader.ets` 从 `buildinfo.json5` 读取 `enable_impeller`，`ohos_builder.dart` 写入 `rawfile`。检查 `ohos_main.cpp` 与 `platform_view_ohos.cpp` 的两条初始化路径，鸿蒙需要分别验证两个后端。

`native_assets/targets.dart` 内部保留 `OS.ohos`，传给第三方构建钩子的目标可能显示为 `OS.linux`。按明确的目标三元组选择库。另见[渲染规范](../../../docs/mobile/rendering.md)和[工具链](../../../docs/mobile/toolchain.md)。
