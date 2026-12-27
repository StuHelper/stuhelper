# StuHelper 微信小程序

安装 rustup，仓库会按 `rust-toolchain.toml` 选择工具链。在仓库根目录执行 `pnpm install --frozen-lockfile`、`make generate` 和 `pnpm --filter @stuhelper/miniprogram build`。微信开发者工具导入 `apps/miniprogram`，项目配置指向 `dist/`。构建器解析原生页面中的 TDesign 标签并打包依赖。开发时可运行 `pnpm --filter @stuhelper/miniprogram dev`。

项目使用测试占位 AppID，默认 API 为本机回环地址。通过构建环境变量 `VITE_API_ORIGIN` 指定测试服务的源站，例如 `https://api.example.org`。真机需在微信后台配置相应的请求、下载域名，并使用单独的测试应用配置。微信 AppSecret 只在服务端配置。后端启用 `auth.wechat_mp` 后显示微信登录。绑定已有账号前，在该账号的设备页签发一次性绑定码。开发口令登录只在启用 `auth.local` 的隔离服务可用。

## 页面和数据边界

- 四个入口使用 TDesign 自定义 TabBar。页面标题、菜单和登录要求由 `runtime/routes.ts` 定义。学校进入 API 路径和缓存作用域。
- `runtime/page.ts` 在页面可见期间创建控制器。离开审核页即删除表单、反查结果和临时附件，后到的下载也会删除。仅上传编辑页面在系统选择器打开期间保留编辑状态。
- OpenAPI 请求统一由 `HttpClient` 和微信传输适配器发送。JSCore 用独立的 Fetch 类型、URL、UTF-8 和 Abort 补齐包。Access Token 仅驻内存，轮换的 Refresh Token 通过微信本地存储恢复。持久化偏好仅有语言、主题和学校。
- 审核列表只取待处理工单，按服务端的动作元数据区分通过、驳回与破坏性操作。模块直管和工单裁决分别授权。社区直管接口只接收操作、版本和理由，违规分类按生成契约用于支持该字段的接口。
- 语言分包直接导出共享用户词典。构建时静态的跨分包动态导入转换为 `require.async`。语言加载失败保留上一次成功加载的字典和方向。
- 资料上传先用共享内核分片计算 SHA-256 并请求服务端查重，后续按 4 MiB 顺序传输。取消只清理同一会话和学校下尚未完成的上传。反馈工单附件属于账号，不继承当前学校。
- 资料受限预览检查 `no-store`、`memory_only` 及格式。图片在解码前检查像素上限，PDF 使用原预览接口按页请求 PNG，文本和 Markdown 使用分段窗口。关闭、离页、退到后台或撤权时清空画布和预览状态。审核附件禁止转发、导出或持久缓存。
- 用户明确选择下载或导出后，文件桥核对成功状态、`no-store` 和 `explicit_export` 才允许写临时文件。微信分块回调若先于完整响应头到达，只允许受限缓冲。传输中断时删除残留文件。没有及时响应头且超出缓冲上限时终止传输。
- 公开核心登记 43 页。首页与学习页共用展示函数，禁止从主包同步导入业务分包。百科阅读、预览和版本比较共用按需加载的内核，资料上传在首次计算摘要时才加载同一内核。

## 验收

`CI=true make check` 包含独立类型检查、单测、真实 PG18 契约测试和构建体积门禁。契约测试通过 `go run ./e2e/miniprogram` 创建隔离数据库、迁移、授予运行角色权限并启动真实 Go HTTP 服务。只模拟微信平台交换码和设备 API。可单独执行 `pnpm exec vitest run apps/miniprogram`。

构建后按未压缩文件字节统计主包和所有分包：项目当前强制执行主包小于 1.2 MiB、主包增长预留不少于 100 KiB 以及总包小于 20 MiB（对应微信平台单包 2 MiB 与总包 20 MiB 上限）。脚本在没有浏览器全局变量的 JS 环境中加载构建产物，检查组件路径、七个异步语言包的内容和请求体转换。Wiki 首次读取时异步加载普通分包 `subpackages/core-wasm`。构建脚本校验真实 Brotli 制品、两种实例返回格式、加载重试、撤销和分配回收。

真机验收覆盖 iOS 和 Android 的登录与绑定、资料选择和预览、审核退页删除、撤权与远程下线、RTL 胶囊避让和系统暗色外观。自动化测试无法覆盖微信客户端的原生窗口行为。

## 移动端分域规范入口

- `glass-easel` 迁移前置、按页 Skyline 试点顺序、WXSS/WXML 约束与 RTL 验收见 [移动端渲染规范](../../docs/mobile/rendering.md)。
- 微信小程序专用普通异步分包、`WXWebAssembly`（`.wasm.br`）打包与 Node VM 门禁见 [WebAssembly 规范](../../docs/mobile/wasm.md)。
- 完整架构决策、机器可读规格与设备验收记录格式见 [移动端规范索引](../../docs/mobile/README.md) 与 [验收规范](../../docs/mobile/acceptance.md)。
