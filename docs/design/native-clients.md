---
type: design
status: Accepted
updated: 2026-12-09
---

# 原生多端设计

Web 与 stuhelper-admin 已交付，共享 SDK（`stuhelper-sdk-ts`）与企业主体微信小程序（`stuhelper-miniprogram`）已启动实施。Android、iOS 与 HarmonyOS 原生端仍延期，并提前确立端侧直连教务的安全减压架构。

## 多端产品定位与共享边界

各端 UI 形态依据终端场景因地制宜，底层严格共享 `@stuhelper/sdk` 契约、八语言规范与服务端 `/api/v1/system/capabilities` 门禁：

- **Web 端（`stuhelper-web`）**：定位于 **PC 桌面严谨高密度生产力工具**，承载深度多维筛选、同课多教师横向对比、资料目录批量浏览与长文评课编辑。
- **微信小程序与未来原生 App（`stuhelper-miniprogram` / iOS / Android / HarmonyOS）**：定位于 **移动端高频轻交互与校园社交入口**，承载课表速查、快速查课查师、轻互动评价、站内通知与校园墙/群聊。
- **能力门禁与零生产假数据**：各端所有入口严格受服务端 `capabilities` 开关控制；后端未启用某模块时隐藏或提示未开通，严禁在生产构建中使用本地 Mock 假数据充数。
- **八语言与零裸文本**：各端统一支持八种语言及阿拉伯语 RTL 排版；微信小程序 `.wxml` 与 `.ts` 同样纳入裸文本零容忍静态检查，严禁硬编码裸中文。

## 技术路线与标准栈

| 平台 | 技术栈 | 登录、传输与平台能力 |
| --- | --- | --- |
| Web / Admin | TypeScript + Vue 3 + Vite + `@tanstack/vue-query` + `Pinia`（仅本地 UI）+ `@vueuse/router` | BFF `HttpOnly`/`Secure` Cookie、CSRF、URL `?query` 深链与服务端实时鉴权 |
| 共享 TS SDK | `stuhelper-sdk-ts`（`@stuhelper/sdk`），宿主无关且支持 ESM Tree-shaking | 唯一契约出口：OpenAPI 生成类型、`openapi-fetch`、`Valibot` 静态校验、`@tanstack/query-core`、`@yornaath/batshit` 微批合并与 `403 challenge_required` 挂起重放 |
| 微信小程序 | `stuhelper-miniprogram`（原生 TypeScript + WXML/WXSS） | 企业主体 `<web-view>` 业务域名显式绑定 Casdoor SSO，使用 Bearer 会话与分包加载 |
| Android | Kotlin + Jetpack Compose（延期） | Custom Tabs + S256 PKCE、App Links、Android Keystore、推送与端侧直连教务 |
| iOS | Swift + SwiftUI（延期） | `ASWebAuthenticationSession` + S256 PKCE、Universal Links、Keychain、APNs 与端侧直连教务 |
| HarmonyOS | ArkTS + ArkUI（延期） | 系统浏览器授权 + PKCE、HUKS 安全存储、华为推送与端侧直连教务 |

`@stuhelper/sdk` 废除“零运行时依赖”旧教条，改为**宿主平台无关（不耦合浏览器 DOM、`window`/`document` 或微信 `wx` 全局对象）且支持 ESM Tree-shaking**。严禁在生产包内嵌未裁剪的完整 OpenAPI JSON，严禁将编译产物 `dist/` 提交进 Git。

Web 通过 `@stuhelper/sdk/transport/browser` 接入同源 Cookie、CSRF 与 `ETag` 协商；小程序通过 `@stuhelper/sdk/transport/wechat` 封装 `wx.request` 与 Bearer 令牌；两类传输共用错误码归一化、幂等写锁、`@yornaath/batshit` 字典合并与风控挑战挂起重放拦截器。

## 登录与平台适配机制

浏览器使用 BFF 保存 OIDC 会话，由后端校验 Cookie、Origin 和 CSRF。微信小程序使用无 Cookie 的不透明 Bearer 会话令牌，服务端将 Cookie 与 Bearer 传输类型严格隔离，禁止互用。

企业主体微信小程序通过 `wx.login()` 向后端换取微信平台身份。未绑定账号时，打开自有备案业务域名的 `<web-view>` 完成 Casdoor OIDC 登录与显式确认。

确认后服务端仅签发短时一次性 `exchange_code` 回跳原生页换取 Bearer 会话，不在 URL 或 `postMessage` 传递访问令牌。微信端同样接入 `consent_required` 法律条款门禁与上游会话复核，并关闭 iOS 虚拟支付入口。

## 原生 App 端侧直连教务架构（Client-Side Attested Sync）

面向未来 Android、iOS 与 HarmonyOS 原生客户端，规划去中心化的**端侧直连教务与服务端挑战签名核验架构（Client-Side Attested Sync）**，在保障安全与合规的前提下彻底消除中心化托管教务密码和出口 IP 限流瓶颈：

1. **端侧硬件级凭据隔离**：用户教务账号与凭据仅加密保存在手机本地硬件安全区（iOS Keychain / Android Keystore / HarmonyOS HUKS），绝不上传至 StuHelper 服务端持久化。
2. **手机直连高校教务源**：原生 App 直接从用户个人网络环境（校园网或移动网络）请求高校教务系统抓取本人课表、选课记录与学期信息，避免集中代抓触发教务反爬与中心服务器带宽压力。
3. **服务端挑战与数字签名核验**：同步开始前，App 向 StuHelper 服务端请求绑定当前账号、学校与短时有效期的随机挑战 `nonce`；端侧抓取并规范化课表/选课快照后，连同设备完整性证明（App Attest / Play Integrity / 鸿蒙设备证明）、教务响应关键证据摘要与端侧密钥签名提交至服务端。
4. **最小化核验落库**：服务端核验挑战未过期未重放、签名与设备证明有效以及结构化字段合法后，才更新当前用户的选课投影与 `enrollment_status` 计算依据；异常或伪造载荷直接拒绝并进入风控计分，不污染公共目录。

## 构建、校验与风险范围

`stuhelper-sdk-ts` 源码随版本发布至包仓库或锁定版本供 `stuhelper-web`、`stuhelper-admin` 与 `stuhelper-miniprogram` 消费。`stuhelper-miniprogram` 在 Linux 上通过 esbuild 编译并核验八语言完整性、`.wxml`/`.ts` 零裸文本与 2 MiB 主包体积预算。

公开仓库的 `project.config.json` 仅保留占位 `appid`，真实 `AppID` 与 `AppSecret` 留在仓库外受限私有配置中。Android、iOS、HarmonyOS 的排期、多语言原生 SDK 仓库及 `Client-Side Attested Sync` 的学校协议适配细节按后续阶段单独确认。

官方参考：[Android Compose](https://developer.android.com/compose)、[SwiftUI](https://developer.apple.com/swiftui/)、[ArkUI](https://developer.huawei.com/consumer/cn/arkui/devstart/)、[微信小程序](https://developers.weixin.qq.com/miniprogram/dev/framework/)、[RFC 8252](https://www.rfc-editor.org/rfc/rfc8252)。
