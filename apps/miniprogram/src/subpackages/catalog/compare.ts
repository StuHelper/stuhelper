import { screen } from '../../runtime/page'
import { api } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import { onClear, session, type Schema } from '../../runtime/session'
import { dimensions, publishedScores, samples, summaryLevels, termLevels } from './ratings'

type Kind = 'course' | 'teacher'
type Entry = { id: string; name: string; short_code: string; detail: string }
// Keep only selected directory entries in memory. Never cache review responses.
type Groups = Record<Kind, Map<string, Entry>>
const selections = new Map<string, Groups>()
onClear((reason) => {
  if (reason === 'background') return
  for (const group of selections.values()) {
    group.course.clear()
    group.teacher.clear()
  }
  selections.clear()
})

function selection(school: string): Groups {
  const key = JSON.stringify([session.principal?.id, session.sessionEpoch, school])
  let group = selections.get(key)
  if (!group) {
    group = { course: new Map(), teacher: new Map() }
    selections.set(key, group)
  }
  return group
}

const initial = () => ({
  form: { q: '' },
  model: {
    items: [],
    rows: [],
    radar: [],
    exact: false,
    selected: {},
    kind: 'course',
    terms: [],
    recent: [],
    choices: [],
    more: false,
  },
})

Page(
  screen('compare', (v) => {
    const { school, signal } = v
    let kind: Kind = v.query.kind === 'teacher' ? 'teacher' : 'course'
    let seed = v.query.id
    // Non-tab pages are rebuilt on return. Consume this navigation only once.
    delete v.query.id
    const groups = selection(school)
    let exact = false
    const selected = () => groups[kind]
    let term = ''
    let results: Schema['ReviewSummary'][] = []
    let choices: Entry[] = []
    let recent: Entry[] = []
    let submitted = ''
    let next = ''

    function display() {
      const terms = new Map<string, string>()
      for (const s of results)
        for (const row of s.terms ?? []) terms.set(row.term_id, row.term_name)
      if (!terms.has(term)) term = ''
      const items = [...selected().values()].map((item) => {
        const summary = results.find((row) => row.target_id === item.id)
        const trend = term ? summary?.terms?.find((row) => row.term_id === term) : undefined
        const stats = term ? trend : summary
        const values = exact
          ? publishedScores(summary, stats)
          : term
            ? termLevels(summary, trend)
            : summaryLevels(summary)
        return { ...item, samples: samples(stats), values }
      })
      const radar = items.flatMap(({ id, name, values }) =>
        values ? [{ id, name, values: dimensions.map((key) => values[key]) }] : [],
      )
      const rows = radar.length
        ? dimensions.map((key) => ({
            label: t('academic.dimensions.' + key),
            percent: items.map(({ values }) => (values ? values[key] * 20 : 0)),
            values: items.map(({ id, values }) => ({
              id,
              level: !values
                ? ''
                : exact
                  ? values[key].toFixed(2)
                  : t('academic.ratings.' + key + '.level' + values[key]),
            })),
          }))
        : []
      v.set({
        kind,
        items: items.map(({ id, name, short_code, samples }) => ({
          id,
          name,
          short_code,
          samples,
        })),
        rows,
        radar,
        exact,
        selected: Object.fromEntries(items.map(({ id }) => [id, true])),
        term,
        terms: [...terms].map(([id, name]) => ({ id, name })),
      })
    }
    async function refresh() {
      const ids = [...selected().keys()].join(',')
      results = ids
        ? (
            await api().GET('/api/v1/schools/{school}/reviews/summaries', {
              params: { path: { school }, query: { ids, target_kind: kind } },
              signal,
            })
          ).data!.items.filter(
            (r) => selected().has(r.target_id) && (!r.target_kind || r.target_kind === kind),
          )
        : []
      display()
    }
    async function lookup(query: { id?: string; q?: string; cursor?: string }) {
      const params = { path: { school }, query: { ...query, limit: 15 } }
      const { data } =
        kind === 'course'
          ? await api().GET('/api/v1/schools/{school}/courses', { params, signal })
          : await api().GET('/api/v1/schools/{school}/teachers', { params, signal })
      return {
        next: data!.next_cursor,
        items: data!.items.map((row) => ({
          id: row.id,
          name: row.name,
          short_code: row.short_code,
          detail: 'course_code' in row ? row.course_code : row.title,
        })),
      }
    }
    async function search(more = false) {
      if (more && !next) return
      const q = more ? submitted : [...v.form.q.trim()].slice(0, 200).join('')
      const response = await lookup({ q: q || undefined, cursor: more ? next : undefined })
      submitted = q
      next = response.next ?? ''
      choices = more ? [...choices, ...response.items] : response.items
      v.set({ choices, more: !!next })
    }
    async function load() {
      if (seed && !selected().has(seed)) {
        if (selected().size >= 4) v.done('compare.description')
        else {
          const first = (await lookup({ id: seed })).items.find((row) => row.id === seed)
          signal.throwIfAborted()
          if (first) selected().set(first.id, first)
        }
      }
      seed = ''
      await refresh()
      await search()
    }
    async function loadRecent() {
      if (kind !== 'course') return
      const { data } = await api().GET('/api/v1/me/recent-courses', {
        params: { query: { school, limit: 12 } },
        signal,
      })
      recent = (data ?? [])
        .filter((item) => item.school === school)
        .map((item) => ({
          id: item.course_id,
          name: item.name,
          short_code: item.short_code,
          detail: item.course_code,
        }))
      v.set({ recent, showRecent: true })
    }
    return {
      load,
      project: display,
      search: () => search(),
      more: () => search(true),
      async kind({ value }) {
        if ((value !== 'teacher' && value !== 'course') || value === kind) return
        kind = value
        v.query.kind = kind
        exact = false
        term = ''
        next = ''
        results = []
        choices = []
        v.fill({ q: '' })
        v.set({
          kind,
          choices: [],
          selected: {},
          items: [],
          rows: [],
          radar: [],
          terms: [],
          more: false,
          showRecent: false,
        })
        await load()
      },
      mode({ value }) {
        exact = value === 'scores'
        display()
      },
      range({ value }) {
        term = value
        display()
      },
      async add({ id }) {
        const item =
          choices.find((row) => row.id === id) ??
          (kind === 'course' ? recent.find((row) => row.id === id) : undefined)
        if (!item || selected().has(id) || selected().size >= 4) return
        selected().set(id, item)
        await refresh()
      },
      async remove({ id }) {
        selected().delete(id)
        await refresh()
      },
      async clear() {
        exact = false
        selected().clear()
        await refresh()
      },
      recent: loadRecent,
      async clearRecent() {
        if (kind !== 'course' || !recent.length) return
        await api().DELETE('/api/v1/me/recent-courses', { signal })
        recent = []
        v.set({ recent })
      },
    }
  }, { initial }),
)
