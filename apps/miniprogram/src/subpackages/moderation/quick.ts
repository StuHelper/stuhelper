import { screen } from '../../runtime/page'
import { queue } from './queue'
Page(screen('quick', (v) => queue(v, true), { incremental: true }))
