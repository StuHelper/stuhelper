import { t } from '../../runtime/i18n'
import { options, screen } from '../../runtime/page'
import type { Schema } from '../../runtime/session'
import {
  canWrite,
  displayTime,
  privateApi,
  removeIfPresent,
  uncertain,
  webURL,
  writes,
} from './open-platform'
import {
  appFields,
  checks,
  events,
  grantTypes,
  scopes,
  selected,
  transitions,
} from './open-platform-forms'
import { deliveries } from './open-platform-deliveries'

type App = Omit<Schema['OAuthApp'], 'client_secret'>
type Hook = Omit<Schema['OAuthWebhook'], 'signing_secret'>
type Notice = Schema['DeletionNotice']
type Mode = 'apps' | 'app' | 'hooks' | 'hook' | 'notices' | 'deliveries' | 'secret'

function appRow({
  id,
  name,
  description,
  state,
  decision_reason,
  client_type,
  client_id,
  allowed_scopes,
  secret_prefix,
}: App) {
  return {
    id,
    name,
    description,
    state,
    client_type,
    client_id,
    allowed_scopes,
    secret_prefix,
    reason: decision_reason
      ? t('openPlatform.developers.decisionReason', { reason: decision_reason })
      : '',
  }
}
function noticeRow(row: Notice) {
  return {
    ...row,
    next: transitions(row.acknowledgement),
    created: displayTime(row.created_at),
    acknowledged: displayTime(row.acknowledged_at),
  }
}

