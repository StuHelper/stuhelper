#!/usr/bin/env python3
"""从 assets/logo/hxb.svg 生成并核验 StuHelper 品牌导出资源。"""

from __future__ import annotations

import argparse
from io import BytesIO
import json
from pathlib import Path

try:
    from PIL import Image
    import resvg_py
except ImportError as exc:  # pragma: no cover
    raise SystemExit(
        "[ERROR] 请先在虚拟环境中安装 assets/requirements.txt 的依赖。"
    ) from exc


ROOT = Path(__file__).resolve().parent
REPO = ROOT.parent
SOURCE = ROOT / "logo" / "hxb.svg"
WORDMARK = ROOT / "logo" / "wordmark.svg"
OUTPUT = ROOT / "site-icons"
PNG_SIZES = {
    "favicon-16x16.png": 16,
    "favicon-32x32.png": 32,
    "favicon-48x48.png": 48,
    "mstile-150x150.png": 150,
    "apple-touch-icon.png": 180,
    "android-chrome-192x192.png": 192,
    "android-chrome-512x512.png": 512,
}


def manifest_bytes(prefix: str) -> bytes:
    manifest = {
        "name": "StuHelper",
        "short_name": "StuHelper",
        "icons": [
            {"src": f"{prefix}stuhelper.svg", "sizes": "any", "type": "image/svg+xml"},
            {"src": f"{prefix}android-chrome-192x192.png", "sizes": "192x192", "type": "image/png"},
            {"src": f"{prefix}android-chrome-512x512.png", "sizes": "512x512", "type": "image/png"},
        ],
        "theme_color": "#ffffff",
        "background_color": "#ffffff",
        "display": "standalone",
    }
    return (json.dumps(manifest, ensure_ascii=False, indent=2) + "\n").encode()


def generated_files(workspace_dir: Path | None) -> dict[Path, bytes]:
    svg = SOURCE.read_bytes()
    svg_text = svg.decode("utf-8")
    icons = {
        name: resvg_py.svg_to_bytes(
            svg_string=svg_text, width=size, height=size, skip_system_fonts=True
        )
        for name, size in PNG_SIZES.items()
    }

    ico = BytesIO()
    with Image.open(BytesIO(icons["favicon-48x48.png"])) as base:
        base.save(ico, format="ICO", sizes=[(16, 16), (32, 32), (48, 48)])
    icons["favicon.ico"] = ico.getvalue()
    icons["stuhelper.svg"] = svg

    files = {OUTPUT / name: data for name, data in icons.items()}
    files[OUTPUT / "site.webmanifest"] = manifest_bytes("/assets/site-icons/")
    files[ROOT / "logo" / "hxb.png"] = resvg_py.svg_to_bytes(
        svg_string=svg_text, width=1782, height=1782, skip_system_fonts=True
    )

    if workspace_dir is not None:
        web_public = workspace_dir / "web" / "public"
        if not web_public.is_dir():
            raise ValueError(f"Web public 目录不存在：{web_public}")
        files[web_public / "brand.png"] = icons["apple-touch-icon.png"]
        if WORDMARK.is_file():
            files[web_public / "wordmark.svg"] = WORDMARK.read_bytes()

        admin_public = workspace_dir / "admin" / "apps" / "web-antd" / "public"
        if not admin_public.is_dir():
            raise ValueError(f"Admin public 目录不存在：{admin_public}")
        files[admin_public / "brand.png"] = icons["apple-touch-icon.png"]

    return files


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="只检查资源是否与 SVG 源文件一致，不写文件")
    parser.add_argument(
        "--workspace-dir",
        type=Path,
        help="同时同步或检查指定 workspace 目录下的 web 与 admin 公共品牌副本",
    )
    args = parser.parse_args()
    if not SOURCE.is_file():
        raise SystemExit(f"[ERROR] 未找到矢量源文件：{SOURCE}")

    try:
        ws = args.workspace_dir.resolve() if args.workspace_dir else None
        files = generated_files(ws)
    except ValueError as exc:
        raise SystemExit(f"[ERROR] {exc}") from exc

    outdated = [path for path, data in files.items() if not path.is_file() or path.read_bytes() != data]
    if args.check:
        for path in outdated:
            print(f"[OUTDATED] {path}")
        if outdated:
            raise SystemExit(1)
        print(f"[OK] {len(files)} 个资源均与 {SOURCE.name} 一致")
        return

    for path in outdated:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(files[path])
    print(f"[OK] 已更新 {len(outdated)} 个资源，共检查 {len(files)} 个资源")


if __name__ == "__main__":
    main()
