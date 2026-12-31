// Defaults in the shipped TDesign WXML, WXS and JS (including progress status,
// radio/checkbox state, input clear, cell arrows and the two rating states).
const defaults = [
  'check', 'check-1', 'check-circle-filled', 'chevron-right', 'close',
  'close-circle-filled', 'error-circle-filled', 'minus', 'remove-1', 'search', 'star-filled',
]

// Run against the build's own WXML so the composed package includes its extensions.
export function pruneIcons(sheet, templates) {
  const keep = new Set(defaults)
  for (const source of templates) {
    for (const [tag, component] of source.matchAll(/<t-([\w-]+)\b(?:[^>"']|"[^"]*"|'[^']*')*>/g)) {
      for (const [, prop, , value] of tag.matchAll(/\s([\w-]+)\s*=\s*(["'])(.*?)\2/gs)) {
        if (!(component === 'icon' && prop === 'name') && !/(^|-)icon$/.test(prop)) continue
        if (!value) continue
        if (!/^[\w-]+$/.test(value)) throw new Error('Unresolved TDesign icon in ' + tag)
        keep.add(value)
      }
    }
    for (const [, name] of source.matchAll(/\bt-icon-([\w-]+|\{\{)/g)) keep.add(name)
  }
  const rules = new Map()
  sheet.walkRules(/^\.t-icon-([\w-]+):before$/, (rule) => {
    rules.set(rule.selector.slice(8, -7), rule)
  })
  for (const name of keep) {
    if (!rules.has(name)) throw new Error('Missing TDesign glyph: ' + name)
  }
  for (const [name, rule] of rules) if (!keep.has(name)) rule.remove()
  return keep.size
}
