import { readFileSync, writeFileSync } from 'node:fs'

const files = `house book-open messages-square user-round plus search bell chevron-down
chevron-right chevron-left sliders-horizontal graduation-cap sparkles arrow-left-right layout-grid
users-round map-pin calendar-days history clock shield-check shield wallet id-card badge-check
heart message-circle bookmark thumbs-up thumbs-down star flame feather pen-line square-pen
cloud-upload download file-text file-spreadsheet archive folder-open settings user lock eye eye-off
globe languages moon sun smartphone link-2 refresh-cw qr-code image circle-question-mark code-xml
key-round user-x log-out x check ellipsis inbox circle-alert clipboard-check menu`.split(/\s+/)
const widths = {
  "plus": 2.5,
  "menu": 1.9,
  "search": 1.8,
  "chevronDown": 1.9,
  "chevronRight": 1.8,
  "chevronLeft": 1.85,
  "slidersHorizontal": 1.8,
  "history": 1.8,
  "shieldCheck": 1.85,
  "wallet": 1.85,
  "idCard": 1.85,
  "badgeCheck": 1.8,
  "feather": 1.8,
  "penLine": 1.8,
  "cloudUpload": 1.8,
  "globe": 1.8,
  "link2": 1.8,
  "logOut": 1.85,
  "x": 1.85,
  "check": 2.0,
  "inbox": 1.65
}
const file = (path) => new URL('../../apps/' + path, import.meta.url)
const lucide = (path) => readFileSync(file('web/node_modules/lucide-vue-next/' + path), 'utf8')
if (JSON.parse(lucide('package.json')).version !== '1.0.0') throw Error('Review Lucide inputs before updating the icon manifest')
const notice = '// Generated from lucide-vue-next. Do not edit.\n/*\n' + lucide('LICENSE').trim() + '\n*/\n'

// Read the literal icon nodes only. Never execute a vendor module in the generator.
const icons = Object.fromEntries(files.map((name) => {
  const js = lucide('dist/esm/icons/' + name + '.js')
  const literal = js.match(/createLucideIcon\("[\w-]+", (\[[\s\S]*?\])\);/)?.[1]
  if (!literal) throw Error('Unknown Lucide format: ' + name)
  const nodes = JSON.parse(literal.replace(/(\w+): /g, '"$1": '))
  for (const [, attrs] of nodes) delete attrs.key
  return [name.replace(/-(\w)/g, (_, x) => x.toUpperCase()), nodes]
}))

// Only the open silhouettes need an explicit closure/cutout in the active state.
const solids = {
  userRound: [['circle', {cx: '12', cy: '8', r: '5'}], ['path', {d: 'M4 21a8 8 0 0 1 16 0Z'}]],
  house: [['path', {d: icons.house[1][1].d + 'M9 21V13a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v8Z'}]],
  bookOpen: [['path', {d: 'M11.2 21Q10 18 7 18H2V3h5q4.2 0 4.2 4ZM12.8 21Q14 18 17 18h5V3h-5q-4.2 0-4.2 4Z'}]],
  messagesSquare: [icons.messagesSquare[0], ['path', {d: icons.messagesSquare[1][1].d + 'V14h6a4 4 0 0 0 4-4V9Z'}]],
}
function svg(nodes) {
  return nodes.map(([tag, attrs]) => '<' + tag + Object.entries(attrs)
    .map(([k,v]) => ' ' + k + '="' + (k === 'fill' && v === 'currentColor' ? 'black' : v) + '"').join('') + '/>').join('')
}
if (Object.keys(icons).length !== 67) throw Error('Incomplete Lucide manifest')
const map = (data) => Object.entries(data).map(([name,nodes]) => '  ' + name + ": '" + svg(nodes) + "',").join('\n')
const ts = notice + 'export const shIcons = {\n' + map(icons) +
  '\n} as const\nexport type ShIconName = keyof typeof shIcons\n' +
  'export const shFilledIcons: Partial<Record<ShIconName, string>> = {\n' + map(solids) + '\n}\n' +
  'const widths: Partial<Record<ShIconName, number>> = ' + JSON.stringify(widths) + '\n' +
  'export function shIconSvg(name: ShIconName, filled = false, strokeWidth = widths[name] ?? 1.75) {\n' +
  '  const body = (filled && shFilledIcons[name]) || shIcons[name]\n' +
  '  return \'<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" stroke-linecap="round" stroke-linejoin="round" fill-rule="evenodd" fill="\' + (filled ? "black" : "none") + \'" stroke="black" stroke-width="\' + (filled && shFilledIcons[name] ? 0 : strokeWidth) + \'">\' + body + "</svg>"\n}\n'
if (Buffer.byteLength(ts) >= 16384) throw Error('MiniProgram SVG budget exceeded')
writeFileSync(file('miniprogram/src/runtime/sh-icons.gen.ts'), ts)

