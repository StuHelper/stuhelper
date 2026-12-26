import { screen } from '../../runtime/page'
import { api } from '../../runtime/http'
import type { Schema } from '../../runtime/session'
Page(
  screen('grants', (v) => {
    let grants: Schema['AuthorizedGrant'][] = []
    async function load() {
      grants = (await api().GET('/api/v1/me/oauth-grants')).data ?? []
      v.set({ grants })
    }
    async function revoke(id: string, scopes?: string[]) {
      const grant = grants.find((g) => g.grant_id === id)
      if (
        !grant ||
        (scopes && (grant.scopes.length < 2 || !scopes[0] || !grant.scopes.includes(scopes[0])))
      )
        return
      await api().DELETE('/api/v1/me/oauth-grants/{id}', {
        params: { path: { id: grant.app_id }, query: { grant_id: grant.grant_id, scopes } },
      })
      v.done(
        scopes ? 'openPlatform.authorizedApps.scopeRevoked' : 'openPlatform.authorizedApps.revoked',
      )
      await load()
    }
    return {
      load,
      conflict: load,
      full: ({ id }) => revoke(id),
      partial: ({ id, scope }) => revoke(id, [scope]),
    }
  }),
)
