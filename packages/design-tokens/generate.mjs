import { readFileSync, writeFileSync } from 'node:fs'
const file = (path) => new URL(path, import.meta.url)
const { shared, light, dark } = JSON.parse(readFileSync(file('tokens.json'), 'utf8'))

const dimension = ({ value, unit }) => value + unit
const color = ({ components, alpha = 1 }) =>
  'rgba(' + [...components.map((n) => Math.round(n * 255)), alpha].join(', ') + ')'
const formats = {
  color,
  dimension,
  number: String,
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
function variables(group) {
  return Object.entries(group)
    .map(([name, { $type, $value }]) => '  --' + name + ': ' + formats[$type]($value) + ';')
    .join('\n')
}
const header = '/* Generated from tokens.json. */\n'
for (const [filename, root] of [
  ['tokens.gen.css', ':root'],
  ['miniprogram.gen.wxss', 'page'],
]) {
  const explicit = (mode) =>
    root === 'page' ? root + '.' + mode : root + '[data-theme="' + mode + '"]'
  const block = (selector, mode, group) =>
    selector + ' {\n  color-scheme: ' + mode + ';\n' + variables(group) + '\n}\n'
  const common =
    root +
    ' {\n' +
    variables(shared) +
    '\n  --glass-filter: saturate(var(--glass-saturation)) blur(var(--glass-blur));\n}\n'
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
