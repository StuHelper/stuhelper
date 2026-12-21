// @vitest-environment jsdom
import { defineComponent, h, nextTick, ref } from 'vue'
import { createShell } from '@stuhelper/vue-core'
import { expect, it } from 'vitest'
import { usePolicyDrafts } from './usePolicyDrafts'
import type { Policy } from './api'
it('keeps edited baseline revisions across refreshes and validates integer bounds', async () => {
  const old: Policy = {
    key: 'limit',
    kind: 'int',
    effective: 3,
    revision: 1,
    min: 1,
    max: 10,
    configured: 3,
    default: 3,
    description: '',
    school: false,
    title: 'policies.title',
  }
  const policies = ref([old])
  let form!: ReturnType<typeof usePolicyDrafts>
  const root = defineComponent(() => {
    form = usePolicyDrafts(policies)
    return () => h('div')
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    {
      'zh-CN': {
        'policyCenter.errors.invalidInteger': 'integer',
        'policyCenter.errors.outOfBounds': 'range',
      },
    },
    {},
  )
  app.mount(document.createElement('div'))
  try {
    form.drafts.limit = 1.5
    expect(form.boundsError(old)).toBe('integer')
    form.drafts.limit = 11
    expect(form.boundsError(old)).toBe('range')
    form.drafts.limit = 7
    expect(form.boundsError(old)).toBe('')
    const next = { ...old, revision: 2, effective: 4 }
    policies.value = [next]
    await nextTick()
    expect(form.original.limit.revision).toBe(1)
    expect(form.drafts.limit).toBe(7)
    form.sync(next, true)
    expect(form.original.limit.revision).toBe(2)
    expect(form.isDirty(next)).toBe(true)
    form.sync(next)
    expect(form.isDirty(next)).toBe(false)
    expect(form.drafts.limit).toBe(4)
  } finally {
    app.unmount()
  }
})
