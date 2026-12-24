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

## 构建与设备检查

在 DevEco Studio 中设置应用标识、签名和目标设备后执行以下命令。

```sh
flutter build hap --release --dart-define=API_ORIGIN=https://campus.example.org
flutter devices
hdc list targets
```

安装签名 HAP 后检查系统浏览器登录、一次性码回跳、杀进程恢复、另一设备踢下线后的前台复核、4 MiB 以上文件上传、审核反查与附件在后台清空、阿拉伯语 RTL 和 1.5 倍字号。官方 SDK 下的覆盖依赖解析和 Dart 分析不能替代 ArkTS 编译或这些设备测试。
