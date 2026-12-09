---
type: spec
status: Accepted
updated: 2026-12-10
---

# 原生客户端行为

## 范围与适用情况

本规格定义企业主体微信小程序（`stuhelper-miniprogram`）及后续 Android、iOS 与 HarmonyOS 原生手机客户端的行为要求。跨端共享接口客户端由 `@stuhelper/sdk`（`stuhelper-sdk-ts`）提供，终端分工与手机直连教务设计见[原生多端设计](../design/native-clients.md)。

## 身份与会话

微信小程序使用无 Cookie 的不透明 Bearer 会话令牌（`Authorization: Bearer <token>`），与浏览器端的 `HttpOnly` Cookie 会话在存储和鉴权层完全隔离，不得混用或互相转换；客户端包内不得写入任何 `AppSecret` 或 OIDC client secret。

`wx.login()` 仅用于确认当前 `appid` 下的微信身份。尚未绑定平台 SSO 账号时，必须打开自有备案业务域名下的 `<web-view>` 完成 Casdoor OIDC 登录并由用户本人点击确认，不得凭邮箱、手机号或 `openid` 自动猜测关联账号。

用户确认绑定后，服务端仅通过回跳下发短时一次性的 `exchange_code`，小程序原生页配合发起绑定时的 `bind_token` 换取 Bearer 会话，禁止通过 URL 参数、二维码或 `postMessage` 明文传递会话令牌；中途取消或超时过期不建立绑定。

Bearer 会话与浏览器端一样接受服务端实时权限检查、学校范围过滤、定期上游会话复核、管理员强制下线、退出全部设备以及 `consent_required` 法律协议门禁；解绑微信需传入 `Idempotency-Key` 并写入操作审计。

后续手机原生 App 按公有客户端与系统浏览器授权码 + S256 PKCE 接入登录；启用手机直连教务同步（Client-Side Attested Sync）时，教务账号密码只保存在本机硬件安全存储区，提交课表同步数据时必须附带服务端签发的一次性挑战 `nonce` 和系统设备完整性证明。

## 功能开关与多语言检查

各客户端根据 `/api/v1/system/capabilities` 返回的能力列表展示对应功能入口；后端关闭某模块时前端隐藏入口或提示暂未开放，生产构建不得回退展示本地模拟数据。小程序端关闭 iOS 平台禁止的虚拟支付与充值入口。

首期微信小程序包含登录绑定、协议确认、课程与教师目录、评课读写、我的课表、收藏、站内通知与学生认证，支持八种语言与阿拉伯语 RTL 布局；`.wxml` 与 `.ts` 源码中禁止直接写未走翻译词典的中文文案。

发布评价、添加收藏、解绑账号等写操作均携带 `Idempotency-Key`，网络超时结果不明时只允许沿用原请求重试。所有受保护读接口由 `@stuhelper/sdk` 统一处理 `403 challenge_required` 天御验证码弹窗与自动重发，以及 `429 rate_limited` 精确倒计时恢复，并在退出登录或切换账号时清空本地查询缓存。

## 验收场景

| 场景 | 初始条件与动作 | 预期结果 |
| --- | --- | --- |
| CLIENT-01 | 在微信小程序完成 Bearer 会话登录与资料读取 | 对应原 subject，不携带浏览器 Cookie，未内置服务端 secret |
| CLIENT-02 | 绑定取消、回调缺失或 `exchange_code` 过期/重放 | 不创建会话，不错绑用户，可重新发起登录 |
| CLIENT-03 | 微信身份尚未关联 SSO，发起登录或访问受限业务 | 进入 `<web-view>` 明确绑定流程，不凭邮箱/手机号/openid 猜测账号 |
| CLIENT-04 | 评课发布请求超时后重试 | 复用原幂等键与原始表单快照，不产生重复内容 |
| CLIENT-05 | 服务端关闭某业务 capability | 客户端隐藏对应入口且不展示本地假数据，服务端同时拒绝直接访问 |
| CLIENT-06 | iOS/HarmonyOS 模拟器检查通过 | 仅记录对应测试通过，签名、真机和商店验收仍独立记录 |
| CLIENT-07 | 微信小程序 `.wxml` 或 `.ts` 出现未国际化的裸文本 | 静态国际化检查失败并精确定位文件与行号 |
| CLIENT-08 | 客户端并发请求触发 `403 challenge_required` 或 `429 rate_limited` | SDK 暂停并发请求完成单次天御验证后自动重发原请求，或按退避秒数倒计时恢复 |
| CACHE-SCOPE-01 | 账号 A 缓存本校课程与本人数据后切换学校或切换至账号 B | 旧 `(principalId, schoolId)` 查询缓存被同步清空并取消在途请求，切换后首帧无旧账号残留数据 |
| CACHE-ETAG-01 | 常规受保护读接口先后返回 `200 + ETag`、命中 `304 Not Modified` 以及权限失效后返回 `403` | 鉴权前置；未变更时复用缓存并返回 `304`，悬停预览跳详情仍重新校验完整摘要，权限失效立即返回 `403` 不回退旧缓存 |
| BATCH-LOOKUP-01 | 同帧并发请求 20 张课程或教师摘要卡片 | SDK 在 10ms 窗口内将并发请求合并为 1 次批量查询接口调用，单批上限 100 |
| GUARD-REPLAY-01 | 并发发起 4 个受保护请求同时触发 `403 challenge_required` | 仅唤起 1 次天御验证，换取通行证后以原始参数与原 `Idempotency-Key` 自动重放；取消时释放全部等待且不误踢登出 |
| URL-STATE-01 | 在学生端或管理端列表页组合筛选、输入搜索词、选中审核条目、刷新页面或后退前进 | 规范化状态双向同步至 URL `?query`（兼容旧参数名且不依赖 `history.state`），高频输入防抖替换历史并保留无关参数与 `#hash` |
