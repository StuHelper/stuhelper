import assert from 'node:assert/strict'
import test from 'node:test'
import { checkPageRenderer, checkWxml, checkWxss } from './miniprogram-rendering.mjs'
import { assertAppJsonRendererConstraints } from './check-mobile-spec.mjs'

const page = { path: 'sample', currentRenderer: 'skyline', targetRenderer: 'skyline', skylineStatus: 'current' }
const config = { renderer: 'skyline', componentFramework: 'glass-easel' }
const list = (children, type = 'list') =>
  checkWxml('<scroll-view scroll-y type="' + type + '" bind:scroll="onHostScroll" bind:scrolltolower="onHostLower" scroll-top="{{scrollTop}}" scroll-into-view="{{scrollAnchor}}">' + children + '</scroll-view>', 'sample')
const items = '<view wx:for="{{rows}}" wx:key="id"><text>{{item.title}}</text></view>'

test('rejects unapproved Skyline, global AB opt-out and duplicate refresh entrypoints', () => {
  assert.throws(() => assertAppJsonRendererConstraints({ renderer: 'skyline' }, 'sample'), /global renderer/)
  assert.throws(() => assertAppJsonRendererConstraints({ rendererOptions: { skyline: { disableABTest: false } } }, 'sample'), /disableABTest/)
  assert.throws(() => checkPageRenderer(config, { ...page, skylineStatus: 'required' }, list(items)), /not approved/)
  assert.throws(() => checkPageRenderer({ enablePullDownRefresh: true }, page, checkWxml('<scroll-view refresher-enabled/>'), true), /duplicate refresh/)
})

test('rejects loop-scoped includes across nested WXML elements and aliases', () => {
  checkWxml('<!-- <include/> --><include src="status.wxml"/>' + items, 'sample')
  checkWxml('<block wx:for="{{rows}}"><template is="row" data="{{item}}"/></block>', 'sample')
  for (const markup of [
    '<block wx:for="{{rows}}" wx:for-item="row"><view wx:if="{{row.x > 0}}"><include src="body.wxml"/></view></block>',
    '<include src="body.wxml" wx:for="{{rows}}"/>',
  ]) assert.throws(() => checkWxml(markup, 'sample'), /include in wx:for/)
})

test('rejects unsupported WXSS declarations and nested attribute selectors', () => {
  checkWxss('/* .old::after {} */ .card { display: flex; flex-direction: row }', 'sample')
  for (const css of [
    '.x {display: grid!important}', '.x { POSITION: sticky }', 't-button:not([block]) {}',
    '.x::after {}', '.x:before {}', '.x { display:inline-flex }',
  ]) assert.throws(() => checkWxss(css, 'sample'), /sample/)
})

test('requires direct recyclable list children and local ScrollHost bindings', () => {
  checkPageRenderer(config, page, list(items))
  checkPageRenderer(config, page, list('<list-view>' + items + '</list-view>', 'custom'))
  assert.throws(() => checkPageRenderer(config, page, list('<view>' + items + '</view>')), /direct recyclable/)
  assert.throws(() => checkPageRenderer(config, page, list(items, 'default')), /scroll-view type/)
  assert.throws(() => checkPageRenderer(config, page, list(items), true), /one local refresher/)
})
