import { HttpError, type components } from '@stuhelper/client-core'
import {
  useRuntime,
  useScopedMutation,
  useScopedPages,
  useScopedQuery,
} from '@stuhelper/vue-core'

type Schema = components['schemas']

export type OAuthApp = Schema['OAuthApp']
export type OAuthAppPage = Schema['OAuthAppPage']
export type CreateOAuthAppBody = Schema['CreateOAuthAppBody']
export type UpdateOAuthAppBody = Schema['UpdateOAuthAppBody']
export type AuthorizedGrant = Schema['AuthorizedGrant']
export type AuthorizePreview = Schema['AuthorizePreview']
export type AuthorizeDecisionBody = Schema['AuthorizeDecisionBody']
export type AuthorizeDecisionResult = Schema['AuthorizeDecisionResult']
export type OAuthWebhook = Schema['OAuthWebhook']
export type CreateWebhookBody = Schema['CreateWebhookBody']
export type UpdateWebhookBody = Schema['UpdateWebhookBody']
export type WebhookDelivery = Schema['WebhookDelivery']
export type WebhookDeliveryPage = Schema['WebhookDeliveryPage']

export const oauthScopes = ['profile:read', 'catalog:read', 'groups:read', 'offline_access'] as const
export const oauthGrantTypes = ['authorization_code', 'refresh_token', 'client_credentials'] as const
export const webhookEvents = [
  'webhook.test',
  'oauth.grant.revoked',
  'open_platform.app.approved',
  'open_platform.app.suspended',
] as const

export interface AuthorizeQueryParams {
  client_id: string
  redirect_uri: string
  response_type: 'code'
  scope: string
  state: string
  code_challenge: string
  code_challenge_method: 'S256'
}

