# StuHelper 微信小程序

## 连接本地服务

沿用仓内已生成的契约时，准备 Node 24、pnpm 12.30.1 和 rustup。Rust 版本与编译目标由根目录的 `rust-toolchain.toml` 锁定。先按[本地体验](../../README.md#本地体验)启动 Compose，再在仓库根目录的另一个终端执行。

```sh
pnpm install --frozen-lockfile
VITE_API_ORIGIN=http://127.0.0.1:8080 pnpm --filter @stuhelper/miniprogram build
```

在微信开发者工具导入 `apps/miniprogram`，项目根配置指向 `dist/`。开发时把命令末尾的 `build` 换成 `dev`。两条命令都会准备 WASM。未设置 `VITE_API_ORIGIN` 时使用 `http://127.0.0.1:4310`，本地 Compose 后端使用 8080。修改契约后再按[全仓步骤](../../README.md#开发与测试)运行 `make generate`。

仓内使用 `touristappid`。真机改用独立测试应用和已登记的 HTTPS 测试源，核对请求与下载域名。AppSecret 只在服务端配置。后端启用 `auth.wechat_mp` 后显示微信登录。要绑定已有账号，先在该账号设备页签发一次性绑定码。口令登录只用于启用 `auth.local` 的隔离服务。

## 页面和数据边界

- `app.json` 注册四个导航根页。`custom-tab-bar` 使用项目图标绘制可见标签，有创建动作时插入中央发布按钮。[core-routes.ts](src/runtime/core-routes.ts) 定义内建标题、菜单和登录要求，[routes.ts](src/runtime/routes.ts) 统一查询内建与扩展路由并处理跳转。学校进入请求和缓存作用域。
- 系统选取或查看文件时，`onHide` 保留当前操作。根标签切换时保留表单、标志和滚动位置，释放预览与图片。`onUnload` 重置页面。分别测试审核退页清理、头像和发帖时取消选择、切号后文件迟到返回。
- OpenAPI 请求统一由 `HttpClient` 和微信传输适配器发送。JSCore 用独立的 Fetch 类型、URL、UTF-8 和 Abort 补齐包。Access Token 仅驻内存，轮换的 Refresh Token 通过微信本地存储恢复。持久化偏好仅有语言、主题和学校。
- 审核列表只取待处理工单，按服务端的动作元数据区分通过、驳回与破坏性操作。模块直管和工单裁决分别授权。社区直管接口只接收操作、版本和理由，违规分类按生成契约用于支持该字段的接口。
- 语言分包直接导出共享用户词典。构建时静态的跨分包动态导入转换为 `require.async`。语言加载失败保留上一次成功加载的字典和方向。
- 不超过 16 MiB 的资料在支持 `WXWebAssembly` 时尝试分片计算 SHA-256。有摘要才请求免传，超限、缺能力或预检失败时正常上传，用户取消则退出。文件按 4 MiB 顺序传输，只取消同一会话和学校的未完成上传。反馈附件归账号所有。
- 普通用户下载资料后查看。审核员可在线预览审核附件，客户端检查 `no-store`、`memory_only` 及格式。图片在解码前检查像素上限，PDF 按页请求 PNG，文本和 Markdown 分段显示。关闭、离页、退到后台或撤权时清空画布和预览状态。审核附件禁止转发、导出或持久缓存。
- 用户明确选择下载或导出后，文件桥核对成功状态、`no-store` 和 `explicit_export` 才允许写临时文件。微信分块回调若先于完整响应头到达，只允许受限缓冲。传输中断时删除残留文件。没有及时响应头且超出缓冲上限时终止传输。
- 公开核心登记 43 页。首页与学习页共用展示函数，禁止从主包同步导入业务分包。百科阅读、预览和版本比较共用按需加载的内核，资料上传在首次计算摘要时才加载同一内核。

## 验收

准备 Go 和隔离 PG18 后，在根目录运行 `pnpm --filter @stuhelper/miniprogram test`。包脚本先构建测试依赖的 WASM，再运行 Vitest。契约测试通过 `go run ./e2e/miniprogram` 建库、迁移、授权并启动真实服务，微信交换码和设备 API 用替身。联合检查原生端时运行 `make test-mobile`。

构建脚本按落盘字节核对主包小于 1.2 MiB、至少预留 100 KiB、总包小于 20 MiB。Node VM 检查组件路径、七个语言分包、请求体转换与实际 Brotli 制品，覆盖实例返回格式、重试、卸载和分配释放。

用 iOS、Android 和鸿蒙微信分别检查登录、绑定、选文件、资料下载、审核附件预览、审核退页、撤权、远程下线、RTL 胶囊避让和暗色外观。记录客户端、基础库和实际渲染器。鸿蒙微信常规验收用基础库 3.7.0+，Skyline 另要求客户端 1.0.10+、基础库 3.11.3+。预览包、上传包和原生窗口行为要在对应平台复核。

## 移动端分域规范入口

- `glass-easel` 迁移前置、按页 Skyline 试点顺序、WXSS/WXML 约束与 RTL 验收见 [移动端渲染规范](../../docs/mobile/rendering.md)。
- 微信小程序专用普通异步分包、`WXWebAssembly`（`.wasm.br`）打包与 Node VM 门禁见 [WebAssembly 规范](../../docs/mobile/wasm.md)。
- 完整架构决策、机器可读规格与设备验收记录格式见 [移动端规范索引](../../docs/mobile/README.md) 与 [验收规范](../../docs/mobile/acceptance.md)。
