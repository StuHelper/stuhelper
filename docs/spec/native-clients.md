---
type: spec
status: Accepted
updated: 2026-12-06
---

# 原生客户端行为

## 范围与适用情况

本规格适用于企业主体微信小程序（`stuhelper-miniprogram`）及后续 Android、iOS 与 HarmonyOS 原生客户端。共享 TS 协议层由 `stuhelper-sdk-ts` 提供，架构见[原生多端设计](../design/native-clients.md)。

## 身份与会话

微信小程序采用独立无 Cookie 的 Bearer 会话令牌（`Authorization: Bearer <token>`），与浏览器 `HttpOnly` Cookie 会话在持久化与鉴权层严格隔离，禁止混用或互转，且客户端不内置 `AppSecret` 或 OIDC client secret。

`wx.login()` 仅证明对应 appid 下的微信平台身份。未绑定 StuHelper SSO 账号时，必须经自有业务域名 `<web-view>` 完成 Casdoor OIDC 登录与用户显式确认；严禁凭邮箱、手机号或 openid 猜测关联账号。

绑定确认后，服务端仅通过回跳提供短时一次性 `exchange_code`，原生页结合原发起 `bind_token` 原子换取 Bearer 会话，严禁通过 URL、二维码或 `postMessage` 明文传递令牌。取消或过期后不创建绑定与会话。

Bearer 会话复用服务端实时权限、学校范围、30 分钟上游复核、强制下线、全部设备退出和 `consent_required` 法律条款门禁。解绑微信记录操作审计并要求幂等键。

移动端原生 App（延期）继续按公有客户端与系统浏览器授权码 + S256 PKCE 规则接入。

## 功能与离线

各端依据服务端 `/api/v1/system/capabilities` 与自身支持范围展示入口；小程序端隐藏 iOS 禁止的虚拟支付与充值入口。深链接指向未启用模块时明确反馈，服务端仍拒绝未授权请求。

首期微信小程序覆盖登录绑定、条款同意、课程与教师目录、评课读写、我的课表、收藏、站内通知与学生认证，并支持八种语言与阿拉伯语 RTL。发布评价、收藏与解绑等写入使用幂等键，网络不确定时只重试原请求。

## 验收场景

| 场景 | 初始条件与动作 | 预期结果 |
| --- | --- | --- |
| CLIENT-01 | 在微信小程序完成 Bearer 会话登录与资料读取 | 对应原 subject，不携带浏览器 Cookie，未内置服务端 secret |
| CLIENT-02 | 绑定取消、回调缺失或 `exchange_code` 过期/重放 | 不创建会话，不错绑用户，可重新发起登录 |
| CLIENT-03 | 微信身份尚未关联 SSO，发起登录或访问受限业务 | 进入 `<web-view>` 明确绑定流程，不凭邮箱/手机号/openid 猜测账号 |
| CLIENT-04 | 评课发布请求超时后重试 | 复用原幂等键与原始表单快照，不产生重复内容 |
| CLIENT-05 | 服务端关闭某业务 capability | 客户端隐藏对应入口，服务端同时拒绝直接访问 |
| CLIENT-06 | iOS/HarmonyOS 模拟器检查通过 | 仅记录对应测试通过，签名、真机和商店验收仍独立记录 |
