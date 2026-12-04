"""Generate the StuHelper subbrand identity study from the supplied vector master."""
from pathlib import Path
import copy
import io
import hashlib
import json
import re
import xml.etree.ElementTree as ET

import resvg_py
from PIL import Image, ImageDraw, ImageFont
from fontTools.ttLib import TTFont
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen

ROOT = Path(__file__).resolve().parent
SOURCE = ROOT / 'reference' / 'stuhelper-main.svg'
NS = 'http://www.w3.org/2000/svg'
ET.register_namespace('', NS)
Q = lambda name: f'{{{NS}}}{name}'

BRANDS = {
    'ai': {
        'name': 'StuHelper AI', 'accent': '#7954DE', 'light': '#B29BFF',
        'deep': '#49329B', 'tint': '#F3F0FC',
        'wing': ['#89B7FB', '#9DADFC', '#AB92F4', '#9670E9', '#7954DE'],
        'tail': ['#372078', '#4A2A9A', '#6543BF'],
        'symbol_transform': 'translate(220 244) scale(2.2)', 'clearance': [223, 266, 218, 178],
        'caption': '多模型协作', 'description': 'ChatGPT + Claude',
    },
    'payment': {
        'name': 'StuHelper Payment', 'accent': '#079B8A', 'light': '#5DD4BD',
        'deep': '#006E68', 'tint': '#EAF7F3',
        'wing': ['#77C7EC', '#59CACE', '#36BDB5', '#17A99A', '#078C7F'],
        'tail': ['#08495F', '#086E73', '#078D80'],
        'symbol_transform': 'translate(244 275) scale(1.88)', 'clearance': [240, 308, 202, 124],
        'caption': '价值流转', 'description': '银行卡',
    },
    'store': {
        'name': 'StuHelper Store', 'accent': '#EA902C', 'light': '#F7C46D',
        'deep': '#B95C16', 'tint': '#FFF4E5',
        'wing': ['#F5D694', '#F8CA76', '#F5B855', '#F1A13A', '#E88723'],
        'tail': ['#8C4A22', '#B25C1D', '#DA791F'],
        'symbol_transform': 'translate(252 260) scale(1.88)', 'clearance': [247, 266, 194, 178],
        'caption': '数字交付', 'description': '超市购物车',
    },
}

def vendor_path(path):
    root = ET.parse(ROOT / 'reference' / path).getroot()
    return [node.get('d') for node in root.iter() if node.tag.rsplit('}', 1)[-1] == 'path' and node.get('d')]


def service_detail(key, simple=False):
    """Small product insignias: precise two-dimensional technical linework."""
    if key == 'ai':
        chatgpt = vendor_path('openai.svg')
        claude = vendor_path('claude-color.svg')
        chatgpt_path = chatgpt[-1]
        claude_path = claude[0]
        # Two provider marks overlap directly as a compact, flat reference
        # composition. Keep ChatGPT's official black and Claude's official
        # warm orange; do not merge either path into a new vendor mark.
        body = f'<g transform="translate(7 13) scale(2.92)"><path fill="#111111" stroke="none" d="{chatgpt_path}"/></g>'
        body += f'<g transform="translate(47 39) scale(2.1)"><path fill="#D97757" stroke="none" d="{claude_path}"/></g>'
    elif key == 'payment':
        body = '<rect x="3" y="21" width="94" height="60" rx="8"/>'
        body += '<path d="M3 34 H97" stroke-width="9"/>'
        body += '<rect x="13" y="42" width="25" height="18" rx="3.5"/>'
        body += '<path d="M21 42 V60 M30 42 V60 M13 51 H21 M30 51 H38" stroke-width="1.35"/>'
        body += '<g stroke-width="1.55"><path d="M47 47 H52 M56 47 H61 M65 47 H70 M74 47 H79"/><path d="M47 53 H52 M56 53 H61 M65 53 H70 M74 53 H79"/></g>'
        body += '<path d="M47 62 H56 M60 62 H66 M70 62 H78" stroke-width="1.45"/>'
        body += '<path d="M47 70 H50 M53 70 H59 M63 70 H72" stroke-width="1.4"/>'
        body += '<g stroke-width="1.9"><path d="M82 44 Q87 49 82 54 M88 41 Q96 49 88 57 M94 38 Q105 49 94 60"/></g>'
        if not simple:
            body += '<path d="M82 68 H85 M88 68 H91" stroke-width="1.35"/>'
            body += '<path d="M13 73 H38" stroke-width="1.2"/>'
    else:
        body = '<path d="M3 17 H15 L27 65 H83 M18 28 H96 L87 59 L27 65" stroke-width="3.5"/>'
        body += '<path d="M27 65 L24 72 Q23 77 31 77 H84" stroke-width="3.2"/>'
        body += '<circle cx="34" cy="88" r="6" stroke-width="3"/><circle cx="79" cy="88" r="6" stroke-width="3"/>'
        body += '<path d="M22 40 H92 M25 52 H88 M37 28 L42 63 M56 28 L58 62 M77 28 L75 60" stroke-width="1.8"/>'
        if not simple:
            body += '<path d="M33 27 V14 H51 V27 M33 19 H51" stroke-width="2.4"/>'
            body += '<path d="M64 27 V20 L69 15 V8 H78 V15 L83 20 V27 M69 12 H78" stroke-width="2.3"/>'
            body += '<path d="M3 17 H11" stroke-width="5"/>'
    return f'<g fill="none" stroke="currentColor" stroke-width="2.8" stroke-linecap="round" stroke-linejoin="round">{body}</g>'