// Compile paths at build time. Relative coordinates are resolved against each
// segment's start, including implicit repetitions and smooth quadratic curves.
function path(d) {
  const parts = d.match(/[a-z]|[-+]?(?:\d*\.)?\d+(?:e[-+]?\d+)?/gi)
  let i = 0, cmd, x = 0, y = 0, sx = 0, sy = 0, control
  const number = () => {
    const n = Number(parts[i++])
    if (!Number.isFinite(n)) throw Error('Malformed path: ' + d)
    return n
  }
  const add = (a,b) => +(a+b).toFixed(6)
  const ops = []
  while (i < parts.length) {
    if (/^[a-z]$/i.test(parts[i])) cmd = parts[i++]
    if (!cmd) throw Error('Missing SVG path command: ' + d)
    const relative = cmd === cmd.toLowerCase()
    const point = () => [add(relative ? x : 0, number()), add(relative ? y : 0, number())]
    const prev = control
    control = null
    switch (cmd.toUpperCase()) {
      case 'M':
        ;[sx,sy] = [x,y] = point()
        ops.push('moveTo(' + [x,y] + ')')
        cmd = relative ? 'l' : 'L'
        break
      case 'V': case 'H': case 'L':
        if (cmd.toUpperCase() === 'H') x = add(relative ? x : 0, number())
        else if (cmd.toUpperCase() === 'V') y = add(relative ? y : 0, number())
        else [x,y] = point()
        ops.push('lineTo(' + [x,y] + ')')
        break
      case 'A': {
        const [rx,ry,angle,large,cw] = Array.from({length:5}, number)
        ;[x,y] = point()
        ops.push('arcToPoint(const Offset(' + [x,y] + '), radius: const Radius.elliptical(' + [rx,ry] +
          '), rotation: ' + angle + ', largeArc: ' + !!large + ', clockwise: ' + !!cw + ')')
        break
      }
      case 'C': {
        const a = point(), b = point()
        ;[x,y] = point()
        ops.push('cubicTo(' + [a,b,x,y] + ')')
        break
      }
      case 'T': case 'Q':
        control = cmd.toUpperCase() === 'Q' ? point() : prev ? [add(2*x,-prev[0]),add(2*y,-prev[1])] : [x,y]
        ;[x,y] = point()
        ops.push('quadraticBezierTo(' + [control,x,y] + ')')
        break
      case 'Z':
        x = sx
        y = sy
        ops.push('close()')
        cmd = ''
        break
      default: throw Error('Unsupported SVG path command: ' + cmd)
    }
  }
  return ops
}
function primitive([tag,a]) {
  switch (tag) {
    case 'path': return path(a.d)
    case 'line': return path('M' + [a.x1,a.y1] + 'L' + [a.x2,a.y2])
    case 'polygon': case 'polyline': return path('M' + a.points + (tag === 'polygon' ? 'Z' : ''))
    case 'rect': return ['addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(' +
      [a.x,a.y,a.width,a.height] + '), const Radius.elliptical(' + [a.rx ?? a.ry ?? 0,a.ry ?? a.rx ?? 0] + ')))']
    case 'circle': case 'ellipse': return ['addOval(Rect.fromCenter(center: const Offset(' +
      [a.cx,a.cy] + '), width: ' + 2*(a.rx ?? a.r) + ', height: ' + 2*(a.ry ?? a.r) + '))']
    default: throw Error('Unsupported SVG element: ' + tag)
  }
}
function paths(data) {
  return Object.entries(data).map(([name,nodes]) =>
    '  ShIconName.' + name + ' => Path()\n    ..' + nodes.flatMap(primitive).join('\n    ..') + ',').join('\n')
}
const dart = notice + `import 'package:material_ui/material_ui.dart';

enum ShIconName {
  ${Object.keys(icons).map(name => name + (widths[name] ? '(' + widths[name] + ')' : '')).join(',\n  ')};

  const ShIconName([this.strokeWidth = 1.75]);
  final double strokeWidth;
}

class ShIcon extends StatelessWidget {
  const ShIcon(this.name, {super.key, this.size = 20, this.color, this.filled = false, double? strokeWidth}) : _stroke = strokeWidth;
  final ShIconName name;
  final double size;
  final double? _stroke;
  double get strokeWidth => _stroke ?? name.strokeWidth;
  final Color? color;
  final bool filled;

  @override
  Widget build(BuildContext context) {
    final rtl = Directionality.of(context) == TextDirection.rtl;
    final glyph = rtl ? switch (name) {
      ShIconName.chevronLeft => ShIconName.chevronRight,
      ShIconName.chevronRight => ShIconName.chevronLeft,
      _ => name,
    } : name;
    return SizedBox.square(dimension: size, child: CustomPaint(
      painter: _IconPainter(glyph, color ?? IconTheme.of(context).color ??
          Theme.of(context).colorScheme.onSurface, filled, strokeWidth, rtl),
    ));
  }
}

class _IconPainter extends CustomPainter {
  const _IconPainter(this.name, this.color, this.filled, this.width, this.rtl);
  final ShIconName name;
  final Color color;
  final bool filled;
  final double width;
  final bool rtl;
  static final _paths = <(ShIconName,bool),Path>{};

  @override
  void paint(Canvas canvas, Size size) {
    final path = _paths.putIfAbsent((name,filled), () => _path(name,filled));
    final paint = Paint()..color = color..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round..strokeWidth = width..isAntiAlias = true;
    canvas.save();
    canvas.scale(size.width / 24, size.height / 24);
    if (rtl && name == ShIconName.logOut) {
      canvas.translate(24, 0);
      canvas.scale(-1, 1);
    }
    if (filled) canvas.drawPath(path, paint);
    if (!filled || !const {${Object.keys(solids).map(name => 'ShIconName.' + name).join(', ')}}.contains(name)) {
      canvas.drawPath(path, paint..style = PaintingStyle.stroke);
    }
    canvas.restore();
  }

  @override
  bool shouldRepaint(_IconPainter old) =>
      name != old.name || color != old.color || filled != old.filled || width != old.width || rtl != old.rtl;
}

Path _path(ShIconName name, bool filled) {
  if (filled) {
    final solid = switch (name) {
${paths(solids)}
      _ => null,
    };
    if (solid != null) return solid..fillType = PathFillType.evenOdd;
  }
  return switch (name) {
${paths(icons)}
  };
}
`
writeFileSync(file('native/lib/theme/icons.gen.dart'), dart)
