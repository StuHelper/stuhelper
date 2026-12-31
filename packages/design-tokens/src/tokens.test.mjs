import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { dartTheme, tokenFiles } from '../generate.mjs'
import { adminTokens, darkTokens, lightTokens } from './tokens.gen'

function rgb(value, surface) {
  if (value.startsWith('#')) return value.slice(1).match(/../g).map(part => parseInt(part, 16))
  const [r, g, b, alpha] = value.slice(5, -1).split(', ').map(Number)
  const base = rgb(surface)
  return [r, g, b].map((v, i) => Math.round(v * alpha + base[i] * (1 - alpha)))
}

function luminance(value, surface) {
  const [r, g, b] = rgb(value, surface).map(channel => {
    const n = channel / 255
    return n <= 0.04045 ? n / 12.92 : ((n + 0.055) / 1.055) ** 2.4
  })
  return r * 0.2126 + g * 0.7152 + b * 0.0722
}

function checkContrast(tokens, fg, bg) {
  const a = luminance(tokens[fg], tokens.surface)
  const b = luminance(tokens[bg], tokens.surface)
  const contrast = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
  expect(contrast, fg + ' on ' + bg).toBeGreaterThanOrEqual(4.5)
}

const roles = [
  ['primary', 'button-fill', 'on-accent'],
  ['secondary', 'accent-fill', 'on-accent-fill'],
  ['tertiary', 'rating-fill', 'on-rating'],
  ['error', 'danger-fill', 'on-danger'],
]
const dartName = key => key.replace(/-(\w)/g, (_, c) => c.toUpperCase())

describe.each([['light', lightTokens], ['dark', darkTokens]])('%s palette', (mode, tokens) => {
  it('has legible tertiary text, labels, and unread counts', () => {
    checkContrast(tokens, 'label-3', 'surface')
    checkContrast(tokens, 'label-3', 'bg')
    checkContrast(tokens, 'rating-text', 'rating-soft')
    checkContrast(tokens, 'on-badge', 'badge-fill')
    expect(tokens['badge-dot']).not.toEqual(tokens['badge-fill'])
  })

  it('uses paired foregrounds and fills in Dart, CSS and TS', () => {
    const dart = dartTheme.split('class Sh' + (mode === 'light' ? 'Light' : 'Dark') + 'Tokens {')[1].split('}')[0]
    for (const [role, fill, onFill] of roles) {
      checkContrast(tokens, onFill, fill)
      expect(dartTheme).toContain(role + ': t.' + dartName(fill) + ',')
      expect(dartTheme).toContain('on' + role[0].toUpperCase() + role.slice(1) + ': t.' + dartName(onFill) + ',')
      for (const key of [fill, onFill]) {
        expect(dart).toContain(dartName(key) + ' = Color(0xff' + tokens[key].slice(1) + ');')
        for (const file of ['tokens.gen.css', 'miniprogram.gen.wxss'])
          expect(tokenFiles.get('src/' + file)).toContain('--' + key + ': rgba(' + rgb(tokens[key]).join(', ') + ', 1);')
      }
    }
  })

  it('keeps both admin button pairs accessible', () => {
    checkContrast(adminTokens[mode], 'primary-foreground', 'button-primary')
    checkContrast(adminTokens[mode], 'destructive-foreground', 'button-danger')
    expect(tokenFiles.get('src/admin.gen.css')).toContain('--button-primary: rgba(' +
      rgb(adminTokens[mode]['button-primary']).join(', ') + ', 1);')
  })
})

it('binds WeChat text to the label palette independently of decorative colors', () => {
  const wxss = tokenFiles.get('src/miniprogram.gen.wxss')
  expect(wxss).toContain('.badge { --c-red: var(--badge-fill); }')
  expect(wxss).toContain('.micro-tag.strong, .micro-tag.gold { --rating-gold: var(--rating-text); }')
})

it('produces exactly the four current package outputs and symmetric theme keys and types', () => {
  expect(tokenFiles.size).toBe(4)
  for (const [file, text] of tokenFiles)
    expect(readFileSync(new URL('../' + file, import.meta.url), 'utf8')).toBe(text)
  const raw = JSON.parse(readFileSync(new URL('../tokens.json', import.meta.url), 'utf8'))
  const types = group => Object.fromEntries(Object.entries(group).map(([k, v]) => [k, v.$type]))
  for (const theme of [raw, raw.admin]) expect(types(theme.dark)).toEqual(types(theme.light))
  expect(adminTokens.dark['sh-card-shadow']).toBe('none')
})
