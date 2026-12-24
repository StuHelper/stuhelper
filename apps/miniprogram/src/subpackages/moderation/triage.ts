import { screen } from '../../runtime/page'
import { queue } from './queue'
Page(screen('triage', (v) => queue(v)))