def svg_document(key, mono=None, dark=False, micro=False):
    brand = BRANDS[key]
    source = ET.parse(SOURCE).getroot()
    defs = copy.deepcopy(source.find(Q('defs')))
    plane = copy.deepcopy(next(n for n in source if n.get('id') == 'paper-plane'))
    orbit = copy.deepcopy(next(n for n in source if n.get('id') == 'orbit'))
    for gradient in list(defs.findall(Q('linearGradient'))):
        if gradient.get('id') in ['orbit-gradient', 'orbit-outline']:
            defs.remove(gradient)
            continue
        values = {'wing-violet': brand['wing'], 'tail-violet': brand['tail']}.get(gradient.get('id'))
        if dark and gradient.get('id') == 'fold-blue':
            values = ['#399EEC', '#1684DF', '#0C75CB', '#1067AF']
        if values:
            for child, color in zip(gradient, values):
                child.set('stop-color', color)
    for child in plane:
        if child.get('id') in ('right-wing', 'tail'):
            child.set('stroke', brand['deep'])
            child.set('stroke-opacity', '.3')
        if child.get('id') == 'tail-fold-highlight':
            child.set('stroke', brand['light'])
    if micro or mono:
        solid = {'left-wing': '#279FEC', 'blue-fold': '#1268B4', 'right-wing': brand['accent'], 'tail': brand['deep']}
        for child in list(plane):
            if child.get('id') in ['fold-highlight', 'tail-fold-highlight']:
                plane.remove(child)
            else:
                child.set('fill', mono or solid.get(child.get('id'), brand['accent']))
                child.attrib.pop('stroke', None)
                child.attrib.pop('stroke-width', None)
    color = mono or (brand['light'] if dark else brand['accent'])
    for child in orbit:
        child.set('fill', color)
        child.attrib.pop('stroke', None)
        child.attrib.pop('stroke-width', None)
    clear_x, clear_y, clear_width, clear_height = brand['clearance']
    clear = ET.fromstring(f'<mask xmlns="{NS}" id="detail-clearance" maskUnits="userSpaceOnUse" x="80" y="100" width="360" height="340" style="mask-type:luminance"><rect x="80" y="100" width="360" height="340" fill="#fff"/><rect x="{clear_x}" y="{clear_y}" width="{clear_width}" height="{clear_height}" rx="9" fill="#000"/></mask>')
    defs.append(clear)
    orbit.set('mask', 'url(#detail-clearance)')
    def_string = ET.tostring(defs, encoding='unicode').replace(f' xmlns="{NS}"', '')
    plane_string = ET.tostring(plane, encoding='unicode').replace(f' xmlns="{NS}"', '')
    orbit_string = ET.tostring(orbit, encoding='unicode').replace(f' xmlns="{NS}"', '')
    body = def_string + orbit_string + f'<g id="shared-paper-plane">{plane_string}</g>'
    body += f'<g id="flat-service-symbol" color="{color}" transform="{brand["symbol_transform"]}">{service_detail(key, micro)}</g>'
    body = re.sub(r'id="([^"]+)"', lambda m: f'id="{key}-{m[1]}"', body)
    body = re.sub(r'url\(#([^)]+)\)', lambda m: f'url(#{key}-{m[1]})', body)
    transform = 'translate(-110 -126) scale(1.4)' if micro else 'translate(-85.333333 -85.333333) scale(1.333333333)'
    document = f'<svg xmlns="{NS}" width="512" height="512" viewBox="0 0 512 512" role="img" aria-labelledby="{key}-title {key}-desc"><title id="{key}-title">{brand["name"]}</title><desc id="{key}-desc">StuHelper paper plane with an enlarged, detailed {brand["description"]} insignia. Only the paper plane has gradient folds; all other artwork is flat. Transparent background.</desc><g transform="{transform}">{body}</g></svg>'
    return re.sub(r'[ \t]+$', '', document, flags=re.M)


