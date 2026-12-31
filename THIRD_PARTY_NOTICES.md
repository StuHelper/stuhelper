# 第三方组件

下表列出 StuHelper 直接使用的组件及其许可证。具体版本与传递依赖见 `go.mod`、`go.sum`、`Cargo.lock`、`apps/native/pubspec.lock`、各工作区的 `package.json` 和 `pnpm-lock.yaml`。命令行工具的版本和校验值见 `scripts/install-tools.sh`。

| 用途 | 组件 | 许可证 |
| --- | --- | --- |
| 按页渲染资料 PDF | [`go-pdfium` v1.22.0](https://github.com/klippa-app/go-pdfium/blob/v1.22.0/LICENSE) | MIT |
| PDF 渲染引擎 | [`pdfium.wasm` 内嵌的 PDFium `chromium/8111`](https://github.com/klippa-app/go-pdfium/blob/v1.22.0/NATIVE_VS_WEBASSEMBLY.md) | [Apache-2.0、BSD-3-Clause](https://pdfium.googlesource.com/pdfium/+/refs/heads/chromium/8111/LICENSE) |
| PDF 渲染沙箱 | `wazero` v1.12.0、`go-commons-pool/v2` v2.1.2 | Apache-2.0 |
| Go 与标准扩展 | Go、`golang.org/x/crypto`、`golang.org/x/oauth2`、`golang.org/x/image` | BSD-3-Clause |
| Wiki 变更行数统计 | `github.com/aymanbagabas/go-udiff` v0.4.2 | MIT、BSD-3-Clause |
| 共享内核 SHA-256 与 WASM 分配器 | RustCrypto `sha2`、`zeroize`、`dlmalloc` | MIT OR Apache-2.0 |
| 跨端测试向量读取 | `serde_json` | MIT OR Apache-2.0 |
| 小程序内存图片尺寸预检 | `image-size` 2.4.0 | MIT |
| 小程序 WXML 与 WXSS 静态检查 | `htmlparser2`、`postcss`、`postcss-selector-parser` | MIT |
| 构建期 WebAssembly MVP 校验 | `wasmparser` | Apache-2.0 WITH LLVM-exception OR Apache-2.0 OR MIT |
| 文本差异与行内标记 | `diff` (jsdiff) 10.0.1 | BSD-3-Clause |
| 原生百科逐行和字素差异 | `diffutil_dart` 5.0.0 | Apache-2.0 |
| Wiki Markdown 编辑器 | CodeMirror 6（`@codemirror/view`、`state`、`lang-markdown`、`language`、`autocomplete`、`commands`） | MIT |
| Markdown 解析 | `github.com/yuin/goldmark` | MIT |
| HTTP、数据库、依赖注入 | `huma/v2`、`chi/v5`、`pgx/v5`、`goose/v3`、`go.uber.org/fx` | MIT |
| 身份认证 | `go-oidc/v3`、`go-jose/v4` | Apache-2.0 |
| 对象存储 | `aws-sdk-go-v2`、`aws-sdk-go-v2/credentials`、`aws-sdk-go-v2/service/s3` | Apache-2.0 |
| 对象存储与类型识别 | `cos-go-sdk-v5`、`mimetype` | MIT |
| 任务队列与缓存 | `river`、`river/riverdriver/riverpgxv5`、`river/rivertype`、`golang-lru/v2` | MPL-2.0 |
| 数据库 | PostgreSQL | PostgreSQL License |
| 界面与路由 | `vue`、`vue-router`、`vue-i18n`、`reka-ui`、`ant-design-vue`、`vue-sonner` | MIT |
| 图标 | `lucide-vue-next` | ISC，源自 Feather 的部分适用 MIT |
| 预览 | `pdfjs-dist` | Apache-2.0 |
| 客户端与查询 | `openapi-fetch`、`openapi-typescript`、`@tanstack/query-core`、`@tanstack/vue-query` | MIT |
| 构建与样式 | Node.js、pnpm、`vite`、`@vitejs/plugin-vue`、`tailwindcss`、`@tailwindcss/vite` | MIT |
| 类型与测试 | `typescript`、`@playwright/test` | Apache-2.0 |
| 前端检查 | `vue-tsc`、`@types/node`、`eslint`、`eslint-plugin-vue`、`vue-eslint-parser`、`typescript-eslint`、`vitest`、`jsdom` | MIT |
| C ABI 头文件生成（独立构建期 CLI） | `cbindgen` 0.29.4 | MPL-2.0 |
| Dart FFI 绑定与原生通道生成（构建期） | `ffigen` 20.1.1、`pigeon` 29.2.0 | BSD-3-Clause |
| 生成与工作流检查 | `sqlc`、`actionlint` | MIT |
| Go 静态检查 | `golangci-lint` | GPL-3.0 |

### PDFium WebAssembly 组件

`go-pdfium` 嵌入的 `pdfium.wasm` 使用以下第三方组件，依赖版本见 [PDFium chromium/8111 的 DEPS](https://pdfium.googlesource.com/pdfium/+/refs/heads/chromium/8111/DEPS)。

| 组件 | 许可证 |
| --- | --- |
| [FreeType](https://pdfium.googlesource.com/pdfium/+/refs/heads/chromium/8111/third_party/freetype/FTL.TXT) | FreeType License (FTL) |
| [libjpeg-turbo](https://chromium.googlesource.com/chromium/deps/libjpeg_turbo/+/640f254ad0fa03f6b1f29f89b7dd9366f2f6e533/LICENSE.md) | IJG、BSD-3-Clause，SIMD 源码另标 Zlib |
| [OpenJPEG](https://pdfium.googlesource.com/pdfium/+/refs/heads/chromium/8111/third_party/libopenjpeg/LICENSE) | BSD-2-Clause |
| [Little CMS (lcms2)](https://pdfium.googlesource.com/pdfium/+/refs/heads/chromium/8111/third_party/lcms/LICENSE) | MIT |
| [zlib](https://www.zlib.net/zlib_license.html) | Zlib |
| [Anti-Grain Geometry (agg 2.3)](https://pdfium.googlesource.com/pdfium/+/refs/heads/chromium/8111/third_party/agg23/README.pdfium) | MIT（PDFium 标注），Copyright © 2002–2005 Maxim Shemanarev |

This software is based in part on the work of the Independent JPEG Group.
Portions of this software are copyright © The FreeType Project (www.freetype.org). All rights reserved.

再分发时请保留相应的版权声明与许可文本。各组件附带的第三方代码及资源以对应版本随附的许可证和声明为准。
