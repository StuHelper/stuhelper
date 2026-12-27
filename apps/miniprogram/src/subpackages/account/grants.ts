import { screen } from '../../runtime/page'
import { api } from '../../runtime/http'
import type { Schema } from '../../runtime/session'
import { displayTime, removeIfPresent, writes } from './open-platform'

type Grant = Schema['AuthorizedGrant']

Page(
  screen('grants', (v) => {
    const { signal } = v
    const write = writes(v)
    let grants: Grant[] = []
    const selected = (grant: Grant) =>
      grant.scopes.filter((scope) => v.flags[grant.grant_id + '_' + scope] === true)
    function project() {
      v.set({
        grants: grants.map((item) => ({
          ...item,
          updated: displayTime(item.updated_at),
          selected: selected(item).length,
        })),
      })
    }
    async function load() {
      if (write.locked()) return
      grants = []
      for (const key of Object.keys(v.flags)) delete v.flags[key]
      v.fill()
      project()
      const { data } = await api().GET('/api/v1/me/oauth-grants', { signal })
      signal.throwIfAborted()
      grants = data ?? []
      project()
    }
    async function revoke(id: string, partial?: { scope?: string }) {
      const grant = grants.find((g) => g.grant_id === id)
      if (!grant?.grant_id || !grant.app_id) return
      let scopes: string[] | undefined
      if (partial) {
        scopes = partial.scope === undefined ? selected(grant) : [partial.scope]
        if (
          !scopes.length ||
          scopes.length >= grant.scopes.length ||
          scopes.some((s) => !s || s.includes(',') || !grant.scopes.includes(s))
        )
          return
      }
      const params = { path: { id: grant.app_id }, query: { grant_id: grant.grant_id, scopes } }
      await write.run(
        () =>
          removeIfPresent(
            api().DELETE('/api/v1/me/oauth-grants/{id}', {
              params,
              signal,
              // The contract requires one comma-separated parameter, never repeated scopes keys.
              querySerializer: { array: { style: 'form', explode: false } },
            }),
          ),
        async () => {
          v.done(
            scopes
              ? 'openPlatform.authorizedApps.scopeRevoked'
              : 'openPlatform.authorizedApps.revoked',
          )
          await load()
        },
      )
    }
    return {
      load,
      project,
      conflict: load,
      full: ({ id }) => revoke(id),
      partial: ({ id, scope }) => revoke(id, { scope }),
      retryWrite: write.retryWrite,
      refresh() {
        write.clear()
        return load()
      },
    }
  }),
)
