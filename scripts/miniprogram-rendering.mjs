import assert from 'node:assert/strict'
import { parseDocument } from 'htmlparser2'
import postcss from 'postcss'
import selectorParser from 'postcss-selector-parser'

export function checkWxml(source, file) {
  const elements = []
  function visit(node, loop) {
    if (!node.attribs) return
    const scoped = loop || Object.hasOwn(node.attribs, 'wx:for') || Object.hasOwn(node.attribs, 'wx:for-items')
    assert(!(node.name === 'include' && scoped), file + ': include in wx:for must use a template with explicit data')
    elements.push(node)
    for (const child of node.children) visit(child, scoped)
  }
  for (const child of parseDocument(source, { xmlMode: true }).children) visit(child, false)
  return elements
}

export function checkWxss(source, file) {
  const selectors = selectorParser((root) => {
    root.walkAttributes(() => assert.fail(file + ': attribute selector'))
    root.walkPseudos(({ value }) => {
      assert(!/^::?(before|after)$/i.test(value), file + ': decorative pseudo-element')
    })
  })
  postcss.parse(source, { from: file }).walkRules((rule) => {
    selectors.processSync(rule.selector)
    let flex = false, direction = false
    rule.walkDecls((decl) => {
      const property = decl.prop.toLowerCase()
      const value = decl.value.toLowerCase().trim()
      if (property === 'display') {
        assert(!/^(inline-)?grid$/.test(value), file + ': display: grid')
        if (/^(inline-)?flex$/.test(value)) flex = true
      }
      if (property === 'position') assert(!/^(-webkit-)?sticky$/.test(value), file + ': position: sticky')
      if (property === 'flex-direction' && /^(row|column)(-reverse)?$/.test(value)) direction = true
    })
    assert(!flex || direction, file + ': implicit flex direction in ' + rule.selector)
  })
}

export function checkPageRenderer(config, entry, elements, rootTab, allowlist) {
  const page = entry.path
  const scrolls = elements.filter((el) => el.name === 'scroll-view')
  const refreshers = scrolls.filter(({ attribs }) => Object.hasOwn(attribs, 'refresher-enabled'))
  if (config.renderer !== 'skyline') {
    if (rootTab) {
      assert.equal(config.enablePullDownRefresh, true, page + ': missing page refresh')
      assert.equal(refreshers.length, 0, page + ': duplicate refresh')
    }
    return
  }
  assert(entry.currentRenderer === 'skyline' && entry.targetRenderer === 'skyline' &&
    entry.skylineStatus === 'current', page + ': Skyline not approved')
  assert.equal(config.componentFramework, 'glass-easel', page + ': missing glass-easel')
  for (const name of Object.keys(config.usingComponents ?? {})) {
    if (!name.startsWith('t-')) continue
    for (const tag of [name, ...(allowlist.knownTransitiveDependencies[name] ?? [])]) {
      assert(allowlist.allowedTags.includes(tag), page + ': unapproved Skyline component ' + tag)
    }
  }
  assert(!config.enablePullDownRefresh, page + ': Skyline requires local refresh')
  if (rootTab) {
    assert.equal(refreshers.length, 1, page + ': expected one local refresher')
    const attrs = refreshers[0].attribs
    assert.equal(attrs['bind:refresherrefresh'] ?? attrs.bindrefresherrefresh, 'onHostRefresh')
    assert.equal(attrs['refresher-triggered'], '{{refreshing}}')
  }
  const vertical = scrolls.filter(({ attribs }) => Object.hasOwn(attribs, 'scroll-y'))
  assert(vertical.length, page + ': missing scrolling list')
  for (const el of scrolls) {
    const attrs = el.attribs
    assert(['list', 'custom'].includes(attrs.type), page + ': invalid scroll-view type')
    if (!vertical.includes(el)) continue
    const lists = attrs.type === 'list' ? [el] : el.children.filter((child) => child.name === 'list-view')
    assert(lists.length, page + ': custom scroll-view requires a list-view')
    for (const list of lists) {
      assert(list.children.some((child) => child.attribs && child.name !== 'block' &&
        child.attribs['wx:for'] && child.attribs['wx:key']), page + ': expected direct recyclable children')
    }
    assert.equal(attrs['bind:scroll'] ?? attrs.bindscroll, 'onHostScroll')
    assert.equal(attrs['bind:scrolltolower'] ?? attrs.bindscrolltolower, 'onHostLower')
    assert.equal(attrs['scroll-top'], '{{scrollTop}}')
    assert.equal(attrs['scroll-into-view'], '{{scrollAnchor}}')
  }
}