def render(svg, size):
    return Image.open(io.BytesIO(resvg_py.svg_to_bytes(svg_string=svg, width=size, height=size))).convert('RGBA')


def text_paths(text, size, x, y, bold=False, fill='#172E4C'):
    face = TTFont('/usr/share/fonts/truetype/noto/NotoSans-' + ('Bold' if bold else 'Regular') + '.ttf')
    glyphs = face.getGlyphSet()
    cmap = face.getBestCmap()
    scale = size / face['head'].unitsPerEm
    paths = []
    for char in text:
        glyph_name = cmap[ord(char)]
        pen = SVGPathPen(glyphs)
        glyphs[glyph_name].draw(TransformPen(pen, (scale, 0, 0, -scale, x, y)))
        if pen.getCommands():
            paths.append(f'<path fill="{fill}" d="{pen.getCommands()}"/>')
        x += face['hmtx'][glyph_name][0] * scale
    return ''.join(paths), x


def wordmark(key, dark=False):
    name = {'ai': 'AI', 'payment': 'Payment', 'store': 'Store'}[key]
    root = ET.fromstring(svg_document(key, dark=dark))
    art = ET.tostring(root.find(Q('g')), encoding='unicode').replace(f' xmlns="{NS}"', '')
    letters, end = text_paths('StuHelper', 52, 132, 84, True, '#F1F5FF' if dark else '#172E4C')
    product, end = text_paths(' ' + name, 52, end, 84, False, BRANDS[key]['light'] if dark else BRANDS[key]['deep'])
    return f'<svg xmlns="{NS}" width="{int(end+22)}" height="128" viewBox="0 0 {int(end+22)} 128" role="img" aria-label="{BRANDS[key]["name"]}"><g transform="scale(.25)">{art}</g>{letters}{product}</svg>'


def font(size, bold=False):
    path = '/usr/share/fonts/opentype/noto/NotoSansCJK-' + ('Bold' if bold else 'Regular') + '.ttc'
    return ImageFont.truetype(path, size, index=2)


