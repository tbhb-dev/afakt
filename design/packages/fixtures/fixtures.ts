export const issues = [
  {
    id: 'SG-184',
    title: 'Restore session history',
    phase: 'Refinement',
    status: 'Todo',
    readiness: 'Needs review',
    assignee: 'Ada Chen',
    updated: '2026-12-14T14:32:00Z',
  },
  {
    id: 'SG-179',
    title: 'Reconnect the release feed',
    phase: 'Work',
    status: 'Todo',
    readiness: 'Blocked',
    assignee: 'Sam Park',
    updated: '2026-12-14T13:48:00Z',
  },
  {
    id: 'SG-176',
    title: 'Show cycle progress on boards',
    phase: 'Work',
    status: 'In progress',
    readiness: 'Ready',
    assignee: 'Ada Chen',
    updated: '2026-12-14T12:16:00Z',
  },
  {
    id: 'SG-171',
    title: 'Group checks by repository',
    phase: 'Backlog',
    status: 'Todo',
    readiness: 'Unassessed',
    assignee: 'Unassigned',
    updated: '2026-12-14T11:25:00Z',
  },
  {
    id: 'SG-168',
    title: 'Keep focus on the selected issue',
    phase: 'Work',
    status: 'In progress',
    readiness: 'Ready',
    assignee: 'Jo Silva',
    updated: '2026-12-14T10:09:00Z',
  },
  {
    id: 'SG-162',
    title: 'Archive completed cycles',
    phase: 'Closure',
    status: 'Done',
    readiness: 'Ready',
    assignee: 'Sam Park',
    updated: '2026-12-14T09:22:00Z',
  },
]

export const historyRun = {
  // The standalone foundation specimen still supplies its own UTC suffix.
  issue: { ...issues[0], updated: issues[0].updated.slice(11, 16) },
  name: 'sg-184-restore-session-history-r11',
  sha: '8b50a1cf72feeb39051a018c5d62f804ba348b09',
  checks: { passed: 108, running: 3, waiting: 12, failed: 0 },
}

export const hosts = ['worker-a', 'worker-b', 'worker-c']
