// @vitest-environment jsdom
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import { answerConfirm, question } from '../ui/confirm'
import { hasLeaveWarning, useLeaveGuard } from './leave'

it('guards unload, selected query parameters and route changes only while mounted', async () => {
  let runtime!: ReturnType<typeof useRuntime>
  let dirty = true
  const editor = defineComponent(() => {
    useLeaveGuard(() => (dirty ? 'discard?' : ''), { query: ['school'] })
    return () => h('form')
  })
  const root = defineComponent(() => {
    runtime = useRuntime()
    return () => h(RouterView)
  })
  const app = createShell(
    root,
    [{ path: '/', component: editor, meta: { title: 'resources.edit' } }],
    { 'zh-CN': {} },
    {},
  )
  const unload = () => window.dispatchEvent(new Event('beforeunload', { cancelable: true }))
  app.mount(document.createElement('div'))
  try {
    await runtime.router.isReady()
    expect(unload()).toBe(false)
    expect(hasLeaveWarning()).toBe(true)
    await runtime.router.push('/?sort=asc')
    expect(question.value).toBeUndefined()
    const update = runtime.router.push('/?school=east')
    await vi.waitFor(() => expect(question.value?.message).toBe('discard?'))
    answerConfirm(false)
    await update
    expect(runtime.router.currentRoute.value.query.school).toBeUndefined()
    dirty = false
    expect(unload()).toBe(true)
    await runtime.router.push('/?school=west')
    expect(runtime.scope().school).toBe('west')
    dirty = true
  } finally {
    app.unmount()
    history.replaceState({}, '', '/')
  }
  expect(hasLeaveWarning()).toBe(false)
  expect(unload()).toBe(true)
})
