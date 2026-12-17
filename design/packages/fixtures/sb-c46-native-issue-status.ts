import { sample } from './times'
import { title } from './detail'

export const statuses = ['Draft', 'Backlog', 'Todo', 'In progress', 'In review', 'Done', 'Not planned', 'Duplicate']
export const issues = [
  { id: 'SG-201', title: 'Preview board layouts', status: 'Draft', readiness: 'Unassessed', blockedBy: [], assignee: 'Unassigned', updated: sample.created },
  { id: 'SG-199', title: 'Keep keyboard focus after a refresh', status: 'Backlog', readiness: 'Needs review', verification: 'Unverified', blockedBy: [], assignee: 'Jo Silva', updated: sample.start },
  { id: 'SG-194', title: 'Test reconnect after token renewal', status: 'Todo', readiness: 'Ready', blockedBy: ['SG-191'], assignee: 'Sam Park', updated: sample.started },
  { id: 'SG-191', title: 'Renew expired board sessions', status: 'In progress', readiness: 'Ready', verification: 'Verified', blockedBy: [], assignee: 'Sam Park', updated: sample.published },
  { id: 'SG-192', title, status: 'In review', readiness: 'Ready', verification: 'Verified', blockedBy: [], assignee: 'Ada Chen', updated: sample.reviewed },
  { id: 'SG-193', title: 'Save board selection', status: 'Done', readiness: 'Ready', blockedBy: [], assignee: 'Ada Chen', updated: sample.priorStart },
  { id: 'SG-182', title: 'Pin a default board for every team', status: 'Not planned', readiness: 'Ready', blockedBy: [], assignee: 'Jo Silva', updated: sample.comment },
  { id: 'SG-198', title: 'Reopen the last board after a network outage', status: 'Duplicate', duplicateOf: 'SG-192', readiness: 'Ready', verification: 'Verified', blockedBy: [], assignee: 'Ada Chen', updated: sample.moved },
]
export const fields = { Priority: 'High', 'Work type': 'Corrective maintenance', Severity: 'Major', Handler: 'Ada Chen', Decider: 'Jo Silva', Source: 'Support' }
export const reconnectBlockers = ['SG-191', 'SG-194']
