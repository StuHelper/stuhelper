---
type: design
status: Accepted
updated: 2026-12-09
---

# 原生多端设计

Web 与 `stuhelper-admin` 已上线，跨端共享包 `stuhelper-sdk-ts` 与企业主体微信小程序 `stuhelper-miniprogram` 已启动开发。Android、iOS 与 HarmonyOS 原生手机客户端暂缓，并预留手机端直连教务系统的核验架构。

## 多端定位与共用边界

不同终端按各自的使用场景设计界面与交互，底层共用 `@stuhelper/sdk` 接口客户端、八语言词典规范和服务端 `/api/v1/system/capabilities` 功能开关：

- **Web 端（`stuhelper-web`）**：面向电脑浏览器的大屏高密度操作场景，适合多条件筛选找课、同课多教师并排对比、批量浏览资料目录以及撰写长篇评课。
- **微信小程序与后续手机 App（`stuhelper-miniprogram` / iOS / Android / HarmonyOS）**：面向手机端随时打开的高频轻交互与校园社交场景，重点服务课表速查、快速查课查老师、简短互动、消息通知以及校园墙和群聊。
- **按服务端能力开放入口**：所有客户端根据 `/api/v1/system/capabilities` 控制页面与按钮显隐；后端未启用的模块直接隐藏或提示暂未开放，生产包不使用本地假数据兜底。
- **八语言与静态文案检查**：各端统一支持八种语言和阿拉伯语 RTL 布局；Web/Admin 的 `.vue`、`.ts` 与微信小程序的 `.wxml`、`.ts` 均由静态检查器拦截未走翻译词典的硬编码文本。

## 各端技术选型

| 终端 | 技术选型 | 会话传输与平台能力 |
| --- | --- | --- |
| Web / Admin | TypeScript + Vue 3 + Vite + `@tanstack/vue-query` + `Pinia`（仅存本地界面状态）+ `@vueuse/router` | 同源 `HttpOnly`/`Secure` Cookie、CSRF 校验、URL `?query` 参数同步与服务端实时鉴权 |
| 跨端 TS SDK | `stuhelper-sdk-ts`（`@stuhelper/sdk`），不依赖具体宿主全局变量，支持 ESM Tree-shaking | 提供全模块 OpenAPI 类型、`openapi-fetch`、`Valibot` 校验、`@tanstack/query-core`、`@yornaath/batshit` 批量合并及 `403 challenge_required` 验证重放 |
| 微信小程序 | `stuhelper-miniprogram`（原生 TypeScript + WXML/WXSS） | 企业主体 `<web-view>` 业务域名显式绑定 Casdoor SSO，使用 Bearer 会话令牌与分包按需加载 |
| Android | Kotlin + Jetpack Compose（暂缓） | Custom Tabs + S256 PKCE、App Links、Android Keystore、系统推送与手机直连教务 |
| iOS | Swift + SwiftUI（暂缓） | `ASWebAuthenticationSession` + S256 PKCE、Universal Links、Keychain、APNs 与手机直连教务 |
| HarmonyOS | ArkTS + ArkUI（暂缓） | 系统浏览器授权 + PKCE、HUKS 安全存储、华为推送与手机直连教务 |

`@stuhelper/sdk` 核心代码不引用浏览器 `window`/`document` 或微信 `wx` 对象，支持按子路径 Tree-shaking，不在生产构建中打入完整的 OpenAPI JSON 文件，也不将 `dist/` 编译目录提交进 Git。

Web 通过 `@stuhelper/sdk/transport/browser` 使用同源 Cookie、CSRF 头与 `ETag` 缓存协商；小程序通过 `@stuhelper/sdk/transport/wechat` 封装 `wx.request` 与 Bearer 令牌；两端共用 RFC 9457 错误解析、幂等提交锁、批量字典查询合并与风控验证码挂起重放。

## 登录与会话隔离

浏览器端使用后端 BFF 会话 Cookie 并校验 `Origin` 与 CSRF；微信小程序使用不透明 Bearer 会话令牌，服务端严格区分 Cookie 会话与 Bearer 会话，不允许混用。

微信小程序先通过 `wx.login()` 向后端换取微信身份；尚未绑定平台账号时，打开自有备案业务域名下的 `<web-view>` 完成 Casdoor OIDC 登录并由用户本人确认绑定。

确认绑定后，服务端只下发短时一次性 `exchange_code` 跳回小程序原生页换取 Bearer 会话，不在 URL 参数或 `postMessage` 中传输长期访问令牌。小程序同样接入 `consent_required` 用户协议门禁与定期会话复核，并关闭 iOS 端虚拟支付与充值入口。

## 手机 App 直连教务核验设计（Client-Side Attested Sync）

针对后续 Android、iOS 与 HarmonyOS 原生客户端，设计由手机端直接访问学校教务系统、服务端校验挑战签名的同步方式（Client-Side Attested Sync），避免服务端代存教务密码或集中请求触发学校出口限流：

1. **教务密码只存手机硬件安全区**：用户的教务账号与密码仅加密保存在本机硬件安全存储（iOS Keychain / Android Keystore / HarmonyOS HUKS）内，不上传到 StuHelper 服务器。
2. **手机本地网络直连教务**：App 直接从用户手机所处的校园网或移动网络访问学校教务系统拉取本人课表、选课记录和学期信息，分散请求来源，减轻平台后端压力。
3. **服务端一次性挑战与设备证明**：开始同步前，App 先向 StuHelper 后端申请绑定当前账号、学校与短有效期的随机 `nonce`；手机拉取并解析课表后，附上系统设备完整性证明（App Attest / Play Integrity / 鸿蒙设备证明）、教务原始响应关键摘要与本地密钥签名一并提交。
4. **验签通过后更新个人选课记录**：服务端核实 `nonce` 未过期未重放、设备证明与签名有效且课程字段合法后，更新该用户的个人选课记录与评课选课标签依据；校验异常的请求直接拒绝并记入风控分数，不写入公共课程目录。

## 构建与校验

`stuhelper-web`、`stuhelper-admin` 与 `stuhelper-miniprogram` 按锁定版本安装 `@stuhelper/sdk`。`stuhelper-miniprogram` 在 Linux CI 中通过 esbuild 编译，自动检查八语言词条完整性、`.wxml`/`.ts` 硬编码文本与 2 MiB 主包体积上限。

公开仓库的 `project.config.json` 只填占位 `appid`，真实微信 `AppID` 与密钥放在仓库外的私有环境配置中。原生三端的具体排期、原生语言 SDK 仓库以及各校直连教务解析细节在启动对应客户端开发时单独确认。

官方参考：[Android Compose](https://developer.android.com/compose)、[SwiftUI](https://developer.apple.com/swiftui/)、[ArkUI](https://developer.huawei.com/consumer/cn/arkui/devstart/)、[微信小程序](https://developers.weixin.qq.com/miniprogram/dev/framework/)、[RFC 8252](https://www.rfc-editor.org/rfc/rfc8252)。
