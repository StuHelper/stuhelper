// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import Storage from './Storage.vue'

function mountStorage(
  principal: {
    id: string
    username: string
    display_name: string
    is_super_admin: boolean
    permissions: string[]
    grants: {
      permission: string
      school: string
      campus: string
      module: string
      group_id: string
    }[]
    consent_required: boolean
    closure_effective_at: null
  },
  transport: (request: Request) => Promise<Response>,
) {
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    rt.confirmSession(principal, rt.csrf())
    return () => h(Storage)
  })
  document.cookie = 'stuhelper_csrf=test; Path=/'
  const host = document.createElement('div')
  vi.stubGlobal('fetch', transport)
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'resources.storage' } }],
    admin,
    {},
  )
  app.mount(host)
  return {
    host,
    rt,
    stop: () => {
      app.unmount()
      document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
      vi.unstubAllGlobals()
    },
  }
}

it('enforces reason for delegated storage.manage admin and paginates KEK rewrap', async () => {
  const rewrapBodies: { after?: string; limit?: number; reason?: string }[] = []
  let statusCalls = 0
  const delegated = {
    id: 'mgr-1',
    username: 'storage_mgr',
    display_name: 'Storage Manager',
    is_super_admin: false,
    permissions: ['storage.read', 'storage.manage'],
    grants: [
      {
        permission: 'storage.manage',
        school: '*',
        campus: '*',
        module: '*',
        group_id: '*',
      },
      {
        permission: 'storage.read',
        school: '*',
        campus: '*',
        module: '*',
        group_id: '*',
      },
    ],
    consent_required: false,
    closure_effective_at: null,
  }
  const { host, stop } = mountStorage(delegated, async (req) => {
    if (req.url.endsWith('/api/v1/admin/storage/status')) {
      statusCalls++
      return Response.json({
        driver: 'local',
        healthy: true,
        blobs: 10,
        bytes: 4096,
        encryption_enabled: true,
        active_key_id: '0123456789abcdef',
        restricted_blobs: 3,
        pending_rewrap_blobs: statusCalls === 1 ? 3 : 0,
        managed_replicas_healthy: 2,
        managed_replicas_corrupt: 0,
        managed_replicas_draining: 0,
      })
    }
    if (req.url.endsWith('/api/v1/admin/storage/rewrap-keys')) {
      const body = (await req.json()) as { after?: string; limit?: number; reason?: string }
      rewrapBodies.push(body)
      if (rewrapBodies.length === 1) {
        return Response.json({
          active_key_id: '0123456789abcdef',
          rewrapped: 2,
          remaining: 1,
          next_after: '01999999-9999-7000-8000-000000000002',
          done: false,
        })
      }
      return Response.json({
        active_key_id: '0123456789abcdef',
        rewrapped: 1,
        remaining: 0,
        done: true,
      })
    }
    throw new Error('unexpected ' + req.url)
  })
  try {
    await vi.waitFor(() =>
      expect(host.querySelector('[data-testid="storage-active-key-id"]')?.textContent).toBe(
        '0123456789abcdef',
      ),
    )
    const btn = host.querySelector<HTMLButtonElement>('[data-testid="storage-rewrap-btn"]')!
    expect(btn.disabled).toBe(true)

    const input = host.querySelector<HTMLInputElement>('input[name="reason"]')!
    input.value = 'Rotate to Q4 KEK'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(btn.disabled).toBe(false)

    host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await vi.waitFor(() =>
      expect(host.querySelector('[data-testid="storage-rewrap-result"]')?.textContent).toContain(
        '3',
      ),
    )
    expect(rewrapBodies).toEqual([
      { limit: 100, reason: 'Rotate to Q4 KEK' },
      {
        after: '01999999-9999-7000-8000-000000000002',
        limit: 100,
        reason: 'Rotate to Q4 KEK',
      },
    ])
    expect(statusCalls).toBeGreaterThanOrEqual(2)
  } finally {
    stop()
  }
})

it('shows server error alert when rewrap fails with 503 encryption_unavailable', async () => {
  const superAdmin = {
    id: 'root-1',
    username: 'admin',
    display_name: 'Admin',
    is_super_admin: true,
    permissions: ['storage.read', 'storage.manage'],
    grants: [],
    consent_required: false,
    closure_effective_at: null,
  }
  const { host, stop } = mountStorage(superAdmin, async (req) => {
    if (req.url.endsWith('/api/v1/admin/storage/status')) {
      return Response.json({
        driver: 'local',
        healthy: true,
        blobs: 1,
        bytes: 100,
        encryption_enabled: true,
        active_key_id: 'abcdef0123456789',
        restricted_blobs: 1,
        pending_rewrap_blobs: 1,
        managed_replicas_healthy: 0,
        managed_replicas_corrupt: 0,
        managed_replicas_draining: 0,
      })
    }
    if (req.url.endsWith('/api/v1/admin/storage/rewrap-keys')) {
      return Response.json({ code: 'encryption_unavailable' }, { status: 503 })
    }
    throw new Error('unexpected ' + req.url)
  })
  try {
    await vi.waitFor(() =>
      expect(host.querySelector('[data-testid="storage-rewrap-btn"]')).toBeTruthy(),
    )
    host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await vi.waitFor(() =>
      expect(host.querySelector('.ant-alert-error')?.textContent).toContain(
        admin['zh-CN']['error.encryption_unavailable'],
      ),
    )
  } finally {
    stop()
  }
})
