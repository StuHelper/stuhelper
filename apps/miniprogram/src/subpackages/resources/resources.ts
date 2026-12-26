import { screen, pagination } from '../../runtime/page'
import { api } from '../../runtime/http'
import { resourceOptions } from './taxonomy'
import { t } from '../../runtime/i18n'
Page(
  screen('resources', (v) => {
    let mine = v.query.mine === '1'
    const list = pagination(v, async (cursor) =>
      mine
        ? (await api().GET('/api/v1/me/resources', { params: { query: { cursor } } })).data!
        : (
            await api().GET('/api/v1/schools/{school}/resources', {
              params: {
                path: { school: v.school },
                query: {
                  category_id: v.form.category || undefined,
                  course_id: v.query.id || undefined,
                  q: v.form.q || undefined,
                  cursor,
                },
              },
            })
          ).data!,
    )
    return {
      async load() {
        v.set({
          mine,
          course: v.query.id || '',
          categories: [
            { label: t('common.all'), value: '' },
            ...(await resourceOptions(v.school)).categories,
          ],
        })
        await list()
      },
      more: () => list(true),
      mine() {
        mine = true
        v.set({ mine })
        return list()
      },
      all() {
        mine = false
        v.set({ mine })
        return list()
      },
    }
  }),
)