def study_sheet():
    sheet = Image.new('RGB', (1500, 950), '#F7F9FC')
    draw = ImageDraw.Draw(sheet)
    draw.text((64, 35), 'StuHelper / 子品牌标志', font=font(37, True), fill='#182D4C')
    draw.text((64, 95), '纸飞机为主体 · 精密线稿徽记 · 平面环线', font=font(22), fill='#5D6C81')
    for i, (key, brand) in enumerate(BRANDS.items()):
        x = 56 + i*472
        draw.rounded_rectangle((x, 156, x+444, 888), radius=24, fill='white')
        logo=render(svg_document(key), 400)
        sheet.paste(logo, (x+22, 160), logo)
        draw.text((x+30, 545), brand['name'], font=font(28, True), fill='#182D4C')
        draw.text((x+30, 592), brand['description'], font=font(21), fill='#5D6C81')
        draw.rounded_rectangle((x+26, 650, x+418, 810), radius=16, fill='#12243D')
        for j, size in enumerate([96, 48, 32, 24]):
            sm = render(svg_document(key, dark=True, micro=size <= 32), size)
            sx = x+42+j*100
            sheet.paste(sm, (sx, 678+(96-size)//2), sm)
        draw.text((x+30, 835), '平面主色  '+brand['accent'], font=font(18), fill=brand['deep'])
    sheet.save(ROOT / 'family-preview.png')


def detail_sheet():
    sheet = Image.new('RGB', (1500, 440), '#F7F9FC')
    draw = ImageDraw.Draw(sheet)
    draw.text((64, 30), '右下角徽记 / 放大细节', font=font(27, True), fill='#182D4C')
    for i, (key, brand) in enumerate(BRANDS.items()):
        x = 56 + i*472
        badge = f'<svg xmlns="{NS}" width="120" height="120" viewBox="-10 -10 120 120"><g color="{brand["accent"]}">{service_detail(key)}</g></svg>'
        (ROOT / key / f'stuhelper-{key}-detail.svg').write_text(badge)
        artwork = render(badge, 240)
        sheet.paste(artwork, (x+100, 94), artwork)
        label = brand['description']
        width = draw.textlength(label, font=font(20))
        draw.text((x+(444-width)/2, 367), label, font=font(20), fill=brand['deep'])
    sheet.save(ROOT / 'insignia-details.png')


def main():
    manifest = {'design': 'StuHelper subbrand identities - enlarged technical insignias', 'version': 6,
                'source_sha256': hashlib.sha256(SOURCE.read_bytes()).hexdigest(),
                'canvas': [512, 512], 'background': 'transparent',
                'rule': 'Only the paper plane has gradient folds. The orbital ribbon uses one flat color. Service insignias use detailed flat linework with AI emphasized: ChatGPT is 41 percent larger and Claude 74 percent larger than version 5; Store and Payment are 21 percent larger.',
                'sources': {
                    'stuhelper-main.svg': {'path': 'reference/stuhelper-main.svg', 'sha256': hashlib.sha256(SOURCE.read_bytes()).hexdigest()},
                    'openai.svg': {'path': 'reference/openai.svg', 'sha256': hashlib.sha256((ROOT / 'reference/openai.svg').read_bytes()).hexdigest()},
                    'claude-color.svg': {'path': 'reference/claude-color.svg', 'sha256': hashlib.sha256((ROOT / 'reference/claude-color.svg').read_bytes()).hexdigest()},
                },
                'brands': {}}
    for key, brand in BRANDS.items():
        directory = ROOT / key
        directory.mkdir(exist_ok=True)
        variants = {
            '': svg_document(key),
            '-dark': svg_document(key, dark=True),
            '-mono': svg_document(key, '#152D49'),
            '-white': svg_document(key, '#FFFFFF'),
            '-icon': svg_document(key, micro=True),
            '-wordmark': wordmark(key),
            '-wordmark-dark': wordmark(key, dark=True),
        }
        for suffix, svg in variants.items():
            (directory / f'stuhelper-{key}{suffix}.svg').write_text(svg)
        render(variants[''], 1024).save(directory / f'stuhelper-{key}.png')
        render(variants[''], 512).save(directory / f'stuhelper-{key}-512.png')
        for size in [16, 24, 32, 48, 64]:
            render(variants['-icon'], size).save(directory / f'favicon-{size}.png')
        render(variants['-icon'], 64).save(directory / 'favicon.ico', format='ICO', sizes=[(16,16), (32,32), (48,48), (64,64)])
        manifest['brands'][key] = {'name': brand['name'], 'accent': brand['accent'], 'symbol': brand['description'], 'files': sorted(p.name for p in directory.iterdir() if p.is_file())}
    (ROOT / 'manifest.json').write_text(json.dumps(manifest, ensure_ascii=False, indent=2))
    study_sheet()
    detail_sheet()


if __name__ == '__main__':
    main()
