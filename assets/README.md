# 品牌源文件与图标生成

本目录存放 StuHelper 主品牌与子品牌的 SVG 矢量源文件、站点导出图标和生成脚本。视觉与比例要求见[品牌与 Logo 设计规范](../docs/design/brand-logo-system.md)。

## 目录结构

| 路径 | 说明 |
| --- | --- |
| `logo/hxb.svg` | 主站纸飞机唯一可编辑 SVG 源文件（`512 × 512` 透明画布，机翼、折面、尾翼、环线和负形留白分层命名） |
| `logo/wordmark.svg` | StuHelper 标准英文字标 SVG 源文件，同步给 Web 前端使用 |
| `logo/hxb.png` | 由 `logo/hxb.svg` 导出的 `1782 × 1782` 透明 PNG，仅供需要位图的场景使用，不要手工修图 |
| `site-icons/` | 主站全套导出图标（`stuhelper.svg`、`favicon.ico`、多尺寸 PNG 与 `site.webmanifest`） |
| `brand-studies/2026-09-25/` | AI、Payment、Store 三款子品牌的 SVG 存档、文件摘要 `snapshot-manifest.json` 和生成脚本 `build.py` |
| `generate_icons.py` | 主站图标生成与一致性检查脚本，Python 依赖固定在 `requirements.txt` |

## 生成与检查

修改 `logo/hxb.svg` 或 `logo/wordmark.svg` 后，在仓库外的本地持久化目录建虚拟环境，重新生成或检查导出文件：

```bash
mkdir -p -m 0700 ../.stuhelper_local
python3 -m venv ../.stuhelper_local/assets-venv
../.stuhelper_local/assets-venv/bin/pip install -r assets/requirements.txt
../.stuhelper_local/assets-venv/bin/python assets/generate_icons.py
../.stuhelper_local/assets-venv/bin/python assets/generate_icons.py --check
```

PNG 由 `resvg-py` 从 SVG 直接渲染，ICO 由 Pillow 打包。需要同步或核对本地 `workspace/web` 与 `workspace/admin` 中的品牌文件时，传入 `--workspace-dir`：

```bash
../.stuhelper_local/assets-venv/bin/python assets/generate_icons.py --workspace-dir workspace
../.stuhelper_local/assets-venv/bin/python assets/generate_icons.py --check --workspace-dir workspace
```

`generate_icons.py` 只管理主站和管理端的纸飞机及字标文件。AI、Payment、Store 等带有独立业务图形的子品牌在各自仓库独立维护，防止被主站脚本覆盖。