Page(
  screen('developerApps', (v) => {
    const { signal } = v
    const write = writes(v)
    const feed = deliveries(v)
    const apps = new Map<string, App>()
    const notices = new Map<string, Notice>()
    let mode: Mode = 'apps'
    let cursor: string | undefined
    let target: App | undefined
    let hooks: Hook[] = []
    let editing: Hook | undefined
    let available = scopes
    let secret = ''
    let secretLabel = '', replay = ''
    function forgetSecret() {
      secret = secretLabel = replay = ''
    }
    signal.addEventListener('abort', forgetSecret)

    function enter(next: Mode) {
      feed.close()
      forgetSecret()
      editing = undefined
      mode = next
      cursor = undefined
      for (const key of Object.keys(v.form)) delete v.form[key]
      v.clearFlags()
      v.set({
        mode,
        items: [],
        more: false,
        app: target ? { name: target.name, state: target.state } : null,
        editing: false,
        secret: '',
        replay: '',
        label: '',
        pollError: false,
      })
      if (v.scroll.readPosition()) v.scroll.restorePosition(0)
    }

    async function listApps() {
      const { data } = await privateApi().GET('/api/v1/me/developer-apps', {
        params: { query: { cursor, limit: 20 } },
        signal,
      })
      signal.throwIfAborted()
      for (const item of data!.items) {
        delete item.client_secret
        apps.set(item.id, item)
      }
      cursor = data!.next_cursor
      project()
    }
    function home() {
      target = undefined
      hooks = []
      notices.clear()
      apps.clear()
      enter('apps')
      return listApps()
    }

    function showSecret(label: string, value: string | undefined, hint: string) {
      enter('secret')
      secret = value || ''
      secretLabel = label
      replay = secret ? '' : hint
      project()
    }
    function appSecret(app: Schema['OAuthApp']) {
      if (app.client_type !== 'confidential') return home()
      showSecret(
        app.name + ' (' + app.client_id + ')',
        app.client_secret,
        'openPlatform.developers.secretReplayHint',
      )
    }
    function hookSecret(hook: Schema['OAuthWebhook']) {
      showSecret(hook.url, hook.signing_secret, 'openPlatform.webhooks.secretReplayHint')
    }

    function appForm(app?: App) {
      if (!canWrite() || app?.state === 'revoked') return
      target = app
      enter('app')
      available = [...new Set([...scopes, ...(app?.allowed_scopes ?? [])])]
      v.fill(
        {
          name: app?.name ?? '',
          description: app?.description ?? '',
          homepage: app?.homepage_url ?? '',
          clientType: app?.client_type ?? 'confidential',
          redirects: app?.redirect_uris.join('\n') ?? '',
        },
        {
          ...checks(available, app?.allowed_scopes ?? ['profile:read', 'catalog:read']),
          ...checks(grantTypes, app?.grant_types ?? ['authorization_code', 'refresh_token']),
        },
      )
      project()
    }
    function saveApp() {
      if (mode !== 'app' || !canWrite() || write.locked()) return
      const app = target
      const client_type = app?.client_type ?? v.form.clientType
      if (client_type !== 'public' && client_type !== 'confidential') return v.done('error.invalid')
      const fields = appFields(v, available, client_type)
      if (!fields) return v.done('error.invalid')
      if (app) {
        const body = { ...fields, expected_revision: app.revision }
        return write.run(
          (key) => privateApi().PATCH('/api/v1/me/developer-apps/{id}', { params: { path: { id: app.id }, ...key }, body, signal }),
          () => {
            v.done('openPlatform.developers.saved')
            return home()
          },
        )
      }
      const body: Schema['CreateOAuthAppBody'] = {
        ...fields,
        client_type,
        description: fields.description || undefined,
        homepage_url: fields.homepage_url || undefined,
      }
      return write.run(
        (params) => privateApi().POST('/api/v1/me/developer-apps', { params, body, signal }),
        ({ data }) => {
          v.done('openPlatform.developers.created')
          return appSecret(data!)
        },
      )
    }

    async function loadHooks() {
      if (!target || target.state === 'revoked') return
      const id = target.id
      hooks = []
      enter('hooks')
      const { data } = await privateApi().GET('/api/v1/me/developer-apps/{id}/webhooks', {
        params: { path: { id } },
        signal,
      })
      signal.throwIfAborted()
      hooks = (data ?? [])
        .filter((row) => row.app_id === id)
        .map((row) => {
          delete row.signing_secret
          return row
        })
      v.set({ items: hooks })
    }
    function currentHook(id: string) {
      if (mode === 'hooks' && !write.locked() && target && target.state !== 'revoked')
        return hooks.find((h) => h.id === id && h.app_id === target!.id)
    }
    function hookForm(hook?: Hook) {
      if (!canWrite() || !target) return
      enter('hook')
      editing = hook
      v.fill(
        { url: hook?.url ?? '', description: hook?.description ?? '' },
        checks(events, hook?.events ?? ['webhook.test', 'oauth.grant.revoked']),
      )
      project()
    }
    function updateHook(
      hook: Hook,
      fields: Omit<Schema['UpdateWebhookBody'], 'expected_revision'>,
    ) {
      const path = { id: hook.app_id, webhook_id: hook.id }
      const body = { ...fields, expected_revision: hook.revision }
      return write.run(
        (key) =>
          privateApi().PATCH('/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}', {
            params: { path, ...key },
            body,
            signal,
          }),
        () => {
          v.done('openPlatform.webhooks.saved')
          return loadHooks()
        },
      )
    }
    function saveHook() {
      if (mode !== 'hook' || !target || !canWrite() || write.locked()) return
      const description = v.form.description.trim()
      const subscribed = selected(v, events)
      if (!subscribed.length || description.length > 200) return v.done('error.invalid')
      if (editing) return updateHook(editing, { description, events: subscribed })
      const url = v.form.url.trim()
      const parsed = webURL(url)
      if (url.length < 10 || url.length > 512 || !parsed || parsed.port)
        return v.done('error.invalid')
      const path = { id: target.id }
      const body = { url, events: subscribed, description: description || undefined }
      return write.run(
        (key) =>
          privateApi().POST('/api/v1/me/developer-apps/{id}/webhooks', { params: { path, ...key }, body, signal }),
        ({ data }) => {
          v.done('openPlatform.webhooks.created')
          hookSecret(data!)
        },
      )
    }
    function openDeliveries(hook: Hook) {
      enter('deliveries')
      v.set({ label: hook.url })
      return feed.open(hook.app_id, hook.id)
    }

    async function listNotices() {
      const id = target!.id
      const { data } = await privateApi().GET('/api/v1/me/developer-apps/{id}/notices', {
        params: { path: { id }, query: { cursor, limit: 20 } },
        signal,
      })
      signal.throwIfAborted()
      for (const row of data!.items) {
        if (row.app_id === id) notices.set(row.id, row)
      }
      cursor = data!.next_cursor
      project()
    }
    function loadNotices() {
      notices.clear()
      enter('notices')
      return listNotices()
    }
    async function ack({ id, next }: Record<string, string>) {
      const row = notices.get(id)
      if (mode !== 'notices' || target?.client_type !== 'public' || row?.app_id !== target.id)
        return
      const acknowledgement = transitions(row.acknowledgement).find((value) => value === next)
      const ack_note = v.form[id]?.trim()
      if (!acknowledgement || (ack_note && ack_note.length > 500)) return
      try {
        const { data } = await privateApi().POST(
          '/api/v1/me/developer-apps/{id}/notices/{notice_id}/acknowledge',
          {
            params: { path: { id: target.id, notice_id: id } },
            body: { acknowledgement, ack_note: ack_note || undefined },
            signal,
          },
        )
        signal.throwIfAborted()
        if (data?.id !== id || data.app_id !== target.id) return loadNotices()
        notices.set(id, data)
        v.fill({ [id]: '' })
        project()
        v.done('openPlatform.notices.' + acknowledgement)
      } catch (error) {
        // Receipts have no replay key. Re-read the server's state before allowing another transition.
        if (!signal.aborted && uncertain(error)) await loadNotices()
        throw error
      }
    }

    function project() {
      if (mode === 'apps') v.set({ items: [...apps.values()].map(appRow), more: !!cursor })
      if (mode === 'app')
        v.set({ editing: !!target, available, grantTypes, types: options('openPlatform.clientTypes.', ['confidential', 'public']) })
      if (mode === 'hook') v.set({ editing: !!editing, events })
      if (mode === 'secret') v.set({ label: secretLabel, replay, secret: '' })
      if (mode === 'notices') v.set({ items: [...notices.values()].map(noticeRow), more: !!cursor })
      if (mode === 'deliveries') feed.project()
    }
    function load(more = false) {
      if (write.locked()) return write.retryWrite()
      // Form and one-time secret views have no GET. Rebuild them from the
      // current draft, keeping a revealed secret masked on retry.
      if (mode === 'app' || mode === 'hook' || mode === 'secret') {
        v.fill()
        return project()
      }
      if (mode === 'deliveries') return feed.load(more)
      if (more && !cursor) return
      if (mode === 'notices') return more ? listNotices() : loadNotices()
      if (mode === 'hooks') return loadHooks()
      if (mode === 'apps') return more ? listApps() : home()
    }
    function application(id: string) {
      return mode === 'apps' && !write.locked() ? apps.get(id) : undefined
    }
    return {
      load: () => load(),
      more: () => load(true),
      project,
      async conflict() {
        if (mode === 'notices') return loadNotices()
        if (mode === 'hook' && target) return loadHooks()
        await home()
      },
      retryWrite: write.retryWrite,
      discard() {
        write.clear()
        return home()
      },
      back() {
        if (write.locked()) return
        return mode === 'deliveries' || mode === 'hook' ? loadHooks() : home()
      },
      createApp() {
        if (mode === 'apps' && !write.locked()) appForm()
      },
      editApp({ id }) {
        const app = application(id)
        if (app) appForm(app)
      },
      changeType() {
        if (mode === 'app' && !target && v.form.clientType === 'public')
          v.fill({}, { client_credentials: false })
      },
      saveApp,
      rotateApp({ id }) {
        const app = application(id)
        if (!canWrite() || app?.client_type !== 'confidential' || app.state === 'revoked') return
        const path = { id }
        return write.run(
          (key) =>
            privateApi().POST('/api/v1/me/developer-apps/{id}/rotate-secret', { params: { path, ...key }, signal }),
          ({ data }) => {
            v.done('openPlatform.developers.secretRotated')
            return appSecret(data!)
          },
        )
      },
      revokeApp({ id }) {
        const app = application(id)
        if (!app || app.state === 'revoked') return
        return write.run(
          () =>
            removeIfPresent(
              privateApi().DELETE('/api/v1/me/developer-apps/{id}', {
                params: { path: { id } },
                signal,
              }),
            ),
          () => {
            v.done('openPlatform.developers.revoked')
            return home()
          },
        )
      },
      notices({ id }) {
        const app = application(id)
        if (app?.client_type !== 'public') return
        target = app
        return loadNotices()
      },
      ack,
      hooks({ id }) {
        const app = application(id)
        if (!app || app.state === 'revoked') return
        target = app
        return loadHooks()
      },
      createHook() {
        if (mode === 'hooks' && !write.locked()) hookForm()
      },
      editHook({ id }) {
        const hook = currentHook(id)
        if (hook) hookForm(hook)
      },
      saveHook,
      toggleHook({ id }) {
        const hook = currentHook(id)
        if (hook && canWrite()) return updateHook(hook, { enabled: !hook.enabled })
      },
      rotateHook({ id }) {
        const hook = currentHook(id)
        if (!canWrite() || !hook) return
        const path = { id: hook.app_id, webhook_id: hook.id }
        return write.run(
          (key) =>
            privateApi().POST(
              '/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}/rotate-secret',
              { params: { path, ...key }, signal },
            ),
          ({ data }) => {
            v.done('openPlatform.webhooks.secretRotated')
            hookSecret(data!)
          },
        )
      },
      deleteHook({ id }) {
        const hook = currentHook(id)
        if (!hook) return
        const params = { path: { id: hook.app_id, webhook_id: hook.id } }
        return write.run(
          () =>
            removeIfPresent(
              privateApi().DELETE('/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}', {
                params,
                signal,
              }),
            ),
          () => {
            v.done('openPlatform.webhooks.deleted')
            return loadHooks()
          },
        )
      },
      testHook({ id }) {
        const hook = currentHook(id)
        if (!canWrite() || !hook?.enabled || target?.state !== 'active') return
        const path = { id: hook.app_id, webhook_id: hook.id }
        return write.run(
          (key) =>
            privateApi().POST('/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}/test', {
              params: { path, ...key },
              signal,
            }),
          () => {
            v.done('openPlatform.webhooks.testQueued')
            return openDeliveries(hook)
          },
        )
      },
      deliveries({ id }) {
        const hook = currentHook(id)
        if (hook) return openDeliveries(hook)
      },
      reveal() {
        if (mode === 'secret' && secret && canWrite()) v.set({ secret })
      },
      async copy() {
        if (mode !== 'secret' || !secret || !canWrite()) return
        try {
          await wx.setClipboardData({ data: secret })
          v.done('openPlatform.common.copied')
        } catch {
          if (!signal.aborted) v.done('openPlatform.common.copyFailed')
        }
      },
      dismiss() {
        if (mode === 'secret') return target ? loadHooks() : home()
      },
    }
  }),
)
