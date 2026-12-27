import { screen } from '../../runtime/page'
import { queue } from './queue'

function initial() {
  return {
    form: {
      filterSchool: '',
      filterCampus: '',
      keyword: '',
      module: '',
      decision: '',
      category: '',
      reason: '',
    },
    model: {
      task: null,
      details: null,
      waiting: null,
      scope: '',
      drawer: false,
      modules: [],
      actions: [],
      categories: [],
      reveal: false,
      destructive: false,
      empty: false,
    },
  }
}

Page(screen('triage', (v) => queue(v), { initial, incremental: true }))
