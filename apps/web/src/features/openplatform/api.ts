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

export const oauthScopes = [
  'profile:read',
  'catalog:read',
  'public_reviews:read',
  'groups:read',
  'schedule:read',
  'offline_access',
] as const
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

export function isSafeOAuthRedirect(raw: string, clientType?: OAuthApp['client_type']): boolean {
  try {
    const u = new URL(raw)
    if (!u.hostname || u.username || u.password || u.hash) return false
    if (u.protocol === 'https:') return true
    if (clientType === 'confidential' || u.protocol !== 'http:') return false
    return (
      u.hostname === 'localhost' ||
      u.hostname === '[::1]' ||
      /^127\.(\d{1,3}\.){2}\d{1,3}$/.test(u.hostname)
    )
  } catch {
    return false
  }
}

type OpenPlatformQueryKey =
  | 'openplatform-my-apps'
  | 'openplatform-my-grants'
  | 'openplatform-webhooks'
  | 'openplatform-deliveries'

function useInvalidateKeys(keys: readonly OpenPlatformQueryKey[]) {
  const { client, sessionEpoch } = useRuntime()
  return async () => {
    const epoch = sessionEpoch.value
    await Promise.all(keys.map((k) => client.invalidateQueries({ queryKey: [k, epoch] })))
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

export type SaveDeveloperAppInput =
  | { kind: 'create'; body: CreateOAuthAppBody }
  | { kind: 'update'; id: string; body: UpdateOAuthAppBody }

export function useSaveDeveloperApp() {
  const invalidate = useInvalidateKeys(['openplatform-my-apps', 'openplatform-my-grants'])
  return useScopedMutation<SaveDeveloperAppInput, OAuthApp>(async (http, input, key) => {
    const data =
      input.kind === 'create'
        ? (
            await http.api().POST('/api/v1/me/developer-apps', {
              params: { header: { 'Idempotency-Key': key } },
              body: input.body,
            })
          ).data!
        : (
            await http.api().PATCH('/api/v1/me/developer-apps/{id}', {
              params: { path: { id: input.id }, header: { 'Idempotency-Key': key } },
              body: input.body,
            })
          ).data!
    await invalidate()
    return data
  })
}

export type AppActionInput = { kind: 'rotate'; id: string } | { kind: 'revoke'; id: string }
export type AppActionResult =
  | { kind: 'rotate'; app: OAuthApp }
  | { kind: 'revoke'; id: string }

export function useAppAction() {
  const invalidate = useInvalidateKeys([
    'openplatform-my-apps',
    'openplatform-my-grants',
    'openplatform-webhooks',
  ])
  return useScopedMutation<AppActionInput, AppActionResult>(async (http, input, key) => {
    if (input.kind === 'rotate') {
      const { data } = await http.api().POST('/api/v1/me/developer-apps/{id}/rotate-secret', {
        params: { path: { id: input.id }, header: { 'Idempotency-Key': key } },
      })
      await invalidate()
      return { kind: 'rotate', app: data! }
    }
    try {
      await http.api().DELETE('/api/v1/me/developer-apps/{id}', {
        params: { path: { id: input.id } },
      })
    } catch (error) {
      if (!(error instanceof HttpError && error.status === 404)) throw error
    } finally {
      await invalidate()
    }
    return { kind: 'revoke', id: input.id }
  })
}

export function useMyOAuthGrants() {
  return useScopedQuery(
    'openplatform-my-grants',
    async (api) => (await api().GET('/api/v1/me/oauth-grants')).data!,
  )
}

export function useRevokeMyOAuthGrant() {
  const invalidate = useInvalidateKeys(['openplatform-my-grants'])
  return useScopedMutation<{ appId: string; grantId: string; scope?: string }, void>(
    async (http, { appId, grantId, scope }) => {
      try {
        await http.api().DELETE('/api/v1/me/oauth-grants/{id}', {
          params: { path: { id: appId }, query: { grant_id: grantId, scopes: scope ? [scope] : undefined } },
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

export type WebhookActionInput =
  | { kind: 'create'; appId: string; body: CreateWebhookBody }
  | { kind: 'toggle'; appId: string; webhookId: string; body: UpdateWebhookBody }
  | { kind: 'rotate'; appId: string; webhookId: string }
  | { kind: 'test'; appId: string; webhookId: string }
  | { kind: 'delete'; appId: string; webhookId: string }

export type WebhookActionResult =
  | { kind: 'create'; webhook: OAuthWebhook }
  | { kind: 'toggle'; webhook: OAuthWebhook }
  | { kind: 'rotate'; webhook: OAuthWebhook }
  | { kind: 'test'; webhookId: string; delivery: WebhookDelivery }
  | { kind: 'delete'; webhookId: string }

export function useWebhookAction() {
  const invalidateWebhooks = useInvalidateKeys(['openplatform-webhooks'])
  const invalidate = useInvalidateKeys(['openplatform-webhooks', 'openplatform-deliveries'])
  return useScopedMutation<WebhookActionInput, WebhookActionResult>(async (http, input, key) => {
    switch (input.kind) {
      case 'create': {
        const { data } = await http.api().POST('/api/v1/me/developer-apps/{id}/webhooks', {
          params: { path: { id: input.appId }, header: { 'Idempotency-Key': key } },
          body: input.body,
        })
        await invalidate()
        return { kind: 'create', webhook: data! }
      }
      case 'toggle': {
        const { data } = await http
          .api()
          .PATCH('/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}', {
            params: {
              path: { id: input.appId, webhook_id: input.webhookId },
              header: { 'Idempotency-Key': key },
            },
            body: input.body,
          })
        await invalidate()
        return { kind: 'toggle', webhook: data! }
      }
      case 'rotate': {
        const { data } = await http
          .api()
          .POST('/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}/rotate-secret', {
            params: {
              path: { id: input.appId, webhook_id: input.webhookId },
              header: { 'Idempotency-Key': key },
            },
          })
        await invalidate()
        return { kind: 'rotate', webhook: data! }
      }
      case 'test': {
        const { data } = await http
          .api()
          .POST('/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}/test', {
            params: {
              path: { id: input.appId, webhook_id: input.webhookId },
              header: { 'Idempotency-Key': key },
            },
          })
        await invalidate()
        return { kind: 'test', webhookId: input.webhookId, delivery: data! }
      }
      case 'delete': {
        try {
          await http.api().DELETE('/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}', {
            params: { path: { id: input.appId, webhook_id: input.webhookId } },
          })
        } catch (error) {
          if (!(error instanceof HttpError && error.status === 404)) throw error
        } finally {
          await invalidateWebhooks()
        }
        return { kind: 'delete', webhookId: input.webhookId }
      }
    }
  })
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
    async (http, body) => (await http.api().POST('/api/v1/oauth/authorize', { body })).data!,
  )
}
