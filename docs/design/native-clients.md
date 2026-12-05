---
type: design
status: Accepted
updated: 2026-12-05
---

# 原生多端设计

Web 与 stuhelper-admin 已交付，共享 SDK（`stuhelper-sdk-ts`）与企业主体微信小程序（`stuhelper-miniprogram`）已启动实施。Android、iOS 与 HarmonyOS 仍延期。

## 目标与范围

各端共用协议与业务规则，各自负责界面、导航、生命周期和平台能力。微信小程序与 Web 共享 `@stuhelper/sdk`，页面层用原生组件实现。详见[客户端规格](../spec/native-clients.md)。

## 技术路线与理由

| 平台 | 建议技术 | 登录与平台能力 |
| --- | --- | --- |
| Web / Admin | TypeScript + Vue 3；公开内容需要 SEO 时采用 SSR/预渲染 | BFF HttpOnly/Secure cookie、CSRF、服务端会话，权限由服务端检查 |
| 共享 TS SDK | `stuhelper-sdk-ts`（`@stuhelper/sdk`），零运行时依赖 | 分域导出，提供 `Transport` 抽象、错误归一化、幂等状态机与评课解码 |
| 微信小程序 | `stuhelper-miniprogram`（原生 TypeScript + WXML/WXSS） | 企业主体 `<web-view>` 业务域名显式绑定 Casdoor SSO，使用 Bearer 会话 |
| Android | Kotlin + Jetpack Compose（延期） | 系统浏览器/Custom Tabs + PKCE、App Links、系统安全存储和推送 |
| iOS | Swift + SwiftUI（延期） | ASWebAuthenticationSession + PKCE、Universal Links、Keychain、APNs |
| HarmonyOS | ArkTS + ArkUI（延期） | 平台支持的浏览器授权/回跳、应用安全存储和华为推送 |

多套 UI 和发行流程会增加维护工作，因此按端分阶段交付。微信小程序首期聚焦登录绑定、条款同意、课程与教师目录、评课读写、我的课表、收藏、通知与学生认证，关闭 iOS 虚拟支付入口。

## 共享边界

- `@stuhelper/sdk` 承接错误码归一化、跨运行时校验、幂等写入防重、评课 v1 纯 JS 编解码、会话与能力状态机以及核心业务 API。
- Web 通过 `@stuhelper/sdk/transport/browser` 接入同源 Cookie 与 CSRF；小程序通过 `@stuhelper/sdk/transport/wechat` 封装 `wx.request` 与 Bearer 令牌。
- 设计 token 与八语言（含阿拉伯语 RTL）在各端按原生样式和分包规则落地；学生资格、可见性、权限和审核统一留在服务端。

## 登录与平台适配机制

浏览器使用 BFF 保存 OIDC 会话，由后端校验 Cookie、Origin 和 CSRF。微信小程序使用无 Cookie 的不透明 Bearer 会话令牌，服务端将 Cookie 与 Bearer 传输类型严格隔离，禁止互用。

企业主体微信小程序通过 `wx.login()` 向后端换取微信平台身份。未绑定账号时，打开自有备案业务域名的 `<web-view>` 完成 Casdoor OIDC 登录与显式确认。

确认后服务端仅签发短时一次性 `exchange_code` 回跳原生页换取 Bearer 会话，不在 URL 或 `postMessage` 传递访问令牌。微信端同样接入 `consent_required` 法律条款门禁与 30 分钟上游复核。

## 构建与发行

`stuhelper-sdk-ts` 输出确定性 ESM 产物并由 `stuhelper-web` 与 `stuhelper-miniprogram` 固定提交消费。`stuhelper-miniprogram` 在 Linux 上通过 esbuild 编译至 `dist/`，并检查八语言完整性与 2 MB 主包体积预算。

公开仓库的 `project.config.json` 仅保留占位 `appid`，真实 `AppID` 与 `AppSecret` 留在仓库外受限私有配置中。模拟器、真机预览与提审按阶段分别验收。

## 风险与确认范围

Android、iOS、HarmonyOS 的排期、最低系统版本与多语言 SDK 仓库（`stuhelper-sdk-kotlin` 等）仍延后实施。微信小程序资料大文件传输与第三方云盘域名白名单方案将在后续阶段单独确认。

官方参考：[Android Compose](https://developer.android.com/compose)、[SwiftUI](https://developer.apple.com/swiftui/)、[ArkUI](https://developer.huawei.com/consumer/cn/arkui/devstart/)、[微信小程序](https://developers.weixin.qq.com/miniprogram/dev/framework/)、[RFC 8252](https://www.rfc-editor.org/rfc/rfc8252)。
