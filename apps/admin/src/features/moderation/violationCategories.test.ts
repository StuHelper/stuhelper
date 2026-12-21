// @vitest-environment jsdom
import { defineComponent, h } from 'vue'
import { expect, it } from 'vitest'
import { createShell } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import { useCategoryLabel } from './violationCategories'

it('translates known moderation categories and renders unknown codes verbatim', () => {
  const root = defineComponent(() => {
    const label = useCategoryLabel()
    return () => h('div', [label('spam'), ' / ', label('new_category')])
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    admin,
    {},
  )
  const host = document.createElement('div')
  try {
    app.mount(host)
    expect(host.textContent).toBe(
      admin['zh-CN']['page.moderation.categories.spam'] + ' / new_category',
    )
  } finally {
    app.unmount()
    localStorage.clear()
  }
})
