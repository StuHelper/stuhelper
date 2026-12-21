// @vitest-environment jsdom
import { expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { useRuntime, createShell } from '@stuhelper/vue-core'
import { covers, useFilter, schoolScope, dimensions } from './scope'

it('requires every dimension to be covered by one grant', () => {
  const target = { school: 'east', campus: 'north', module: 'items', group_id: 'g1' }
  for (const key of dimensions) {
    expect(covers({ ...target, [key]: '*' }, target)).toBe(true)
    expect(covers({ ...target, [key]: 'other' }, target)).toBe(false)
    expect(covers(target, { ...target, [key]: '*' })).toBe(false)
  }
})
it('selects a covering grant across unrelated permissions and schools', async () => {
  let filter!: ReturnType<typeof useFilter>
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    filter = useFilter('items')
    return () => h('div')
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home', permission: 'read' } }],
    { 'zh-CN': {} },
    {},
  )
  app.mount(document.createElement('div'))
  try {
    await rt.router.push('/?school=east')
    const grant = { ...schoolScope('east'), permission: 'read', campus: 'north', module: 'items' }
    const user = {
      id: 'u',
      username: 'u',
      display_name: 'U',
      is_super_admin: false,
      permissions: ['read'],
      consent_required: false,
      closure_effective_at: null,
      grants: [
        { ...grant, permission: 'write', campus: '*' },
        { ...grant, school: 'west' },
        { ...grant, group_id: 'g' },
        grant,
      ],
    }
    rt.confirmSession(user, rt.csrf())
    expect(filter.value).toEqual({ ...schoolScope('east'), campus: 'north', module: 'items' })
    rt.confirmSession(
      { ...user, grants: [...user.grants, { ...schoolScope('east'), permission: 'read' }] },
      rt.csrf(),
    )
    expect(filter.value).toEqual(schoolScope('east'))
  } finally {
    app.unmount()
    history.replaceState({}, '', '/')
  }
})