const ipv4LoopbackPattern = /^127\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/
const rawAuthorityPattern = /^([a-z][a-z0-9+.-]*):\/\/([^/?#]+)/i

function isValidPort(port: string, hasPort: boolean): boolean {
  if (!hasPort) return true
  if (!/^[1-9]\d{0,4}$/.test(port)) return false
  const n = Number(port)
  return n >= 1 && n <= 65535
}

function splitRawAuthority(
  authority: string,
): { host: string; port: string; hasPort: boolean } | null {
  if (!authority || authority.includes('@')) return null
  if (authority.startsWith('[')) {
    const end = authority.indexOf(']')
    if (end < 0) return null
    const host = authority.slice(0, end + 1)
    const rest = authority.slice(end + 1)
    if (rest === '') return { host, port: '', hasPort: false }
    if (!rest.startsWith(':')) return null
    return { host, port: rest.slice(1), hasPort: true }
  }
  const colon = authority.lastIndexOf(':')
  if (colon < 0) return { host: authority, port: '', hasPort: false }
  return { host: authority.slice(0, colon), port: authority.slice(colon + 1), hasPort: true }
}

function isLoopbackHostname(host: string): boolean {
  const lower = host.toLowerCase()
  if (lower === 'localhost' || lower === '[::1]') return true
  const m = ipv4LoopbackPattern.exec(lower)
  if (!m) return false
  return m.slice(1).every((part) => {
    if (part.length > 1 && part.startsWith('0')) return false
    const n = Number(part)
    return n >= 0 && n <= 255
  })
}

export function isSafeOAuthRedirect(raw: string): boolean {
  const match = rawAuthorityPattern.exec(raw)
  if (!match) return false
  const scheme = match[1].toLowerCase()
  const rawAuth = splitRawAuthority(match[2])
  if (!rawAuth || !rawAuth.host || !isValidPort(rawAuth.port, rawAuth.hasPort)) return false
  try {
    const u = new URL(raw)
    if (!u.hostname || u.username || u.password || u.hash) return false
    if (scheme === 'https' && u.protocol === 'https:') return true
    if (scheme === 'http' && u.protocol === 'http:') {
      // Validate raw un-normalized host so shorthand IPv4 (127.1) and IPv4-mapped IPv6 ([::ffff:127.0.0.1]) are rejected.
      return isLoopbackHostname(rawAuth.host)
    }
    return false
  } catch {
    return false
  }
}

function useInvalidateOpenPlatform() {
  const { client, sessionEpoch } = useRuntime()
  return async () => {
    const epoch = sessionEpoch.value
    await Promise.all([
      client.invalidateQueries({ queryKey: ['openplatform-my-apps', epoch] }),
      client.invalidateQueries({ queryKey: ['openplatform-my-grants', epoch] }),
      client.invalidateQueries({ queryKey: ['openplatform-webhooks', epoch] }),
      client.invalidateQueries({ queryKey: ['openplatform-deliveries', epoch] }),
    ])
  }
}

export function useMyDeveloperApps() {
  return useScopedPages<OAuthAppPage>({
    name: 'openplatform-my-apps',
    args: () => [],
    load: async (api, cursor) =>
      (
        await api().GET('/api/v1/me/developer-apps', {
          params: { query: { cursor, limit: 20 } },
        })
      ).data!,
  })
}

export function useCreateDeveloperApp() {
  const invalidate = useInvalidateOpenPlatform()
  return useScopedMutation<CreateOAuthAppBody, OAuthApp>(async (http, body, key) => {
    const { data } = await http.api().POST('/api/v1/me/developer-apps', {
      params: { header: { 'Idempotency-Key': key } },
      body,
    })
    await invalidate()
    return data!
  })
}

export function useUpdateDeveloperApp() {
  const invalidate = useInvalidateOpenPlatform()
  return useScopedMutation<{ id: string; body: UpdateOAuthAppBody }, OAuthApp>(
    async (http, { id, body }, key) => {
      const { data } = await http.api().PATCH('/api/v1/me/developer-apps/{id}', {
        params: { path: { id }, header: { 'Idempotency-Key': key } },
        body,
      })
      await invalidate()
      return data!
    },
  )
}

export function useRotateDeveloperAppSecret() {
  const invalidate = useInvalidateOpenPlatform()
  return useScopedMutation<string, OAuthApp>(async (http, id, key) => {
    const { data } = await http.api().POST('/api/v1/me/developer-apps/{id}/rotate-secret', {
      params: { path: { id }, header: { 'Idempotency-Key': key } },
    })
    await invalidate()
    return data!
  })
}

export function useRevokeDeveloperApp() {
  const invalidate = useInvalidateOpenPlatform()
  return useScopedMutation<string, void>(async (http, id) => {
    try {
      await http.api().DELETE('/api/v1/me/developer-apps/{id}', {
        params: { path: { id } },
      })
    } catch (error) {
      if (!(error instanceof HttpError && error.status === 404)) throw error
    } finally {
      await invalidate()
    }
  })
}

export function useMyOAuthGrants() {
  return useScopedQuery(
    'openplatform-my-grants',
    async (api) => (await api().GET('/api/v1/me/oauth-grants')).data!,
  )
}

export function useRevokeMyOAuthGrant() {
  const invalidate = useInvalidateOpenPlatform()
  return useScopedMutation<{ appId: string; grantId: string }, void>(
    async (http, { appId, grantId }, key) => {
      try {
        await http.api().DELETE('/api/v1/me/oauth-grants/{id}', {
          params: {
            path: { id: appId },
            query: { grant_id: grantId },
            header: { 'Idempotency-Key': key },
          },
        })
      } catch (error) {
        if (!(error instanceof HttpError && error.status === 404)) throw error
      } finally {
        await invalidate()
      }
    },
  )
}

export function useAppWebhooks(appId: () => string) {
  return useScopedQuery(
    'openplatform-webhooks',
    async (api) => {
      const id = appId()
      if (!id) return [] as OAuthWebhook[]
      return (
        await api().GET('/api/v1/me/developer-apps/{id}/webhooks', {
          params: { path: { id } },
        })
      ).data!
    },
    () => appId() || null,
  )
}

export function useCreateAppWebhook() {
  const invalidate = useInvalidateOpenPlatform()
  return useScopedMutation<{ appId: string; body: CreateWebhookBody }, OAuthWebhook>(
    async (http, { appId, body }, key) => {
      const { data } = await http.api().POST('/api/v1/me/developer-apps/{id}/webhooks', {
        params: { path: { id: appId }, header: { 'Idempotency-Key': key } },
        body,
      })
      await invalidate()
      return data!
    },
  )
}

export function useUpdateAppWebhook() {
  const invalidate = useInvalidateOpenPlatform()
  return useScopedMutation<
    { appId: string; webhookId: string; body: UpdateWebhookBody },
    OAuthWebhook
  >(async (http, { appId, webhookId, body }, key) => {
    const { data } = await http.api().PATCH('/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}', {
      params: { path: { id: appId, webhook_id: webhookId }, header: { 'Idempotency-Key': key } },
      body,
    })
    await invalidate()
    return data!
  })
}

export function useRotateAppWebhookSecret() {
  const invalidate = useInvalidateOpenPlatform()
  return useScopedMutation<{ appId: string; webhookId: string }, OAuthWebhook>(
    async (http, { appId, webhookId }, key) => {
      const { data } = await http
        .api()
        .POST('/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}/rotate-secret', {
          params: { path: { id: appId, webhook_id: webhookId }, header: { 'Idempotency-Key': key } },
        })
      await invalidate()
      return data!
    },
  )
}

export function useDeleteAppWebhook() {
  const invalidate = useInvalidateOpenPlatform()
  return useScopedMutation<{ appId: string; webhookId: string }, void>(
    async (http, { appId, webhookId }) => {
      try {
        await http.api().DELETE('/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}', {
          params: { path: { id: appId, webhook_id: webhookId } },
        })
      } catch (error) {
        if (!(error instanceof HttpError && error.status === 404)) throw error
      } finally {
        await invalidate()
      }
    },
  )
}

export function useTestAppWebhook() {
  const invalidate = useInvalidateOpenPlatform()
  return useScopedMutation<{ appId: string; webhookId: string }, WebhookDelivery>(
    async (http, { appId, webhookId }, key) => {
      const { data } = await http
        .api()
        .POST('/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}/test', {
          params: { path: { id: appId, webhook_id: webhookId }, header: { 'Idempotency-Key': key } },
        })
      await invalidate()
      return data!
    },
  )
}

export function useAppWebhookDeliveries(appId: () => string, webhookId: () => string) {
  return useScopedPages<WebhookDeliveryPage>({
    name: 'openplatform-deliveries',
    enabled: () => Boolean(appId() && webhookId()),
    args: () => [appId(), webhookId()],
    load: async (api, cursor) =>
      (
        await api().GET('/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}/deliveries', {
          params: { path: { id: appId(), webhook_id: webhookId() }, query: { cursor, limit: 20 } },
        })
      ).data!,
  })
}

export function useOAuthAuthorizePreview(params: () => AuthorizeQueryParams | null) {
  return useScopedQuery(
    'openplatform-authorize-preview',
    async (api) => {
      const q = params()
      if (!q) return null
      return (
        await api().GET('/api/v1/oauth/authorize/preview', {
          params: { query: q },
        })
      ).data!
    },
    () => {
      const q = params()
      return q ? JSON.stringify(q) : null
    },
  )
}

export function useDecideOAuthAuthorize() {
  return useScopedMutation<AuthorizeDecisionBody, AuthorizeDecisionResult>(
    async (http, body) =>
      (await http.api().POST('/api/v1/oauth/authorize', { body })).data!,
  )
}
