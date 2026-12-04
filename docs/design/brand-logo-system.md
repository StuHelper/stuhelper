---
type: design
status: Accepted
updated: 2026-12-03
---

# 品牌与 Logo 设计规范

## 源文件与导出关系

根仓 [assets/](https://github.com/StuHelper/stuhelper/tree/develop/assets) 统一维护 StuHelper 主品牌与子品牌的矢量源文件和生成脚本。纸飞机唯一编辑源为 [assets/logo/hxb.svg](https://github.com/StuHelper/stuhelper/blob/develop/assets/logo/hxb.svg)，英文字标为 [assets/logo/wordmark.svg](https://github.com/StuHelper/stuhelper/blob/develop/assets/logo/wordmark.svg)。

所有 PNG、ICO 以及前端 `public/` 下的品牌图片都是导出结果。改图形时只编辑 SVG 源文件，再运行 [assets/generate_icons.py](https://github.com/StuHelper/stuhelper/blob/develop/assets/generate_icons.py) 重新生成并用 `--check` 核对字节摘要。

## 家族视觉与子品牌区分

全系产品共用向右上飞行的蓝色折面纸飞机、单色平面环线和交叉透明留白。各子品牌通过右侧机翼颜色和右下角的平面业务图形区分用途。

| 品牌 | 右下角图形 | 子品牌主色 | 识别要点 |
| --- | --- | --- | --- |
| StuHelper 主站 | 无附加图形 | 蓝紫渐变 | 纸飞机折面、环线与透明切口 |
| StuHelper AI | 黑色 OpenAI 图标与橙色 Claude 图标错位叠放 | 紫色 `#7954DE` | 两个图标保留各自原色并能单独看清 |
| StuHelper Payment | 横向银行卡 | 青绿色 `#079B8A` | 圆角卡框、分区芯片、卡带与支付波纹 |
| StuHelper Store | 超市购物车 | 橙色 `#EA902C` | 把手、倾斜篮筐与双轮分开清晰可见 |

纸飞机保留渐变折面，环线和业务图形使用利落的平面轮廓。背景与交叉切口采用真正的透明蒙版，不加白色垫底、投影、立体厚度或发光特效。

## 尺寸与比例要求

检查图标清晰度时，要区分 SVG 画布大小（如 `512 × 512`）、图形实际占画布的比例，以及网页上的真实显示尺寸（如 24、32、48 px）。先看 24 到 48 px 顶栏与浏览器标签图标能不能认出来，再看大图细节。

不同业务图形的宽窄和视觉重量不一样，需要按独立分组分别调整缩放和位置。小图标优先保住外框、车轮、芯片等主要轮廓，删掉缩小时糊成一团的密集细线，同时检查画布边距和蒙版范围，防止右边或底边被裁掉。

子品牌留存设计稿、变换参数和生成脚本放在 [assets/brand-studies/2026-09-25/](https://github.com/StuHelper/stuhelper/tree/develop/assets/brand-studies/2026-09-25)。需要重新生成时，把该目录拷到仓库外 `../.stuhelper_local/` 下的子目录运行，保留原存档和校验清单不变。

## SVG 结构与前端接入

SVG 内部按 `paper-plane`、`orbit`、`plane-cutouts`、`detail-clearance` 和 `flat-service-symbol` 分组命名。生成子品牌时给渐变和蒙版 ID 加上 `ai-`、`payment-`、`store-` 前缀并同步改写 `url(#...)` 引用，避免同一页面内联多份 SVG 时 ID 冲突。

静态 Logo 只用路径、基本几何图形、渐变和蒙版，不引入脚本、外部位图或网络字体。独立 SVG 自带明确颜色以及 `title` 和 `desc`；页面上旁边紧挨着文字品牌名时图标可用空 `alt`，单独的图标按钮和折叠菜单仍须提供无障碍名称。

换图标时要依次核对 SVG 源文件、导出文件校验和、前端代码引用路径以及线上缓存返回结果。主站生成脚本只同步主站和管理端的纸飞机文件，子品牌仓库各自维护自己的业务图标。
