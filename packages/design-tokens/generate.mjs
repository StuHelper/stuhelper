import { readFileSync, writeFileSync } from 'node:fs'
const file = (path) => new URL(path, import.meta.url)
const { shared, light, dark, admin, $extensions } = JSON.parse(
  readFileSync(file('tokens.json'), 'utf8'),
)

const dimension = ({ value, unit }) => value + unit
const color = ({ components, alpha = 1 }) =>
  'rgba(' + [...components.map((n) => Math.round(n * 255)), alpha].join(', ') + ')'
const hexColor = ({ components, alpha = 1 }) => {
  const bytes = components.map((n) =>
    Math.round(n * 255)
      .toString(16)
      .padStart(2, '0'),
  )
  return alpha < 1
    ? color({ components, alpha })
    : '#' + bytes.join('')
}
const formats = {
  color,
  dimension,
  number: String,
  string: String,
  cubicBezier: (values) => 'cubic-bezier(' + values.join(', ') + ')',
  fontFamily: (names) => names.map((s) => (s.includes(' ') ? JSON.stringify(s) : s)).join(', '),
  shadow: (layers) =>
    layers
      .map(
        ({ inset, offsetX, offsetY, blur, spread, color: tint }) =>
          (inset ? 'inset ' : '') +
          [offsetX, offsetY, blur, spread].map(dimension).join(' ') +
          ' ' +
          color(tint),
      )
      .join(', '),
}
const tsFormats = {
  ...formats,
  color: hexColor,
}
function variables(group) {
  return Object.entries(group)
    .map(([name, { $type, $value }]) => '  --' + name + ': ' + formats[$type]($value) + ';')
    .join('\n')
}
function toRecord(group) {
  return Object.fromEntries(
    Object.entries(group).map(([name, { $type, $value }]) => [name, tsFormats[$type]($value)]),
  )
}
if (Object.keys(light).sort().join() !== Object.keys(dark).sort().join()) {
  throw new Error('Light and dark tokens must have the same keys')
}
if (Object.keys(admin.light).sort().join() !== Object.keys(admin.dark).sort().join()) {
  throw new Error('Admin light and dark tokens must have the same keys')
}
const css = {
  ...$extensions['org.stuhelper.css'],
  'glass-filter': `saturate(${shared['glass-saturation'].$value * 100}%) blur(${dimension(shared['glass-blur'].$value)})`,
}
const header = '/* Generated from tokens.json. */\n'
for (const [filename, root] of [
  ['tokens.gen.css', ':root'],
  ['miniprogram.gen.wxss', 'page'],
]) {
  const explicit = (mode) =>
    root === 'page'
      ? `page.${mode}, .sh-page.${mode}, .sh-tabbar.${mode}`
      : root + '[data-theme="' + mode + '"]'
  const block = (selector, mode, group) =>
    selector + ' {\n  color-scheme: ' + mode + ';\n' + variables(group) + '\n}\n'
  const common =
    root +
    ' {\n' +
    variables(shared) +
    '\n' +
    Object.entries(css)
      .map(([key, value]) => `  --${key}: ${value};`)
      .join('\n') +
    '\n}\n'
  const system = '@media (prefers-color-scheme: dark) {\n' + block(root, 'dark', dark) + '}\n'
  writeFileSync(
    file('src/' + filename),
    header +
      common +
      block(root + ', ' + explicit('light'), 'light', light) +
      system +
      block(explicit('dark'), 'dark', dark),
  )
}

const adminFont = formats.fontFamily(shared.font.$value)
const adminEase = formats.cubicBezier(shared['ease-out'].$value)
writeFileSync(
  file('src/admin.gen.css'),
  header +
    ':root {\n' +
    variables(admin.shared) +
    '\n' +
    variables(admin.light) +
    '\n  --sh-font: ' +
    adminFont +
    ';\n  --sh-ease: ' +
    adminEase +
    ';\n}\n' +
    'html.dark, html[data-theme="dark"] {\n' +
    variables(admin.dark) +
    '\n}\n',
)

const tsHeader = '// Generated from tokens.json.\n'
writeFileSync(
  file('src/tokens.gen.ts'),
  tsHeader +
    `export const sharedTokens = ${JSON.stringify(toRecord(shared), null, 2)} as const\n` +
    `export const lightTokens = ${JSON.stringify(toRecord(light), null, 2)} as const\n` +
    `export const darkTokens = ${JSON.stringify(toRecord(dark), null, 2)} as const\n` +
    `export const adminTokens = ${JSON.stringify(
      {
        shared: toRecord(admin.shared),
        light: toRecord(admin.light),
        dark: toRecord(admin.dark),
      },
      null,
      2,
    )} as const\n`,
)

// Flutter uses logical pixels. CSS rem values are relative to a 16px root.
const pixels = ({value, unit}) => value * (unit === 'rem' ? 16 : 1)
const dartColor = ({components, alpha = 1}) =>
  'Color(0x' + [alpha, ...components].map(n => Math.round(n * 255).toString(16).padStart(2, '0')).join('') + ')'
const dartFormats = {
  color: dartColor,
  number: String,
  fontFamily: JSON.stringify,
  cubicBezier: values => 'Cubic(' + values.join(', ') + ')',
  shadow: layers => '<BoxShadow>[' + layers.map(v =>
    'BoxShadow(color: ' + dartColor(v.color) + ', offset: Offset(' + pixels(v.offsetX) + ', ' +
    pixels(v.offsetY) + '), blurRadius: ' + pixels(v.blur) + ', spreadRadius: ' + pixels(v.spread) + ')',
  ).join(', ') + ']',
}
function dartTokens(name, tokens) {
  const lines = Object.entries(tokens).map(([key, {$type, $value}]) => {
    const id = key.replace(/-(\w)/g, (_, c) => c.toUpperCase())
    const dimension = $type === 'dimension'
    return '  static const ' + (dimension ? 'double ' : '') + id + ' = ' +
      (dimension ? pixels($value) : dartFormats[$type]($value)) + ';'
  })
  return 'abstract final class Sh' + name + 'Tokens {\n' + lines.join('\n') + '\n}\n\n'
}
writeFileSync(file('../../apps/native/lib/theme/tokens.gen.dart'), tsHeader +
  "import 'package:material_ui/material_ui.dart';\n\n" +
  dartTokens('Shared', shared) + dartTokens('Light', light) + dartTokens('Dark', dark) +
  `ThemeData buildTheme(Brightness brightness) {
  final dark = brightness == Brightness.dark;
  final accent = dark ? ShDarkTokens.accent : ShLightTokens.accent;
  return ThemeData(
    brightness: brightness,
    fontFamilyFallback: ShSharedTokens.font,
    scaffoldBackgroundColor: dark ? ShDarkTokens.bg : ShLightTokens.bg,
    colorScheme: ColorScheme.fromSeed(
      brightness: brightness, seedColor: accent,
      surface: dark ? ShDarkTokens.surface : ShLightTokens.surface,
      onSurface: dark ? ShDarkTokens.label : ShLightTokens.label,
      primary: dark ? ShDarkTokens.buttonFill : ShLightTokens.buttonFill,
      onPrimary: dark ? ShDarkTokens.onAccent : ShLightTokens.onAccent,
      error: dark ? ShDarkTokens.danger : ShLightTokens.danger,
    ),
    cardTheme: CardThemeData(
      elevation: 0,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(ShSharedTokens.radius)),
    ),
  );
}
`)
