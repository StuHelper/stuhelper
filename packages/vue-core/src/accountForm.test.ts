// @vitest-environment jsdom
import { defineComponent, h, nextTick, shallowRef } from 'vue'
import { expect, it, vi } from 'vitest'
import { HttpError } from '@stuhelper/client-core'
import { AccountForm, createShell } from './index'

function mountForm(wrapped = false) {
  const error = shallowRef<unknown>()
  const login = vi.fn()
  const Input = defineComponent({
    inheritAttrs: false,
    setup(_, { attrs }) { return () => h('span', h('input', attrs)) },
  })
  const Page = defineComponent(() => () => h(AccountForm, {
    busy: false,
    error: error.value,
    inputComponent: wrapped ? Input : undefined,
    onLogin: login,
    onClearError: () => { error.value = undefined },
  }))
  const app = createShell(Page, [{ path: '/', component: Page, meta: { title: 'auth.login' } }], {
    'zh-CN': {
      'auth.username': 'Username', 'auth.password': 'Password',
      'auth.login': 'Log in', 'auth.invalidCredentials': 'Check your username or password and retry',
      'common.showPassword': 'Show password', 'common.hidePassword': 'Hide password',
      'error.internal': 'Unavailable',
    },
  }, {})
  const host = document.body.appendChild(document.createElement('div'))
  app.mount(host)
  const input = (name: string) => host.querySelector<HTMLInputElement>('input[name=' + name + ']')!
  const update = (target: HTMLInputElement, value: string) => {
    target.value = value
    target.dispatchEvent(new Event('input', { bubbles: true }))
  }
  return {
    host, error, login, update, username: input('username'), password: input('password'),
    toggle: host.querySelector<HTMLButtonElement>('button[type=button]')!,
    submit: host.querySelector<HTMLButtonElement>('button[type=submit]')!,
    close() { app.unmount(); host.remove() },
  }
}

it.each([false, true])('toggles password safely and focuses only a failed local login (wrapped %s)', async wrapped => {
  const form = mountForm(wrapped)
  try {
    const { password, username, toggle, submit } = form
    form.update(username, 'demo')
    form.update(password, 'example')
    await nextTick()
    expect(password.type).toBe('password')
    expect(toggle.getAttribute('aria-controls')).toBe(password.id)
    expect(toggle.getAttribute('aria-pressed')).toBe('false')
    expect(toggle.getAttribute('aria-label')).toBe('Show password')
    toggle.click()
    await nextTick()
    expect(form.login).not.toHaveBeenCalled()
    expect(password.type).toBe('text')
    expect(password.value).toBe('example')
    expect(toggle.getAttribute('aria-pressed')).toBe('true')
    expect(toggle.getAttribute('aria-label')).toBe('Hide password')
    submit.focus()
    submit.click()
    await nextTick()
    expect(form.login).toHaveBeenCalledWith({ username: 'demo', password: 'example' })
    expect(password.type).toBe('password')
    expect(password.value).toBe('')
    form.error.value = new HttpError(401, 'unauthorized')
    await nextTick()
    expect(document.activeElement).toBe(password)
    expect(username.value).toBe('demo')
    expect(password.getAttribute('aria-invalid')).toBe('true')
    const alert = form.host.querySelector('[role=alert]')!
    expect(password.getAttribute('aria-describedby')).toBe(alert.id)
    expect(alert.textContent).toContain('retry')
    form.update(password, 'changed')
    await nextTick()
    expect(password.hasAttribute('aria-describedby')).toBe(false)
    expect(form.host.querySelector('[role=alert]')).toBeNull()
  } finally { form.close() }
})

it('does not steal focus on an unrelated error or a failed service request', async () => {
  const form = mountForm()
  try {
    form.username.focus()
    form.error.value = new HttpError(401, 'unauthorized')
    await nextTick()
    expect(document.activeElement).toBe(form.username)
    form.update(form.username, 'demo')
    form.update(form.password, 'example')
    form.submit.focus()
    form.submit.click()
    form.error.value = new HttpError(500, 'internal')
    await nextTick()
    expect(document.activeElement).toBe(form.submit)
    expect(form.host.querySelector('[role=alert]')?.textContent).toBe('Unavailable')
  } finally { form.close() }
})
