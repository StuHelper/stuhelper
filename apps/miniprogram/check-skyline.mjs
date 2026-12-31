// TDesign ships its dialog footer as a prebuilt stylesheet outside the CSS
// minifier. Expand the shorthand (including its implicit wrap reset) in both
// builds, leaving installed dependencies and the order of actions untouched.
import { readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { join, sep } from 'node:path'
import { pruneIcons } from './tdesign-icons.mjs'
import postcss from 'postcss'
import { checkWxss } from '../../scripts/miniprogram-rendering.mjs'

let checked = 0
let expanded = 0
const files = readdirSync('dist', { recursive: true })
for (const name of files) {
  if (!name.endsWith('.wxss')) continue
  const file = join('dist', name)
  const vendor = name.split(sep).includes('miniprogram_npm')
  const source = readFileSync(file, 'utf8')
  if (!vendor) checkWxss(source, file)
  const sheet = postcss.parse(source, { from: file })
  if (vendor && file.endsWith(join('tdesign-miniprogram', 'icon', 'icon.wxss'))) {
    const templates = files.filter((path) => path.endsWith('.wxml') && !path.split(sep).includes('miniprogram_npm'))
    const count = pruneIcons(sheet, templates.map((path) => readFileSync(join('dist', path), 'utf8')))
    console.log('TDesign icons retained:', count)
  }
  sheet.walkDecls((decl) => {
    const prop = decl.prop.toLowerCase()
    const value = decl.value.trim().toLowerCase()
    if (vendor && prop === 'flex-flow' && value === 'column-reverse') {
      decl.cloneBefore({ prop: 'flex-direction' })
      decl.replaceWith(decl.clone({ prop: 'flex-wrap', value: 'nowrap' }))
      expanded++
    } else if (
      prop === 'flex-flow' ||
      prop.endsWith('backdrop-filter') ||
      (prop === 'display' && /^(inline-)?grid$/.test(value))
    ) {
      throw decl.error('Unsupported Skyline declaration in ' + file)
    }
  })
  const result = sheet.toString()
  if (source !== result) writeFileSync(file, result)
  if (!vendor) checked++
}
console.log('Skyline WXSS OK: %d first-party files, %d vendor declarations expanded', checked, expanded)
