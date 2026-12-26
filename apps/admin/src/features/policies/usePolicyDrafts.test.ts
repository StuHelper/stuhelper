// @vitest-environment jsdom
import { defineComponent, h, nextTick, ref } from 'vue'
import { createShell } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import PolicyValueInput from './PolicyValueInput.vue'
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

it('renders the negative review threshold with its actual integer limits', async () => {
  const key = 'reviews.low_score_fold_threshold'
  const desc: Policy = {
    key, kind: 'int', effective: -5, default: -5, configured: -5, min: -100, max: -1,
    revision: 1, school: true, title: 'policy.' + key + '.title', description: 'policy.' + key + '.description',
  }
  const root = defineComponent(() => () => h(PolicyValueInput, {
    desc, current: -5, modelValue: -5, error: '', disabled: false,
  }))
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'policies.title' } }], admin, {})
  const host = document.createElement('div')
  app.mount(host)
  try {
    await nextTick()
    expect(host.querySelector<HTMLInputElement>('input')?.value).toBe('-5')
    expect(host.textContent).toContain('-100')
    expect(host.textContent).toContain('-1')
    expect(host.innerHTML).not.toContain(desc.title)
  } finally {
    app.unmount()
  }
})
